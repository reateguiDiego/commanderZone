package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

var nonRoomCodeHex = regexp.MustCompile(`[^a-fA-F0-9]`)

func roomJoinPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && p[0] == "rooms" && ((len(p) == 3 && p[2] == "join") || (len(p) == 4 && p[1] == "code" && p[3] == "join"))
}
func roomCodeSuffix(code string) string {
	compact := strings.ToLower(nonRoomCodeHex.ReplaceAllString(code, ""))
	if len(compact) < 9 {
		return ""
	}
	return compact[len(compact)-9:]
}

func (s service) joinRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	payload := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	id := parts[1]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	if len(parts) == 4 {
		suffix := roomCodeSuffix(parts[2])
		if suffix == "" {
			fail(404, "Room not found.")
			return
		}
		rows, e := readObjects(ctx, tx, `SELECT jsonb_build_object('id',id) FROM room WHERE status='waiting' AND right(lower(replace(id,'-','')),9)=$1 LIMIT 2`, suffix)
		if e != nil {
			internal()
			return
		}
		if len(rows) != 1 {
			fail(404, "Room not found.")
			return
		}
		id = deckString(rows[0]["id"])
	}
	var status string
	var capacity int
	err = tx.QueryRow(ctx, `SELECT status,max_players FROM room WHERE id=$1 FOR UPDATE`, id).Scan(&status, &capacity)
	if err == pgx.ErrNoRows {
		fail(404, "Room not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	if status != "waiting" {
		if len(parts) == 4 {
			fail(404, "Room not found.")
		} else {
			fail(409, "Room has already started.")
		}
		return
	}
	var display string
	if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1 FOR UPDATE`, user).Scan(&display); err != nil {
		internal()
		return
	}
	var member bool
	var count int
	var oldDeck *string
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2),(SELECT count(*) FROM room_player WHERE room_id=$1),(SELECT deck_id FROM room_player WHERE room_id=$1 AND user_id=$2)`, id, user).Scan(&member, &count, &oldDeck); err != nil {
		internal()
		return
	}
	if !member && count >= capacity {
		fail(409, "Room is full.")
		return
	}
	var deckID any
	var deckName string
	if requested, ok := payload["deckId"].(string); ok && strings.TrimSpace(requested) != "" {
		var format string
		err = tx.QueryRow(ctx, `SELECT name,format FROM deck WHERE id=$1 AND owner_id=$2 FOR UPDATE`, requested, user).Scan(&deckName, &format)
		if err == pgx.ErrNoRows {
			fail(400, "A valid deck is required to join a room.")
			return
		}
		if err != nil {
			internal()
			return
		}
		validation, e := validateCommanderDeck(ctx, tx, requested, format)
		if e != nil {
			internal()
			return
		}
		if err = persistDeckValidity(ctx, tx, requested, validation.Valid); err != nil {
			internal()
			return
		}
		if !validation.Valid {
			if err = tx.Commit(ctx); err != nil {
				internal()
				return
			}
			writeJSON(w, 400, map[string]any{"error": "A Commander-valid deck is required to join a room.", "validation": validation})
			return
		}
		deckID = requested
	}
	if !member {
		var other bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player p JOIN room r ON r.id=p.room_id WHERE p.user_id=$1 AND r.id<>$2 AND r.status<>'archived')`, user, id).Scan(&other); err != nil {
			internal()
			return
		}
		if other {
			fail(409, "Leave your current room before joining another room.")
			return
		}
	}
	display = strings.TrimSpace(display)
	if display == "" {
		display = "A player"
	}
	label, tone, event := "", "default", "room.player.updated"
	if !member {
		player, e := deckUUID()
		if e != nil {
			internal()
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO room_player(id,room_id,user_id,deck_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,$4,'[]',now(),now())`, player, id, user, deckID)
		label, tone, event = display+" joined the room.", "success", "room.player.joined"
	} else if deckID != nil {
		_, err = tx.Exec(ctx, `UPDATE room_player SET deck_id=$3,updated_at=now() WHERE room_id=$1 AND user_id=$2`, id, user, deckID)
		options := roomNumber(payload, "randomDeckOptionCount", 0, 0, int(^uint(0)>>1))
		if options > 0 {
			label = fmt.Sprintf("%s ha seleccionado un random deck entre %d opciones: %s.", display, options, deckName)
		} else if oldDeck == nil || *oldDeck != deckID {
			label = display + " selected deck: " + deckName + "."
		}
	}
	if err != nil {
		internal()
		return
	}
	if label != "" {
		logID, e := deckUUID()
		if e != nil {
			internal()
			return
		}
		if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,$4,now())`, logID, id, label, tone); err != nil {
			internal()
			return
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
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": event, "roomId": id, "room": room}, false); err != nil {
		internal()
		return
	}
	if err = s.localizeRoomCommanders(ctx, room, user); err != nil {
		internal()
		return
	}
	writeJSON(w, 200, map[string]any{"room": room})
}
