package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"commanderzone/game-runtime/internal/actor"
)

type debugTraffic struct {
	Messages   int64            `json:"messages"`
	Characters int64            `json:"characters"`
	ByKind     map[string]int64 `json:"byKind"`
	ByAction   map[string]int64 `json:"byAction"`
	ByChannel  map[string]int64 `json:"byChannel"`
}

func newDebugTraffic() debugTraffic {
	return debugTraffic{ByKind: map[string]int64{}, ByAction: map[string]int64{}, ByChannel: map[string]int64{}}
}

type debugGame struct {
	observers                      int
	incoming, outgoing, ping, pong debugTraffic
	actions                        map[string]int64
	errors                         map[string]int64
	acks                           map[string]int64
	replay                         map[string]int64
	online, offline                int64
	disconnects                    map[string]int64
	recent                         []map[string]any
	count                          int64
	totalMS, maxMS                 float64
	updated                        time.Time
}
type debugRegistry struct {
	active atomic.Int64
	mu     sync.Mutex
	games  map[string]*debugGame
}

func (d *debugRegistry) observe(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.games == nil {
		d.games = map[string]*debugGame{}
	}
	g := d.games[id]
	if g == nil {
		if len(d.games) >= 256 {
			return false
		}
		g = &debugGame{incoming: newDebugTraffic(), outgoing: newDebugTraffic(), ping: newDebugTraffic(), pong: newDebugTraffic(), actions: map[string]int64{}, errors: map[string]int64{}, acks: map[string]int64{}, replay: map[string]int64{}, disconnects: map[string]int64{}, recent: []map[string]any{}, updated: time.Now()}
		d.games[id] = g
	}
	if g.observers >= 8 {
		return false
	}
	g.observers++
	d.active.Add(1)
	return true
}
func (d *debugRegistry) release(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if g := d.games[id]; g != nil {
		g.observers--
		d.active.Add(-1)
		if g.observers <= 0 {
			delete(d.games, id)
		}
	}
}
func (d *debugRegistry) traffic(id, kind string, size int, incoming bool) {
	if d.active.Load() == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.games[id]
	if g == nil {
		return
	}
	bucket := &g.outgoing
	if incoming {
		bucket = &g.incoming
	}
	if kind == "ping" {
		bucket = &g.ping
	}
	if kind == "pong" {
		bucket = &g.pong
	}
	switch kind {
	case "ping", "pong", "command.v2", "patch.v2", "command_ack", "error", "resync_required", "connection_state", "presence_changed", "mulligan.take", "mulligan.keep", "mulligan.scry_confirm":
	default:
		kind = "other"
	}
	bucket.Messages++
	bucket.Characters += int64(size)
	bucket.ByKind[kind]++
	g.updated = time.Now()
}
func (d *debugRegistry) action(id, kind, user string, elapsed time.Duration) {
	if d.active.Load() == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.games[id]
	if g == nil {
		return
	}
	// Only the canonical command vocabulary is admitted, never client-supplied payloads.
	if !debugAllowedAction(kind) {
		kind = "unknown"
	}
	ms := float64(elapsed.Microseconds()) / 1000
	g.count++
	g.totalMS += ms
	g.maxMS = max(g.maxMS, ms)
	g.actions[kind]++
	g.updated = time.Now()
	g.recent = append(g.recent, map[string]any{"kind": "action", "action": kind, "userId": user, "durationMs": ms, "at": g.updated.UTC().Format(time.RFC3339Nano)})
	if len(g.recent) > 120 {
		copy(g.recent, g.recent[len(g.recent)-120:])
		g.recent[120] = nil
		g.recent = g.recent[:120]
	}
}
func (s *WebSocketServer) DebugReport(gameID string) map[string]any {
	s.mu.RLock()
	users := map[string]any{}
	total := 0
	for client := range s.rooms[gameID] {
		id := client.playerID()
		entry, ok := users[id].(map[string]any)
		if !ok {
			entry = map[string]any{"status": "online", "connections": 0, "disconnects": 0}
			users[id] = entry
		}
		entry["connections"] = entry["connections"].(int) + 1
		total++
	}
	for id, at := range s.offlineSince[gameID] {
		if users[id] == nil {
			users[id] = map[string]any{"status": "offline", "connections": 0, "offlineSince": at.UTC().Format(time.RFC3339Nano)}
		}
	}
	s.mu.RUnlock()
	actorMetrics := any(nil)
	if a, ok := s.runtime.Actor(gameID); ok {
		actorMetrics = a.Metrics()
	}
	s.debug.mu.Lock()
	defer s.debug.mu.Unlock()
	g := s.debug.games[gameID]
	observed := g != nil
	if g == nil {
		g = &debugGame{incoming: newDebugTraffic(), outgoing: newDebugTraffic(), ping: newDebugTraffic(), pong: newDebugTraffic(), actions: map[string]int64{}, errors: map[string]int64{}, acks: map[string]int64{}, replay: map[string]int64{}, disconnects: map[string]int64{}, recent: []map[string]any{}, updated: time.Now()}
	}
	for id, raw := range users {
		raw.(map[string]any)["disconnects"] = g.disconnects[id]
	}
	avg := 0.0
	if g.count > 0 {
		avg = g.totalMS / float64(g.count)
	}
	ranking := []map[string]any{}
	for id, count := range g.disconnects {
		if count > 0 {
			ranking = append(ranking, map[string]any{"userId": id, "displayName": id, "disconnects": count})
		}
	}
	sort.Slice(ranking, func(i, j int) bool { return ranking[i]["disconnects"].(int64) > ranking[j]["disconnects"].(int64) })
	empty := []any{}
	health := map[string]any{"websocket": map[string]any{"connections": map[string]any{"total": total, "byUser": users, "transitions": map[string]int{"online": int(g.online), "offline": int(g.offline)}, "disconnectRanking": ranking}, "lastSeen": nil}, "traffic": map[string]any{"incoming": g.incoming, "outgoing": g.outgoing, "keepalive": map[string]any{"incoming": g.ping, "outgoing": g.pong}}, "actions": map[string]any{"total": g.count, "byType": g.actions, "recent": g.recent}, "pipeline": map[string]any{"gamePatch": g.outgoing.ByKind["patch.v2"], "commandAck": g.acks, "resyncRequired": g.outgoing.ByKind["resync_required"], "error": g.outgoing.ByKind["error"], "pong": g.pong.Messages, "presenceChanged": g.outgoing.ByKind["presence_changed"]}, "performance": map[string]any{"commands": map[string]any{"count": g.count, "totalMs": g.totalMS, "avgMs": avg, "maxMs": g.maxMS}}, "replay": g.replay, "sync": map[string]any{}, "errors": map[string]any{"total": g.outgoing.ByKind["error"] + g.acks["rejected"], "byCode": g.errors, "recent": empty}, "bootstrap": map[string]any{"stages": map[string]any{}, "recent": empty}, "recent": empty, "events": empty, "actor": actorMetrics}
	report := map[string]any{"gameId": gameID, "enabled": observed, "health": health, "generatedAt": time.Now().UTC().Format(time.RFC3339Nano), "updatedAt": g.updated.UTC().Format(time.RFC3339Nano)}
	// Copy under the lock so subsequent captures cannot mutate response maps.
	raw, _ := json.Marshal(report)
	var result map[string]any
	_ = json.Unmarshal(raw, &result)
	return result
}

func (s *WebSocketServer) DebugHTTP(secret string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(r.Method + "\n" + r.URL.EscapedPath()))
		sig, e := hex.DecodeString(r.Header.Get("X-CommanderZone-Signature"))
		if r.Method != http.MethodGet || secret == "" || e != nil || !hmac.Equal(sig, mac.Sum(nil)) {
			http.Error(w, "unauthorized", 401)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/internal/debug/")
		if id == "" || strings.Contains(id, "/") {
			http.Error(w, "invalid game", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(s.DebugReport(id))
	})
}

type debugAccessStore interface {
	CanViewDebug(context.Context, string, string) (bool, error)
}

func (s *PostgresActivityStore) CanViewDebug(ctx context.Context, game, user string) (bool, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM game g JOIN room r ON r.id=g.room_id WHERE g.id=$1 AND r.status<>'archived' AND (r.owner_id=$2 OR EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$2)))`, game, user).Scan(&allowed)
	return allowed, err
}
func (s *WebSocketServer) ServeDebug(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/ws-game")
	parts := strings.Split(path, "/")
	if len(parts) != 4 || parts[1] != "games" || parts[3] != "debug" {
		http.NotFound(w, r)
		return
	}
	id := parts[2]
	claims, err := s.validator.ValidateTicket(r.Context(), r.URL.Query().Get("ticket"))
	if err != nil || claims.GameID != id || !hasPermission(claims, "view") {
		http.Error(w, "invalid ticket", 401)
		return
	}
	access, ok := s.activity.(debugAccessStore)
	if !ok {
		http.Error(w, "debug unavailable", 503)
		return
	}
	allowed, err := access.CanViewDebug(r.Context(), id, claims.UserID)
	if err != nil || !allowed {
		http.Error(w, "access denied", 403)
		return
	}
	if !s.debug.observe(id) {
		http.Error(w, "debug capacity reached", 429)
		return
	}
	defer s.debug.release(id)
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(4096)
	write := func(v any) error {
		_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		return conn.WriteJSON(v)
	}
	if write(map[string]any{"kind": "debug_connection_state", "gameId": id, "status": "connected", "serverTime": time.Now().UTC().Format(time.RFC3339Nano)}) != nil {
		return
	}
	send := func() error { report := s.DebugReport(id); report["kind"] = "debug_health"; return write(report) }
	if send() != nil {
		return
	}
	done := make(chan struct{})
	pings := make(chan struct{}, 1)
	go func() {
		defer close(done)
		for {
			var msg map[string]any
			if conn.ReadJSON(&msg) != nil {
				return
			}
			if msg["kind"] == "debug_ping" {
				select {
				case pings <- struct{}{}:
				default:
				}
			}
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	recheck := time.NewTicker(15 * time.Second)
	defer recheck.Stop()
	for {
		select {
		case <-done:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if send() != nil {
				return
			}
		case <-pings:
			if write(map[string]any{"kind": "debug_pong", "gameId": id, "serverTime": time.Now().UTC().Format(time.RFC3339Nano)}) != nil {
				return
			}
		case <-recheck.C:
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			allowed, err := access.CanViewDebug(ctx, id, claims.UserID)
			cancel()
			if err != nil || !allowed {
				return
			}
		}
	}
}

func debugAllowedAction(kind string) bool {
	return actor.IsClientInvocableRuntimeCommandType(kind) || kind == "chat.message" || kind == "chat.reaction.toggled"
}

func (d *debugRegistry) outbound(id string, message ServerMessage) {
	if d.active.Load() == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.games[id]
	if g == nil {
		return
	}
	if message.Kind == "command_ack" {
		switch message.Status {
		case "duplicate", "rejected", "resync_required", "applied":
			g.acks[message.Status]++
		}
	}
	if message.Error != nil {
		code := message.Error.Code
		switch code {
		case "INVALID_COMMAND", "INVALID_MESSAGE", "PERMISSION_DENIED", "RATE_LIMITED", "BASE_VERSION_MISMATCH", "PATCH_RECEIPT_MISSING", "COMMAND_FAILED", "OWNERSHIP_NOT_HELD", "GAME_CLOSING", "ACTOR_RECOVERY_FAILED", "UNKNOWN_COMMAND", "UNSUPPORTED_MESSAGE", "GAME_ID_MISMATCH":
		default:
			code = "OTHER"
		}
		g.errors[code]++
	}
}
func (d *debugRegistry) presence(id, user string, online bool) {
	if d.active.Load() == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if g := d.games[id]; g != nil {
		if online {
			g.online++
		} else {
			g.offline++
			g.disconnects[user]++
		}
		g.updated = time.Now()
	}
}
func (d *debugRegistry) replayResult(id, result string) {
	if d.active.Load() == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if g := d.games[id]; g != nil {
		g.replay["attempts"]++
		g.replay[result]++
	}
}
