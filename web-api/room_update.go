package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func roomUpdatePath(method, path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPatch && len(parts) == 2 && parts[0] == "rooms" && parts[1] != "current"
}
func roomTimerLabel(mode string, duration int) string {
	if mode == "none" {
		return "off"
	}
	if duration%60 == 0 {
		return fmt.Sprintf("%d min per turn", duration/60)
	}
	return fmt.Sprintf("%d:%02d per turn", duration/60, duration%60)
}
func roomMulliganLabel(rule string) string {
	switch rule {
	case "VANCOUVER":
		return "Vancouver"
	case "PARIS":
		return "Paris"
	case "GENEROUS":
		return "Generous"
	default:
		return "London"
	}
}

func (s service) updateRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	payload := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	previous, err := readObject(ctx, tx, `SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE`, id)
	if err == pgx.ErrNoRows {
		fail(404, "Room not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	if previous["owner_id"] != user {
		fail(403, "Only the room owner can update the room.")
		return
	}
	if previous["status"] != "waiting" {
		fail(409, "Started rooms cannot be updated.")
		return
	}
	oldMax, oldLife, oldDuration := bracketInt(previous["max_players"]), bracketInt(previous["starting_life"]), bracketInt(previous["timer_duration_seconds"])
	oldTimer, oldMulligan := deckString(previous["timer_mode"]), deckString(previous["mulligan_rule"])
	oldFree := previous["first_mulligan_free"] == true
	capacity, life, duration, timer, mulligan, free := oldMax, oldLife, oldDuration, oldTimer, oldMulligan, oldFree
	if _, ok := payload["maxPlayers"]; ok {
		capacity = roomNumber(payload, "maxPlayers", 4, 2, 6)
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM room_player WHERE room_id=$1`, id).Scan(&count); err != nil {
			internal()
			return
		}
		if capacity < count {
			fail(400, "Max players cannot be lower than current players.")
			return
		}
	}
	if _, ok := payload["startingLife"]; ok {
		life = roomNumber(payload, "startingLife", 40, 1, 999)
	}
	if _, ok := payload["timerMode"]; ok {
		timer = "none"
		if payload["timerMode"] == "turn" {
			timer = "turn"
		}
	}
	if _, ok := payload["timerDurationSeconds"]; ok {
		duration = roomNumber(payload, "timerDurationSeconds", 300, 30, 1800)
	}
	if _, ok := payload["mulliganRule"]; ok {
		mulligan = "LONDON"
		if payload["mulliganRule"] != nil {
			mulligan = deckString(payload["mulliganRule"])
		}
		if !member(mulligan, "LONDON|VANCOUVER|PARIS|GENEROUS") {
			fail(400, "Unsupported mulligan rule.")
			return
		}
	}
	if _, ok := payload["firstMulliganFree"]; ok {
		free = true
		if v, ok := payload["firstMulliganFree"].(bool); ok {
			free = v
		}
	}
	messages := []string{}
	if capacity != oldMax {
		messages = append(messages, fmt.Sprintf("Room size changed from %d to %d players.", oldMax, capacity))
	}
	if life != oldLife {
		messages = append(messages, fmt.Sprintf("Starting life changed from %d to %d (%+d life).", oldLife, life, life-oldLife))
	}
	if timer != oldTimer || duration != oldDuration {
		messages = append(messages, fmt.Sprintf("Timer changed from %s to %s.", roomTimerLabel(oldTimer, oldDuration), roomTimerLabel(timer, duration)))
	}
	if mulligan != oldMulligan {
		messages = append(messages, fmt.Sprintf("Mulligan rule changed from %s to %s.", roomMulliganLabel(oldMulligan), roomMulliganLabel(mulligan)))
	}
	if free != oldFree {
		state := "off"
		if free {
			state = "on"
		}
		messages = append(messages, "First mulligan free changed to "+state+".")
	}
	grace := 1800
	if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
		grace, err = strconv.Atoi(v)
		if err != nil || grace < 1 {
			internal()
			return
		}
	}
	_, err = tx.Exec(ctx, `UPDATE room SET max_players=$2,starting_life=$3,timer_mode=$4,timer_duration_seconds=$5,mulligan_rule=$6,first_mulligan_free=$7,updated_at=now(),waiting_expires_at=CASE WHEN game_id IS NULL AND NOT EXISTS(SELECT 1 FROM table_assistant_room a WHERE a.room_id=room.id) THEN now()+make_interval(secs=>$8) ELSE waiting_expires_at END WHERE id=$1`, id, capacity, life, timer, duration, mulligan, free, grace)
	if err != nil {
		internal()
		return
	}
	logIDs := make([]string, len(messages))
	for i := range logIDs {
		logIDs[i], err = deckUUID()
		if err != nil {
			internal()
			return
		}
	}
	sort.Strings(logIDs)
	for i, message := range messages {
		if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, logIDs[i], id, message); err != nil {
			internal()
			return
		}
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
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.updated", "roomId": id, "room": room}, false); err != nil {
		internal()
		return
	}
	if err = s.localizeRoomCommanders(ctx, room, user); err != nil {
		internal()
		return
	}
	writeJSON(w, 200, map[string]any{"room": room})
}

func (s service) enrichRoomBrackets(ctx context.Context, tx pgx.Tx, room map[string]any) error {
	for _, value := range analysisList(room["players"]) {
		deck := analysisMap(analysisMap(value)["deck"])
		if deck == nil {
			continue
		}
		id := deckString(deck["id"])
		var bracket int
		err := tx.QueryRow(ctx, `SELECT (s.result_json->'bracket'->>'bracket')::int FROM deck_analysis_snapshot s JOIN deck d ON d.id=s.deck_id WHERE s.deck_id=$1 AND s.updated_at>=d.updated_at AND jsonb_exists(s.result_json,'bracket') ORDER BY s.updated_at DESC LIMIT 1`, id).Scan(&bracket)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if err == pgx.ErrNoRows || bracket < 1 || bracket > 5 {
			result, e := calculateAndSaveBracket(ctx, tx, id)
			if e != nil {
				return e
			}
			bracket = bracketInt(result["bracket"])
		}
		deck["bracket"] = nil
		if bracket >= 1 && bracket <= 5 {
			deck["bracket"] = map[string]any{"bracket": bracket, "label": bracketLabels[bracket]}
		}
	}
	return nil
}
func (s service) localizeRoomCommanders(ctx context.Context, room map[string]any, user string) error {
	ids := []string{}
	for _, p := range analysisList(room["players"]) {
		deck := analysisMap(analysisMap(p)["deck"])
		for _, c := range analysisList(deck["commanders"]) {
			ids = append(ids, deckString(analysisMap(c)["scryfallId"]))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var lang string
	if err := s.db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, user).Scan(&lang); err != nil {
		return err
	}
	views, err := s.loadCardViews(ctx, ids, lang, true)
	if err != nil {
		return err
	}
	for _, p := range analysisList(room["players"]) {
		deck := analysisMap(analysisMap(p)["deck"])
		if deck == nil {
			continue
		}
		cards := analysisList(deck["commanders"])
		for i, c := range cards {
			if localized := views[deckString(analysisMap(c)["scryfallId"])]; localized != nil {
				cards[i] = localized
			}
		}
		deck["commanders"] = cards
	}
	return nil
}
