package main

import (
	"context"
	"errors"

	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type deletionRoom struct {
	id   string
	game *string
}

func deletionRooms(ctx context.Context, q queryer, user string) ([]deletionRoom, error) {
	rows, err := q.Query(ctx, `SELECT r.id,r.game_id FROM room r WHERE r.owner_id=$1 OR EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$1) ORDER BY r.id`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []deletionRoom
	for rows.Next() {
		var room deletionRoom
		if err = rows.Scan(&room.id, &room.game); err != nil {
			return nil, err
		}
		result = append(result, room)
	}
	return result, rows.Err()
}
func cancelAccountReports(ctx context.Context, tx pgx.Tx, user string) error {
	rows, err := tx.Query(ctx, `DELETE FROM user_report WHERE status IN ('collecting_evidence','pending_review') AND (reporter_id=$1 OR reported_user_id=$1 OR game_id IN (SELECT g.id FROM game g JOIN room r ON r.id=g.room_id WHERE r.owner_id=$1 OR EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$1))) RETURNING game_id,game_evidence_snapshot_id`, user)
	if err != nil {
		return err
	}
	games, snapshots := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var game, snapshot *string
		if err = rows.Scan(&game, &snapshot); err != nil {
			rows.Close()
			return err
		}
		if game != nil {
			games[*game] = true
		}
		if snapshot != nil {
			snapshots[*snapshot] = true
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for snapshot := range snapshots {
		if _, err = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_snapshot WHERE id=$1 AND NOT EXISTS(SELECT 1 FROM user_report WHERE game_evidence_snapshot_id=$1)`, snapshot); err != nil {
			return err
		}
	}
	for game := range games {
		result, e := tx.Exec(ctx, `UPDATE game SET requires_moderation_review=false,updated_at=now() WHERE id=$1 AND EXISTS(SELECT 1 FROM room WHERE id=game.room_id AND status<>'archived') AND NOT EXISTS(SELECT 1 FROM user_report WHERE game_id=$1 AND status IN ('collecting_evidence','pending_review'))`, game)
		if e != nil {
			return e
		}
		if result.RowsAffected() > 0 {
			if _, e = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_queue WHERE game_id=$1`, game); e != nil {
				return e
			}
		}
	}
	return nil
}

type accountDeletionEvent struct {
	topic   string
	payload map[string]any
	private bool
}

func (s service) deleteAccount(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if ok && c.Impersonated {
		writeJSON(w, 403, map[string]string{"error": "Impersonated sessions cannot modify accounts."})
		return
	}
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	s.deleteAccountTarget(ctx, w, c.ID, nil)
}
func (s service) adminDeleteUser(w http.ResponseWriter, r *http.Request, actor adminPrincipal, targetID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	s.deleteAccountTarget(ctx, w, targetID, &actor)
}
func (s service) deleteAccountTarget(ctx context.Context, w http.ResponseWriter, targetID string, actor *adminPrincipal) {
	fail := func(err error) {
		log.Printf("account deletion failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	authorize := func(q queryer) bool {
		if actor == nil {
			return true
		}
		principal, err := loadAdminPrincipal(ctx, q, actor.id)
		if err != nil {
			fail(err)
			return false
		}
		if denied := adminManageUsers.check(principal); denied != nil {
			writeJSON(w, denied.status, map[string]string{"error": denied.message})
			return false
		}
		target, err := loadAdminPrincipal(ctx, q, targetID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, 404, map[string]string{"error": "User not found."})
			return false
		}
		if err != nil {
			fail(err)
			return false
		}
		if denied := principal.manageLower(target); denied != nil {
			writeJSON(w, denied.status, map[string]string{"error": denied.message})
			return false
		}
		return true
	}
	// A dedicated connection holds the account deletion lock across runtime handoffs.
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, "auth.delete:"+targetID); err != nil {
		fail(err)
		return
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, e := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, "auth.delete:"+targetID); e != nil {
			conn.Hijack().Close(unlockCtx)
		}
	}()
	if !authorize(conn) {
		return
	}
	var display string
	err = conn.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, targetID).Scan(&display)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 401, map[string]string{"error": "Authentication required."})
		return
	}
	if err != nil {
		fail(err)
		return
	}
	rooms, err := deletionRooms(ctx, conn, targetID)
	if err != nil {
		fail(err)
		return
	}
	// Runtime concessions must complete before taking relational game locks.
	for _, room := range rooms {
		if room.game == nil {
			continue
		}
		game, err := readObject(ctx, conn, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, *room.game)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			fail(err)
			return
		}
		if activeConcessionNeeded(game, targetID) {
			if status, payload := dispatchAccountConcession(ctx, game, targetID, "account_deletion"); status != 0 {
				writeJSON(w, status, payload)
				return
			}
		}
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	// Lock games first, matching room/runtime lifecycle lock ordering.
	for _, room := range rooms {
		if room.game != nil {
			if _, err = tx.Exec(ctx, `SELECT id FROM game WHERE id=$1 FOR UPDATE`, *room.game); err != nil {
				fail(err)
				return
			}
		}
	}
	for _, room := range rooms {
		if _, err = tx.Exec(ctx, `SELECT id FROM room WHERE id=$1 FOR UPDATE`, room.id); err != nil {
			fail(err)
			return
		}
	}
	if actor != nil {
		if _, err = tx.Exec(ctx, "SELECT id FROM app_user WHERE id=ANY($1) ORDER BY id FOR UPDATE", []string{actor.id, targetID}); err != nil {
			fail(err)
			return
		}
		if !authorize(tx) {
			return
		}
	}
	if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1 FOR UPDATE`, targetID).Scan(&display); err != nil {
		fail(err)
		return
	}
	current, err := deletionRooms(ctx, tx, targetID)
	if err != nil {
		fail(err)
		return
	}
	if !sameDeletionRooms(rooms, current) {
		writeJSON(w, 409, map[string]string{"error": "Room membership changed. Retry account deletion."})
		return
	}
	if err = cancelAccountReports(ctx, tx, targetID); err != nil {
		fail(err)
		return
	}
	events := []accountDeletionEvent{}
	stopped := []string{}
	assistants := []string{}
	for _, entry := range current {
		room, err := readObject(ctx, tx, `SELECT to_jsonb(r) FROM room r WHERE id=$1`, entry.id)
		if err != nil {
			fail(err)
			return
		}
		owner := deckString(room["owner_id"])
		var member bool
		var other *string
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2),(SELECT user_id FROM room_player WHERE room_id=$1 AND user_id<>$2 ORDER BY joined_at,id LIMIT 1)`, entry.id, targetID).Scan(&member, &other)
		if err != nil {
			fail(err)
			return
		}
		var game map[string]any
		if entry.game != nil {
			game, err = readObject(ctx, tx, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, *entry.game)
			if err != nil {
				fail(err)
				return
			}
			if activeConcessionNeeded(game, targetID) {
				writeJSON(w, 503, map[string]string{"error": "Gameplay lifecycle confirmation is pending. Retry account deletion."})
				return
			}
		}
		remove := other == nil || (owner == targetID && entry.game == nil && room["status"] != "started")
		var event map[string]any
		if !remove && member && game != nil && room["status"] != "archived" && analysisMap(analysisPath(analysisMap(game["snapshot"]), "players", targetID)) != nil && analysisPath(rematchVotes(game), targetID, "vote") != "leave_room" {
			action, e := deckUUID()
			if e != nil {
				fail(e)
				return
			}
			event, err = recordRematch(ctx, tx, game, targetID, display, "leave_room", "system:"+action)
			if err != nil {
				fail(err)
				return
			}
		}
		if _, err = tx.Exec(ctx, `DELETE FROM room_player WHERE room_id=$1 AND user_id=$2`, entry.id, targetID); err != nil {
			fail(err)
			return
		}
		if remove {
			if entry.game != nil {
				// All unresolved reports for this room were cancelled above. No
				// incomplete evidence can hold a final-member room with a deleted owner.
				if _, err = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_queue WHERE game_id=$1`, *entry.game); err != nil {
					fail(err)
					return
				}
				if err = disposeActiveGame(ctx, tx, entry.id, *entry.game, false); err != nil {
					fail(err)
					return
				}
				stopped = append(stopped, *entry.game)
			} else {
				if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, entry.id); err != nil {
					fail(err)
					return
				}
			}
			events = append(events, accountDeletionEvent{"rooms/" + entry.id + "/waiting", map[string]any{"type": "room.deleted", "roomId": entry.id}, false})
			continue
		}
		if owner == targetID {
			owner = *other
		}
		if _, err = tx.Exec(ctx, `UPDATE room SET owner_id=$2,updated_at=now() WHERE id=$1`, entry.id, owner); err != nil {
			fail(err)
			return
		}
		room["owner_id"] = owner
		if member {
			changed, e := s.removeAssistantParticipant(ctx, tx, entry.id, targetID)
			if e != nil {
				fail(e)
				return
			}
			if changed {
				assistants = append(assistants, entry.id)
			}
		}
		if event != nil {
			control := rematchControl(game, room)
			events = append(events, accountDeletionEvent{"games/" + *entry.game, map[string]any{"gameId": *entry.game, "event": event, "version": analysisPath(analysisMap(game["snapshot"]), "version"), "controlPlane": control, "controlPlaneRevision": control["controlPlaneRevision"]}, false})
		}
		if room["status"] != "archived" {
			lid, e := deckUUID()
			if e != nil {
				fail(e)
				return
			}
			if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, lid, entry.id, display+" left the room."); err != nil {
				fail(err)
				return
			}
			events = append(events, accountDeletionEvent{"rooms/" + entry.id + "/waiting", map[string]any{"type": "room.player.left", "roomId": entry.id}, false})
		}
	}
	// The user may be the creator of a copied deck belonging to another user.
	// The existing foreign key cascades such decks, so remove selected references first.
	if _, err = tx.Exec(ctx, `UPDATE room_player SET deck_id=NULL WHERE deck_id IN (SELECT id FROM deck WHERE owner_id=$1 OR creator_user_id=$1)`, targetID); err != nil {
		fail(err)
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE game_event SET created_by_id=NULL WHERE created_by_id=$1`, targetID); err != nil {
		fail(err)
		return
	}
	if err = revokePasswordSessions(ctx, tx, targetID, time.Now().UTC()); err != nil {
		fail(err)
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, targetID); err != nil {
		fail(err)
		return
	}
	// Serialize surviving rooms only after cascades have removed resources.
	for i := range events {
		event := &events[i]
		if event.payload["type"] != "room.player.left" {
			continue
		}
		id := deckString(event.payload["roomId"])
		view, e := s.roomView(ctx, tx, id)
		if e != nil {
			fail(e)
			return
		}
		if e = s.enrichRoomBrackets(ctx, tx, view); e != nil {
			fail(e)
			return
		}
		event.payload["room"] = view
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	s.activity.invalidate(targetID)
	s.communityCache.invalidateRevision()
	for _, game := range stopped {
		status, _, e := runtimeRequest(ctx, "/lifecycle/stop", map[string]any{"gameId": game, "action": "stop"})
		if e == nil && status >= 200 && status < 300 {
			_, _ = conn.Exec(ctx, `DELETE FROM game_runtime_stop_queue WHERE game_id=$1 AND action='stop'`, game)
		}
	}
	if s.events.endpoint != "" {
		events = append(events, accountDeletionEvent{"admin/reports/summary", map[string]any{"type": "moderation.reports.invalidated"}, true})
		for _, event := range events {
			if e := s.events.publish(ctx, event.topic, event.payload, event.private); e != nil {
				log.Printf("account deletion event delivery failed: %s", event.topic)
			}
		}
		for _, room := range assistants {
			s.flushAssistantEvents(ctx, room, 10)
		}
	}
	w.Header().Set("X-CZ-Backend", "go")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}
func sameDeletionRooms(a, b []deletionRoom) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].id != b[i].id || (a[i].game == nil) != (b[i].game == nil) {
			return false
		}
		if a[i].game != nil && *a[i].game != *b[i].game {
			return false
		}
	}
	return true
}
