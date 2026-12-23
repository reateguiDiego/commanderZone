package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func gameServicePath(method, path string) bool {
	p := strings.Split(path, "/")
	if len(p) != 4 || p[1] != "games" || p[2] == "" {
		return false
	}
	return method == "GET" && member(p[3], "control-plane|chat|log|events") || method == "POST" && member(p[3], "websocket-ticket|disconnect-vote")
}

func gameAccess(ctx context.Context, q queryer, game, user string) (map[string]any, error) {
	return readObject(ctx, q, `SELECT jsonb_build_object('id',g.id,'status',g.status,'owner_id',r.owner_id,'room_status',r.status,'member',EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$2),'control_plane_revision',g.control_plane_revision,'winner_player_id',g.winner_player_id,'finish_reason',g.finish_reason,'finished_at',g.finished_at,'all_disconnected_since',g.all_disconnected_since,'next_lifecycle_at',g.next_lifecycle_at,'rematch_state',g.rematch_state) FROM game g JOIN room r ON r.id=g.room_id WHERE g.id=$1`, game, user)
}

func gameViewerMask(snapshot map[string]any, user string) uint64 {
	bits := analysisMap(analysisPath(snapshot, "visibility", "viewerBits"))
	var used uint64
	for _, v := range bits {
		if n, ok := v.(float64); ok && n > 0 {
			used |= uint64(n)
		}
	}
	if n, ok := bits[user].(float64); ok && n > 0 {
		return uint64(n)
	}
	ids := []string{}
	for id := range analysisMap(snapshot["players"]) {
		if n, ok := bits[id].(float64); !ok || n <= 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		var mask uint64
		for bit := uint64(1); bit != 0; bit <<= 1 {
			if used&bit == 0 {
				mask = bit
				break
			}
		}
		if id == user {
			return mask
		}
		used |= mask
	}
	return 0
}

func gameTicket(secret, game, user string, member bool, mask uint64, now time.Time) (string, map[string]any, error) {
	role := "viewer"
	permissions := []string{"view"}
	if member {
		role = "player"
		permissions = append(permissions, "command")
	}
	exp := now.Add(time.Minute)
	claims := map[string]any{"gameId": game, "userId": user, "playerId": user, "role": role, "permissions": permissions, "expiry": exp.Unix()}
	payload := map[string]any{"gameId": game, "userId": user, "playerId": user, "role": role, "permissions": permissions, "roles": []string{role}, "viewerKind": role, "protocol": "v2", "viewerMask": mask, "iat": now.Unix(), "exp": exp.Unix()}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), claims, nil
}

func (s service) gameServices(w http.ResponseWriter, r *http.Request) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	if c.Impersonated {
		bad(403, "Impersonated sessions cannot enter rooms or games.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	eligible, err := s.recordActivity(ctx, r, c.ID)
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	p := strings.Split(r.URL.Path, "/")
	id, kind := p[2], p[3]
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	access, err := gameAccess(ctx, tx, id, c.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "Game not found.")
		return
	}
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	member := access["member"] == true
	if access["room_status"] == "archived" || (!member && access["owner_id"] != c.ID) {
		bad(403, "Game access denied.")
		return
	}
	var result any
	switch kind {
	case "control-plane":
		revision := r.URL.Query().Get("afterRevision")
		n, e := strconv.ParseUint(revision, 10, 31)
		if e != nil || len(revision) > 10 || strings.HasPrefix(revision, "+") {
			bad(400, "afterRevision must be a non-negative integer.")
			return
		}
		if n >= uint64(bracketInt(access["control_plane_revision"])) {
			w.Header().Set("X-CZ-Backend", "go")
			w.WriteHeader(204)
			return
		}
		result = map[string]any{"controlPlane": rematchControl(access, map[string]any{"owner_id": access["owner_id"]})}
	case "disconnect-vote":
		if !member {
			bad(403, "Game access denied.")
			return
		}
		var payload map[string]any
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&payload) != nil {
			bad(400, "targetPlayerId and vote are required.")
			return
		}
		target, vote := strings.TrimSpace(deckString(payload["targetPlayerId"])), strings.TrimSpace(deckString(payload["vote"]))
		if target == "" || vote == "" {
			bad(400, "targetPlayerId and vote are required.")
			return
		}
		if vote != "wait" && vote != "expel" {
			bad(400, "Invalid disconnect vote.")
			return
		}
		var version int
		if err = tx.QueryRow(ctx, `SELECT coalesce((snapshot->>'version')::int,1) FROM game WHERE id=$1`, id).Scan(&version); err != nil {
			bad(500, "Internal server error.")
			return
		}
		if err = tx.Commit(ctx); err != nil {
			bad(500, "Internal server error.")
			return
		}
		identity := sha256.Sum256([]byte(id + ":" + strconv.Itoa(version) + ":" + c.ID + ":" + target + ":" + vote))
		command := map[string]any{"gameId": id, "baseVersion": max(1, version), "clientActionId": "lifecycle:disconnect:" + hex.EncodeToString(identity[:]), "type": "disconnect.vote", "payload": map[string]any{"targetPlayerId": target, "playerId": c.ID, "vote": vote}, "client": map[string]any{"source": "web_api_disconnect_vote"}}
		for attempt := 0; attempt < 2; attempt++ {
			status, data, e := runtimeRequest(ctx, "/commands", map[string]any{"actorId": c.ID, "command": command})
			if e != nil {
				bad(503, "Runtime command request failed.")
				return
			}
			if status >= 200 && status < 300 {
				event := analysisMap(data["event"])
				writeJSON(w, 201, map[string]any{"status": "recorded", "event": event, "snapshot": nil, "version": event["version"]})
				return
			}
			if status == 409 && data["code"] == "base_version_mismatch" {
				if attempt == 0 {
					command["baseVersion"] = data["currentVersion"]
					continue
				}
				writeJSON(w, 409, map[string]any{"error": data["error"], "status": "resync_required", "code": "BASE_VERSION_MISMATCH", "currentVersion": data["currentVersion"]})
				return
			}
			if data["code"] == "command_failed" {
				bad(400, deckString(data["error"]))
				return
			}
			bad(503, "Runtime command failed.")
			return
		}
		return
	case "websocket-ticket":
		secret := os.Getenv("GAME_RUNTIME_TICKET_SECRET")
		base := strings.TrimRight(strings.TrimSpace(os.Getenv("GAME_RUNTIME_WEBSOCKET_PUBLIC_URL")), "/")
		u, e := url.Parse(base)
		if secret == "" || e != nil || u.Host == "" || (u.Scheme != "ws" && u.Scheme != "wss") || u.User != nil || u.Fragment != "" {
			bad(503, "GAME_RUNTIME_WEBSOCKET_PUBLIC_URL must be a valid absolute ws:// or wss:// URL.")
			return
		}
		host := strings.ToLower(u.Hostname())
		if os.Getenv("APP_ENV") == "prod" && (u.Scheme != "wss" || host == "localhost" || host == "0.0.0.0" || host == "::1" || strings.HasPrefix(host, "127.")) {
			bad(503, "GAME_RUNTIME_WEBSOCKET_PUBLIC_URL must be a public wss:// runtime websocket URL in prod.")
			return
		}
		snapshot, e := readObject(ctx, tx, `SELECT jsonb_build_object('visibility',snapshot->'visibility','players',(SELECT json_object_agg(player_id,true) FROM json_object_keys(CASE WHEN json_typeof(snapshot->'players')='object' THEN snapshot->'players' ELSE '{}'::json END) player_id)) FROM game WHERE id=$1`, id)
		if e != nil {
			bad(500, "Internal server error.")
			return
		}
		now := time.Now().UTC().Truncate(time.Second)
		ticket, claims, e := gameTicket(secret, id, c.ID, member, gameViewerMask(snapshot, c.ID), now)
		if e != nil {
			bad(500, "Internal server error.")
			return
		}
		query := u.Query()
		query.Set("ticket", ticket)
		u.RawQuery = query.Encode()
		result = map[string]any{"ticket": ticket, "expiresAt": atom(now.Add(time.Minute)), "websocketUrl": u.String(), "route": "runtime_ws", "claims": claims}
	default:
		if os.Getenv("GAMEPLAY_STREAMS_ENABLED") == "0" || strings.EqualFold(os.Getenv("GAMEPLAY_STREAMS_ENABLED"), "false") {
			s.nativeRouteFailure(w, r)
			return
		}
		limit := 50
		if kind == "events" {
			limit = 200
		}
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, _ := strconv.Atoi(raw)
			limit = min(500, max(1, n))
		}
		cursor, before := strings.TrimSpace(r.URL.Query().Get("cursor")), strings.TrimSpace(r.URL.Query().Get("before"))
		if kind != "events" && cursor != "" && before != "" {
			bad(400, "cursor and before cannot be used together.")
			return
		}
		if kind == "events" {
			result, err = gameActivity(ctx, tx, id, c.ID, limit, cursor)
		} else {
			result, err = gameStreamPage(ctx, tx, id, c.ID, kind, limit, cursor, before)
		}
		if err != nil {
			bad(500, "Internal server error.")
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		bad(500, "Internal server error.")
		return
	}
	writeJSON(w, 200, result)
}

func gameChatView(row map[string]any) map[string]any {
	result := project(row, "message_id:id actor_id:userId actor_display_name:displayName body:message reactions")
	result["createdAt"] = date(row["created_at"])
	if row["target_player_id"] != nil && row["target_player_id"] != "" {
		result["targetPlayerId"] = row["target_player_id"]
		result["targetDisplayName"] = row["target_display_name"]
	}
	return result
}
func gameLogView(row map[string]any) map[string]any {
	result := project(row, "id type text:message version")
	result["createdAt"] = date(row["created_at"])
	for k, v := range analysisMap(row["metadata"]) {
		result[k] = v
	}
	return result
}

func gameStreamPage(ctx context.Context, q queryer, game, user, kind string, limit int, cursor, before string) (map[string]any, error) {
	chat := kind == "chat"
	table, key := "game_log_entry", "id"
	filter := "game_id=$1"
	args := []any{game}
	if chat {
		table, key = "game_chat_message", "message_id"
		filter += " AND (target_player_id IS NULL OR target_player_id=$2 OR actor_id=$2)"
		args = append(args, user)
	}
	anchor := cursor
	if before != "" {
		anchor = before
	}
	direction := " DESC"
	op := "<"
	if cursor != "" {
		direction = " ASC"
		op = ">"
	}
	if anchor != "" {
		var found bool
		err := q.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE "+filter+" AND "+key+"=$"+strconv.Itoa(len(args)+1)+")", append(args, anchor)...).Scan(&found)
		if err != nil {
			return nil, err
		}
		if !found && chat {
			return emptyGamePage(limit, cursor, before), nil
		}
		if found {
			param := "$" + strconv.Itoa(len(args)+1)
			filter += " AND (created_at," + key + ") " + op + " (SELECT created_at," + key + " FROM " + table + " WHERE game_id=$1 AND " + key + "=" + param + ")"
			args = append(args, anchor)
		}
	}
	count := limit
	if anchor != "" {
		count++
	}
	args = append(args, count)
	rows, err := readObjects(ctx, q, "SELECT to_jsonb(t) FROM "+table+" t WHERE "+filter+" ORDER BY created_at"+direction+","+key+direction+" LIMIT $"+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	if cursor == "" {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}
	data := []map[string]any{}
	for _, row := range rows {
		if chat {
			data = append(data, gameChatView(row))
		} else {
			data = append(data, gameLogView(row))
		}
	}
	res := map[string]any{"data": data, "limit": limit}
	if anchor != "" {
		res["hasMore"] = more
		var next any
		if len(data) > 0 {
			index := 0
			if cursor != "" {
				index = len(data) - 1
			}
			next = data[index]["id"]
		}
		if cursor != "" {
			res["nextAfter"] = next
		} else {
			res["nextBefore"] = next
		}
	}
	return res, nil
}
func emptyGamePage(limit int, cursor, before string) map[string]any {
	result := map[string]any{"data": []map[string]any{}, "limit": limit, "hasMore": false}
	if cursor != "" {
		result["nextAfter"] = nil
	} else {
		result["nextBefore"] = nil
	}
	return result
}
func gameActivity(ctx context.Context, q queryer, game, user string, limit int, cursor string) (map[string]any, error) {
	logs, err := gameStreamPage(ctx, q, game, user, "log", limit, cursor, "")
	if err != nil {
		return nil, err
	}
	entries := logs["data"].([]map[string]any)
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(c) FROM game_chat_message c WHERE c.game_id=$1 AND (c.target_player_id IS NULL OR c.target_player_id=$2 OR c.actor_id=$2) AND (NOT EXISTS(SELECT 1 FROM game_chat_message WHERE game_id=$1 AND message_id=$3) OR c.created_at>(SELECT created_at FROM game_chat_message WHERE game_id=$1 AND message_id=$3)) ORDER BY c.created_at,c.message_id LIMIT $4`, game, user, cursor, limit)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		entries = append(entries, map[string]any{"id": row["message_id"], "type": "chat.message", "createdBy": row["actor_id"], "createdAt": date(row["created_at"]), "payload": map[string]any{"private": row["target_player_id"] != nil && row["target_player_id"] != ""}})
	}
	sort.SliceStable(entries, func(i, j int) bool { return deckString(entries[i]["createdAt"]) < deckString(entries[j]["createdAt"]) })
	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	return map[string]any{"data": entries, "limit": limit}, nil
}
