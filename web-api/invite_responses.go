package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func inviteResponsePath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == "POST" && len(p) == 4 && p[0] == "rooms" && p[1] == "invites" && (p[3] == "accept" || p[3] == "decline")
}

// A fresh bracket is required for the waiting-room event.
func (s service) respondInvite(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) bool {
	fail := func(status int, message string) bool {
		writeJSON(w, status, map[string]string{"error": message})
		return true
	}
	internal := func() bool { return fail(500, "Internal server error.") }
	parts := strings.Split(r.URL.Path, "/")
	id, action := parts[3], parts[4]
	accept := action == "accept"
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	if err != nil {
		return fail(400, "Invalid request body.")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	payload := map[string]any{}
	_ = json.Unmarshal(raw, &payload)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return internal()
	}
	defer tx.Rollback(context.Background())
	var roomID string
	err = tx.QueryRow(ctx, `SELECT room_id FROM room_invite WHERE id=$1 AND recipient_id=$2 AND status='pending'`, id, userID).Scan(&roomID)
	if err == pgx.ErrNoRows {
		return fail(404, "Room invite not found.")
	}
	if err != nil {
		return internal()
	}
	var status, owner string
	var capacity int
	var gameID *string
	err = tx.QueryRow(ctx, `SELECT status,owner_id,max_players,game_id FROM room WHERE id=$1 FOR UPDATE`, roomID).Scan(&status, &owner, &capacity, &gameID)
	if err == pgx.ErrNoRows {
		return fail(404, "Room invite not found.")
	}
	if err != nil {
		return internal()
	}
	invite, err := readObject(ctx, tx, `SELECT to_jsonb(i) FROM room_invite i WHERE id=$1 AND recipient_id=$2 AND status='pending' FOR UPDATE`, id, userID)
	if err == pgx.ErrNoRows {
		return fail(404, "Room invite not found.")
	}
	if err != nil {
		return internal()
	}
	var assistant bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM table_assistant_room WHERE room_id=$1)`, roomID).Scan(&assistant); err != nil {
		return internal()
	}
	var roomEvent string
	labels := map[string]any{}
	if accept {
		if status != "waiting" {
			return fail(409, "Room has already started.")
		}
		// Serialize acceptance of different invitations for the same recipient.
		var display string
		if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1 FOR UPDATE`, userID).Scan(&display); err != nil {
			return internal()
		}
		var member bool
		var count int
		var oldDeck *string
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2),(SELECT count(*) FROM room_player WHERE room_id=$1),(SELECT deck_id FROM room_player WHERE room_id=$1 AND user_id=$2)`, roomID, userID).Scan(&member, &count, &oldDeck); err != nil {
			return internal()
		}
		if !member && count >= capacity {
			return fail(409, "Room is full.")
		}
		var deckID any
		var deckName string
		var changedValidity bool
		if requested, ok := payload["deckId"].(string); ok && strings.TrimSpace(requested) != "" {
			var format string
			var previousValid bool
			err = tx.QueryRow(ctx, `SELECT name,format,is_valid FROM deck WHERE id=$1 AND owner_id=$2 FOR UPDATE`, requested, userID).Scan(&deckName, &format, &previousValid)
			if err == pgx.ErrNoRows {
				return fail(400, "A valid deck is required to accept a room invite.")
			}
			if err != nil {
				return internal()
			}
			validation, err := validateCommanderDeck(ctx, tx, requested, format)
			if err != nil {
				return internal()
			}
			changedValidity = previousValid != validation.Valid
			if err = persistDeckValidity(ctx, tx, requested, validation.Valid); err != nil {
				return internal()
			}
			if !validation.Valid {
				if err = tx.Commit(ctx); err != nil {
					return internal()
				}
				writeJSON(w, 400, map[string]any{"error": "A Commander-valid deck is required to accept a room invite.", "validation": validation})
				return true
			}
			deckID = requested
		}
		if !member {
			var other bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player p JOIN room r ON r.id=p.room_id WHERE p.user_id=$1 AND r.id<>$2 AND r.status<>'archived')`, userID, roomID).Scan(&other); err != nil {
				return internal()
			}
			if other {
				return fail(409, "Leave your current room before accepting another room invite.")
			}
		}
		// Calculate missing bracket labels using the Go analysis pipeline.
		rows, err := readObjects(ctx, tx, `SELECT jsonb_build_object('id',d.id,'bracket',(SELECT result_json->'bracket'->'bracket' FROM deck_analysis_snapshot s WHERE s.deck_id=d.id AND s.updated_at>=d.updated_at AND jsonb_exists(s.result_json,'bracket') ORDER BY s.updated_at DESC LIMIT 1)) FROM deck d WHERE d.id IN (SELECT deck_id FROM room_player WHERE room_id=$1 AND (user_id<>$2 OR $3::varchar IS NULL)) OR d.id=$3`, roomID, userID, deckID)
		if err != nil {
			return internal()
		}
		names := []string{"", "Exhibition", "Core", "Upgraded", "Optimized", "cEDH"}
		for _, row := range rows {
			n, ok := row["bracket"].(float64)
			if !ok || n < 1 || n > 5 || changedValidity && row["id"] == deckID {
				bracket, e := calculateAndSaveBracket(ctx, tx, deckString(row["id"]))
				if e != nil {
					return false
				}
				n = float64(bracketInt(bracket["bracket"]))
				if n < 1 || n > 5 {
					return false
				}
			}
			labels[deckString(row["id"])] = map[string]any{"bracket": int(n), "label": names[int(n)]}
		}
		logLabel, tone := "", "default"
		display = strings.TrimSpace(display)
		if display == "" {
			display = "A player"
		}
		roomEvent = "room.player.updated"
		if !member {
			playerID, e := deckUUID()
			if e != nil {
				return internal()
			}
			_, err = tx.Exec(ctx, `INSERT INTO room_player(id,room_id,user_id,deck_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,$4,'[]',now() AT TIME ZONE 'UTC',now() AT TIME ZONE 'UTC')`, playerID, roomID, userID, deckID)
			logLabel, tone = display+" joined the room.", "success"
			roomEvent = "room.player.joined"
		} else if deckID != nil {
			_, err = tx.Exec(ctx, `UPDATE room_player SET deck_id=$3,updated_at=now() AT TIME ZONE 'UTC' WHERE room_id=$1 AND user_id=$2`, roomID, userID, deckID)
			if oldDeck == nil || *oldDeck != deckID {
				logLabel = display + " selected deck: " + deckName + "."
			}
		}
		if err != nil {
			return internal()
		}
		if logLabel != "" {
			logID, e := deckUUID()
			if e != nil {
				return internal()
			}
			_, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,$4,now() AT TIME ZONE 'UTC')`, logID, roomID, logLabel, tone)
			if err != nil {
				return internal()
			}
		}
		if !member || deckID != nil {
			if _, err = tx.Exec(ctx, `UPDATE room SET updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, roomID); err != nil {
				return internal()
			}
		}
	}
	next := "declined"
	if accept {
		next = "accepted"
	}
	invite, err = readObject(ctx, tx, `UPDATE room_invite SET status=$2,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 RETURNING to_jsonb(room_invite)`, id, next)
	if err != nil {
		return internal()
	}
	if status == "waiting" && gameID == nil && !assistant {
		grace := 1800
		if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
			grace, err = strconv.Atoi(v)
			if err != nil || grace < 1 {
				return internal()
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE room SET waiting_expires_at=(now() AT TIME ZONE 'UTC')+make_interval(secs=>$2),updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, roomID, grace); err != nil {
			return internal()
		}
	}
	view, err := s.inviteView(ctx, tx, invite)
	if err != nil {
		return internal()
	}
	var assistantState map[string]any
	if assistant {
		assistantState, err = readObject(ctx, tx, `SELECT to_jsonb(a) FROM (SELECT snapshot,version FROM table_assistant_room WHERE room_id=$1) a`, roomID)
		if err != nil {
			return internal()
		}
	}
	if assistant {
		if err = queueAssistantEvent(ctx, tx, roomID, "invitation."+next, assistantState, map[string]any{"inviteId": id, "status": next, "recipientId": userID}); err != nil {
			return internal()
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return internal()
	}
	seen := map[string]bool{}
	for _, recipient := range []string{deckString(invite["sender_id"]), owner, userID} {
		if seen[recipient] {
			continue
		}
		seen[recipient] = true
		if err = s.events.publish(ctx, "rooms/invites/users/"+recipient, map[string]any{"type": "room.invite." + next, "recipientId": recipient, "inviteId": id, "status": next, "roomId": roomID}, false); err != nil {
			return internal()
		}
	}
	result := map[string]any{"invite": view}
	if accept {
		room := view["room"].(map[string]any)
		result["room"] = room
		eventRoom := map[string]any{}
		raw, _ := json.Marshal(room)
		_ = json.Unmarshal(raw, &eventRoom)
		for _, v := range eventRoom["players"].([]any) {
			player := v.(map[string]any)
			if deck, ok := player["deck"].(map[string]any); ok {
				deck["bracket"] = labels[deckString(deck["id"])]
			}
		}
		if err = s.events.publish(ctx, "rooms/"+roomID+"/waiting", map[string]any{"type": roomEvent, "roomId": roomID, "room": eventRoom}, false); err != nil {
			return internal()
		}
	}
	if assistant {
		s.flushAssistantEvents(ctx, roomID, 10)
	}
	writeJSON(w, 200, result)
	return true
}
