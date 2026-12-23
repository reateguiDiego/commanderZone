package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

func roomNumber(payload map[string]any, key string, fallback, low, high int) int {
	raw := payload[key]
	n := fallback
	switch v := raw.(type) {
	case float64:
		n = int(v)
	case string:
		if f, e := strconv.ParseFloat(strings.TrimSpace(v), 64); e == nil {
			n = int(f)
		}
	}
	return max(low, min(high, n))
}
func (s service) createRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	payload := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	var display string
	if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1 FOR UPDATE`, user).Scan(&display); err != nil {
		internal()
		return
	}
	var deckID any
	if requested, ok := payload["deckId"].(string); ok && strings.TrimSpace(requested) != "" {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck WHERE id=$1 AND owner_id=$2)`, requested, user).Scan(&exists); err != nil {
			internal()
			return
		}
		if !exists {
			fail(400, "A valid deck is required to create a room.")
			return
		}
		deckID = requested
	}
	format := deckString(payload["format"])
	if payload["format"] == nil {
		format = "commander"
	}
	if format != "commander" {
		fail(400, "Only Commander format is currently supported.")
		return
	}
	mulligan := deckString(payload["mulliganRule"])
	if payload["mulliganRule"] == nil {
		mulligan = "LONDON"
	}
	if !member(mulligan, "LONDON|VANCOUVER|PARIS|GENEROUS") {
		fail(400, "Unsupported mulligan rule.")
		return
	}
	first := true
	if v, ok := payload["firstMulliganFree"].(bool); ok {
		first = v
	}
	visibility := deckString(payload["visibility"])
	if visibility != "public" {
		visibility = "private"
	}
	timer := deckString(payload["timerMode"])
	if timer != "turn" {
		timer = "none"
	}
	name := strings.TrimSpace(deckString(payload["name"]))
	display = strings.TrimSpace(display)
	if name == "" {
		name = "Mesa Commander"
		if display != "" {
			name = "Mesa de " + display
		}
	}
	if len(name) > 120 {
		name = name[:120]
		for !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
	}
	grace := 1800
	if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
		grace, err = strconv.Atoi(v)
		if err != nil || grace < 1 {
			internal()
			return
		}
	}
	active, err := readObjects(ctx, tx, `SELECT to_jsonb(r) FROM room r JOIN room_player p ON p.room_id=r.id WHERE p.user_id=$1 AND r.status<>'archived' ORDER BY r.created_at DESC FOR UPDATE OF r`, user)
	if err != nil {
		internal()
		return
	}
	for _, room := range active {
		if room["status"] != "waiting" || room["game_id"] != nil {
			writeJSON(w, 409, map[string]any{"error": "Leave your active game before creating another room.", "code": "ACTIVE_GAME_ROOM_EXISTS", "roomId": room["id"]})
			return
		}
	}
	for _, room := range active {
		if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1 AND status='waiting' AND game_id IS NULL`, room["id"]); err != nil {
			internal()
			return
		}
	}
	id, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	player, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	logID, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO room(id,owner_id,status,visibility,name,format,max_players,starting_life,timer_mode,timer_duration_seconds,mulligan_rule,first_mulligan_free,created_at,updated_at,waiting_expires_at) VALUES($1,$2,'waiting',$3,$4,'commander',$5,$6,$7,$8,$9,$10,now(),now(),now()+make_interval(secs=>$11))`, id, user, visibility, name, roomNumber(payload, "maxPlayers", 4, 2, 6), roomNumber(payload, "startingLife", 40, 1, 999), timer, roomNumber(payload, "timerDurationSeconds", 300, 30, 1800), mulligan, first, grace)
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO room_player(id,room_id,user_id,deck_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,$4,'[]',now(),now())`, player, id, user, deckID); err != nil {
		internal()
		return
	}
	if display == "" {
		display = "A player"
	}
	if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'success',now())`, logID, id, display+" joined the room."); err != nil {
		internal()
		return
	}
	room, err := s.roomView(ctx, tx, id)
	if err != nil {
		internal()
		return
	}
	if err = s.enrichRoomBrackets(ctx, tx, room); err != nil {
		internal()
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	for _, old := range active {
		oldID := deckString(old["id"])
		if err = s.events.publish(ctx, "rooms/"+oldID+"/waiting", map[string]any{"type": "room.deleted", "roomId": oldID}, false); err != nil {
			internal()
			return
		}
	}
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.created", "roomId": id, "room": room}, false); err != nil {
		internal()
		return
	}
	if err = s.localizeRoomCommanders(ctx, room, user); err != nil {
		internal()
		return
	}
	writeJSON(w, 201, map[string]any{"room": room})
}
