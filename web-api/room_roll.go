package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func roomRollPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(p) == 3 && p[0] == "rooms" && p[2] == "roll-turn"
}
func roomPlayerRolls(row map[string]any) []int {
	raw := analysisList(row["turn_rolls"])
	rolls := []int{}
	for _, x := range raw {
		if n, ok := x.(float64); ok && n == float64(int(n)) && n >= 1 && n <= 20 {
			rolls = append(rolls, int(n))
		}
	}
	if len(raw) == 0 && row["turn_roll"] != nil {
		rolls = append(rolls, bracketInt(row["turn_roll"]))
	}
	return rolls
}

// A player may always make their first roll. Further rolls are allowed only
// once everyone has rolled, and only at the minimum depth of a tied group.
func canRollTurn(rolls [][]int, player int) bool {
	if len(rolls[player]) == 0 {
		return true
	}
	for _, r := range rolls {
		if len(r) == 0 {
			return false
		}
	}
	group := rolls
	depth := len(rolls[player])
	for len(group) > 1 {
		minimum := len(group[0])
		for _, r := range group {
			minimum = min(minimum, len(r))
		}
		tied := [][]int{}
		for _, r := range group {
			match := true
			for i := 0; i < minimum; i++ {
				if r[i] != rolls[player][i] {
					match = false
					break
				}
			}
			if match {
				tied = append(tied, r)
			}
		}
		if len(tied) < 2 {
			return false
		}
		pending := false
		for _, r := range tied {
			if len(r) == minimum {
				pending = true
				break
			}
		}
		if pending {
			return depth == minimum
		}
		group = tied
	}
	return false
}
func (s service) rollRoomTurn(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM room WHERE id=$1 FOR UPDATE`, id).Scan(&status)
	if err == pgx.ErrNoRows {
		fail(404, "Room not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	if status != "waiting" {
		fail(409, "Room has already started.")
		return
	}
	rows, err := readObjects(ctx, tx, `SELECT to_jsonb(p) FROM room_player p WHERE room_id=$1 ORDER BY joined_at,id FOR UPDATE`, id)
	if err != nil {
		internal()
		return
	}
	player := -1
	rolls := make([][]int, len(rows))
	for i, row := range rows {
		rolls[i] = roomPlayerRolls(row)
		if row["user_id"] == user {
			player = i
		}
	}
	if player < 0 {
		fail(403, "Only room players can roll turn order.")
		return
	}
	if rows[player]["deck_id"] == nil {
		fail(400, "Select a Commander-valid deck before rolling.")
		return
	}
	if !canRollTurn(rolls, player) {
		fail(409, "Turn order has already been rolled.")
		return
	}
	die, err := rand.Int(rand.Reader, big.NewInt(20))
	if err != nil {
		internal()
		return
	}
	roll := int(die.Int64()) + 1
	history := append(rolls[player], roll)
	raw, err := json.Marshal(history)
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE room_player SET turn_roll=$2,turn_rolls=$3::json,updated_at=now() WHERE id=$1`, rows[player]["id"], roll, string(raw)); err != nil {
		internal()
		return
	}
	var display string
	if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, user).Scan(&display); err != nil {
		internal()
		return
	}
	display = strings.TrimSpace(display)
	if display == "" {
		display = "A player"
	}
	values := []string{}
	for _, n := range history {
		values = append(values, strconv.Itoa(n))
	}
	logID, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, logID, id, display+" rolled "+strings.Join(values, " - ")+"."); err != nil {
		internal()
		return
	}
	grace := 1800
	if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
		grace, err = strconv.Atoi(v)
		if err != nil || grace < 1 {
			internal()
			return
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE room SET updated_at=now(),waiting_expires_at=CASE WHEN game_id IS NULL AND NOT EXISTS(SELECT 1 FROM table_assistant_room a WHERE a.room_id=room.id) THEN now()+make_interval(secs=>$2) ELSE waiting_expires_at END WHERE id=$1`, id, grace); err != nil {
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
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.player.rolled", "roomId": id, "room": room}, false); err != nil {
		internal()
		return
	}
	if err = s.localizeRoomCommanders(ctx, room, user); err != nil {
		internal()
		return
	}
	writeJSON(w, 200, map[string]any{"room": room})
}
