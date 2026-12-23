package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func assistantRoomPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) >= 2 && p[0] == "table-assistant" && p[1] == "rooms" && (method == "POST" && len(p) == 2 || method == "GET" && len(p) == 3)
}

func assistantInt(value any) (int, bool) {
	switch v := value.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, false
	case float64:
		if v != math.Trunc(v) || v >= float64(math.MaxInt) || v < float64(math.MinInt) {
			return 0, false
		}
		return int(v), true
	case string:
		raw := strings.TrimSpace(v)
		digits := strings.TrimPrefix(strings.TrimPrefix(raw, "+"), "-")
		if len(digits) > 1 && digits[0] == '0' {
			return 0, false
		}
		n, err := strconv.Atoi(raw)
		return n, err == nil
	}
	return 0, false
}
func assistantPositive(value any, fallback int) int {
	if n, ok := assistantInt(value); ok && n > 0 {
		return n
	}
	return fallback
}
func assistantBool(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return false
}
func assistantString(value any) any {
	if v, ok := value.(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return nil
}

var assistantColors = []string{"white", "blue", "black", "red", "green", "azorius", "dimir", "rakdos", "gruul", "selesnya", "orzhov", "izzet", "golgari", "boros", "simic", "esper", "grixis", "jund", "naya", "bant"}

const assistantTrackerIDs = "commander-damage|poison|commander-tax|energy|experience|monarch|initiative|storm"

func assistantActiveTrackers(value any) []string {
	result := []string{}
	for _, v := range analysisList(value) {
		if tracker, ok := v.(string); ok && tracker != "" && member(tracker, assistantTrackerIDs) {
			result = append(result, tracker)
		}
	}
	if len(result) == 0 {
		return []string{"commander-damage"}
	}
	return result
}
func assistantTrackers(active []string, keys []string) any {
	result := map[string]any{}
	for _, key := range keys {
		for _, v := range active {
			if v == key {
				result[key] = 0
			}
		}
	}
	return phpArray(result)
}
func assistantInitialState(id string, host map[string]any, payload map[string]any, count int, now time.Time) map[string]any {
	mode := deckString(payload["mode"])
	if mode != "per-player-device" {
		mode = "single-device"
	}
	phases := assistantBool(payload["phasesEnabled"])
	timerMode := deckString(payload["timerMode"])
	if timerMode != "turn" && !(timerMode == "phase" && phases) {
		timerMode = "none"
	}
	var duration any
	if timerMode != "none" {
		duration = assistantPositive(payload["timerDurationSeconds"], 300)
	}
	life := assistantPositive(payload["initialLife"], 40)
	active := assistantActiveTrackers(payload["activeTrackerIds"])
	policy := "everyone"
	if mode == "per-player-device" {
		policy = "host-and-owner"
	}
	settings := map[string]any{"initialLife": life, "commanderDamageEnabled": true, "turnTrackingEnabled": true, "phasesEnabled": phases, "timerMode": timerMode, "skipEliminatedPlayers": assistantBool(payload["skipEliminatedPlayers"]), "permissionPolicy": map[string]any{"mode": policy, "hostCanEditAll": true, "playerCanEditOwnPanel": true, "viewerCanEdit": false}, "activeTrackerIds": active}
	players := []map[string]any{}
	configured := analysisList(payload["players"])
	for i := 0; i < min(6, max(1, count)); i++ {
		name := "Jugador " + strconv.Itoa(i+1)
		color := assistantColors[i]
		var config map[string]any
		if i < len(configured) {
			config = analysisMap(configured[i])
		}
		if v := assistantString(config["name"]); v != nil {
			chars := []rune(v.(string))
			name = string(chars[:min(40, len(chars))])
		}
		if v, ok := config["color"].(string); ok && v != "" && member(v, strings.Join(assistantColors, "|")) {
			color = v
		}
		players = append(players, map[string]any{"id": "player-" + strconv.Itoa(i+1), "name": name, "color": color, "seatIndex": i, "turnOrder": i, "life": life, "startingLife": life, "eliminated": false, "assignedParticipantId": nil, "assignedUserId": nil, "trackers": assistantTrackers(active, []string{"poison", "commander-tax", "energy", "experience"})})
	}
	var assigned, phase any
	if mode == "per-player-device" {
		assigned = players[0]["id"]
		players[0]["assignedParticipantId"] = "participant-host"
		players[0]["assignedUserId"] = host["id"]
	}
	if phases {
		phase = "untap"
	}
	damage := map[string]any{}
	for _, target := range players {
		values := map[string]any{}
		for _, source := range players {
			if source["id"] != target["id"] {
				values[deckString(source["id"])] = 0
			}
		}
		damage[deckString(target["id"])] = values
	}
	stamp := atom(now)
	return map[string]any{
		"id": id, "status": "setup", "mode": mode, "hostParticipantId": "participant-host", "players": players,
		"participants": []any{map[string]any{"id": "participant-host", "role": "host", "user": host, "deviceId": assistantString(payload["deviceId"]), "assignedPlayerId": assigned, "connected": true, "joinedAt": stamp}},
		"invitations":  []any{}, "settings": settings, "turn": map[string]any{"activePlayerId": players[0]["id"], "number": 1, "phaseId": phase},
		"timer":          map[string]any{"mode": timerMode, "status": "idle", "durationSeconds": duration, "remainingSeconds": duration, "startedAt": nil},
		"sharing":        map[string]any{"code": strings.ToUpper(strings.ReplaceAll(id, "-", "")[:6]), "inviteUrl": nil},
		"globalTrackers": assistantTrackers(active, []string{"monarch", "initiative", "storm"}), "commanderDamage": damage, "actionLog": []any{}, "version": 1, "createdAt": stamp, "updatedAt": stamp,
	}
}

func (s service) assistantRoomView(ctx context.Context, q queryer, id string, assistant map[string]any) (map[string]any, error) {
	room, err := s.roomView(ctx, q, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "tableAssistantId": assistant["id"], "room": room, "state": assistant["snapshot"], "version": assistant["version"], "createdAt": date(assistant["created_at"]), "updatedAt": date(assistant["updated_at"])}, nil
}

func (s service) createAssistantRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	payload := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	value := payload["playerCount"]
	if value == nil {
		value = float64(4)
	}
	count, ok := assistantInt(value)
	if !ok || count < 2 {
		fail(422, "Table assistant rooms require at least 2 players.")
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	host, err := s.fullUser(ctx, tx, user)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	id, err := deckUUID()
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	player, err := deckUUID()
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	assistantID, err := deckUUID()
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	name := "Mesa Commander"
	if display := strings.TrimSpace(deckString(host["displayName"])); display != "" {
		name = "Mesa de " + display
	}
	now := time.Now().UTC().Truncate(time.Second)
	state := assistantInitialState(id, host, payload, count, now)
	raw, err := json.Marshal(state)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO room(id,owner_id,status,visibility,name,format,max_players,starting_life,timer_mode,timer_duration_seconds,mulligan_rule,first_mulligan_free,created_at,updated_at,waiting_expires_at) VALUES($1,$2,'waiting','private',$3,'commander',4,40,'none',300,'LONDON',true,$4,$4,NULL)`, id, user, name, now)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO room_player(id,room_id,user_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,'[]',$4,$4)`, player, id, user, now)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	assistant, err := readObject(ctx, tx, `INSERT INTO table_assistant_room(id,room_id,snapshot,applied_action_ids,version,created_at,updated_at) VALUES($1,$2,$3::json,'[]',1,$4,$4) RETURNING to_jsonb(table_assistant_room)`, assistantID, id, string(raw), now)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	result, err := s.assistantRoomView(ctx, tx, id, assistant)
	if err == nil {
		err = queueAssistantEvent(ctx, tx, id, "room.created", assistant, []any{})
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	s.flushAssistantEvents(ctx, id, 10)
	writeJSON(w, 201, map[string]any{"tableAssistantRoom": result})
}

func (s service) showAssistantRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	id := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[2]
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	assistant, err := readObject(ctx, tx, `SELECT to_jsonb(a) FROM table_assistant_room a WHERE room_id=$1`, id)
	if err == pgx.ErrNoRows {
		fail(404, "Table assistant room not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	var visible bool
	err = tx.QueryRow(ctx, `SELECT r.status<>'archived' AND (r.status='waiting' OR r.owner_id=$2 OR EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$2)) FROM room r WHERE r.id=$1`, id, user).Scan(&visible)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	if !visible {
		fail(403, "Table assistant room access denied.")
		return
	}
	view, err := s.assistantRoomView(ctx, tx, id, assistant)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	writeJSON(w, 200, map[string]any{"tableAssistantRoom": view})
}
