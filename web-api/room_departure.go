package main

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func roomDeparturePath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) >= 3 && p[0] == "rooms" && ((method == http.MethodPost && len(p) == 3 && p[2] == "leave") || (method == http.MethodDelete && len(p) == 4 && p[2] == "players"))
}

// Started rooms require a separate actor lifecycle handoff.
func (s service) departRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) bool {
	fail := func(status int, message string) bool {
		writeJSON(w, status, map[string]string{"error": message})
		return true
	}
	internal := func() bool { return fail(500, "Internal server error.") }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	id := parts[1]
	kick := r.Method == http.MethodDelete
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return internal()
	}
	defer tx.Rollback(context.Background())
	var status, owner string
	var game *string
	err = tx.QueryRow(ctx, `SELECT status,owner_id,game_id FROM room WHERE id=$1 FOR UPDATE`, id).Scan(&status, &owner, &game)
	if err == pgx.ErrNoRows {
		return fail(404, "Room not found.")
	}
	if err != nil {
		return internal()
	}
	if kick {
		if owner != user {
			return fail(403, "Only the room owner can kick players.")
		}
		if status != "waiting" {
			return fail(409, "Started rooms cannot be modified.")
		}
	} else if status == "archived" {
		writeJSON(w, 409, map[string]any{"error": "Game evidence is being collected.", "code": "GAME_EVIDENCE_PENDING"})
		return true
	}
	var target, display string
	if kick {
		err = tx.QueryRow(ctx, `SELECT p.user_id,u.display_name FROM room_player p JOIN app_user u ON u.id=p.user_id WHERE p.room_id=$1 AND p.id=$2`, id, parts[3]).Scan(&target, &display)
		if err == pgx.ErrNoRows {
			return fail(404, "Room player not found.")
		}
		if err != nil {
			return internal()
		}
		if target == owner {
			return fail(400, "The room owner cannot be kicked.")
		}
	} else {
		target = user
		err = tx.QueryRow(ctx, `SELECT u.display_name FROM room_player p JOIN app_user u ON u.id=p.user_id WHERE p.room_id=$1 AND p.user_id=$2`, id, user).Scan(&display)
		if err == pgx.ErrNoRows {
			return fail(403, "Only room players can leave the room.")
		}
		if err != nil {
			return internal()
		}
	}
	// Release the room lock before dispatching to the actor.
	if game != nil || status != "waiting" {
		if game == nil || kick {
			return false
		}
		if err = tx.Rollback(ctx); err != nil {
			return internal()
		}
		return s.leaveActiveRoom(ctx, w, id, *game, user, display)
	}
	if !kick && owner == target {
		if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, id); err != nil {
			return internal()
		}
		if err = tx.Commit(ctx); err != nil {
			return internal()
		}
		if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.deleted", "roomId": id}, false); err != nil {
			return internal()
		}
		writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": true})
		return true
	}
	if _, err = tx.Exec(ctx, `DELETE FROM room_player WHERE room_id=$1 AND user_id=$2`, id, target); err != nil {
		return internal()
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM room_player WHERE room_id=$1`, id).Scan(&count); err != nil {
		return internal()
	}
	if count == 0 && !kick {
		if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, id); err != nil {
			return internal()
		}
		if err = tx.Commit(ctx); err != nil {
			return internal()
		}
		if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.deleted", "roomId": id}, false); err != nil {
			return internal()
		}
		writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": true})
		return true
	}
	assistantChanged, err := s.removeAssistantParticipant(ctx, tx, id, target)
	if err != nil {
		return internal()
	}
	display = strings.TrimSpace(display)
	if display == "" {
		display = "A player"
	}
	logID, err := deckUUID()
	if err != nil {
		return internal()
	}
	if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, logID, id, display+" left the room."); err != nil {
		return internal()
	}
	grace := 1800
	if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
		grace, err = strconv.Atoi(v)
		if err != nil || grace < 1 {
			return internal()
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE room SET updated_at=now(),waiting_expires_at=CASE WHEN game_id IS NULL AND NOT EXISTS(SELECT 1 FROM table_assistant_room a WHERE a.room_id=room.id) THEN now()+make_interval(secs=>$2) ELSE waiting_expires_at END WHERE id=$1`, id, grace); err != nil {
		return internal()
	}
	room, err := s.roomView(ctx, tx, id)
	if err != nil {
		return internal()
	}
	if err = s.enrichRoomBrackets(ctx, tx, room); err != nil {
		return internal()
	}
	if err = tx.Commit(ctx); err != nil {
		return internal()
	}
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.player.left", "roomId": id, "room": room}, false); err != nil {
		return internal()
	}
	if assistantChanged {
		s.flushAssistantEvents(ctx, id, 10)
	}
	if kick {
		if err = s.localizeRoomCommanders(ctx, room, user); err != nil {
			return internal()
		}
		writeJSON(w, 200, map[string]any{"room": room})
	} else {
		writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": false})
	}
	return true
}
