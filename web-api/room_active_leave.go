package main

import (
	"bytes"
	"context"
	"encoding/json"

	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func runtimeRequest(ctx context.Context, path string, payload map[string]any) (int, map[string]any, error) {
	base := strings.TrimRight(os.Getenv("GAME_RUNTIME_INTERNAL_URL"), "/")
	if base == "" {
		base = "http://game-runtime:8091"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	var data map[string]any
	err = json.NewDecoder(res.Body).Decode(&data)
	return res.StatusCode, data, err
}
func activeConcessionNeeded(game map[string]any, user string) bool {
	return game["status"] == "active" && analysisPath(analysisMap(game["snapshot"]), "players", user, "status") == "active" && analysisPath(analysisMap(game["lifecycle_state"]), "players", user, "status") != "conceded"
}
func dispatchLeaveConcession(ctx context.Context, game map[string]any, user string) (int, map[string]any) {
	return dispatchAccountConcession(ctx, game, user, "room_leave")
}
func dispatchAccountConcession(ctx context.Context, game map[string]any, user, reason string) (int, map[string]any) {
	id := deckString(game["id"])
	version := max(1, bracketInt(analysisPath(analysisMap(game["snapshot"]), "version")))
	command := map[string]any{"gameId": id, "baseVersion": version, "clientActionId": "lifecycle:concede:" + reason + ":" + id + ":" + user, "type": "game.concede", "payload": map[string]any{"playerId": user, "reason": reason}}
	for attempt := 0; attempt < 2; attempt++ {
		status, data, err := runtimeRequest(ctx, "/commands", map[string]any{"actorId": user, "command": command})
		if err != nil {
			return 503, map[string]any{"error": "Runtime command request failed: " + err.Error()}
		}
		if status >= 200 && status < 300 {
			if data["event"] == nil || data["patches"] == nil {
				return 503, map[string]any{"error": "Runtime command response is malformed."}
			}
			return 0, nil
		}
		message := deckString(data["error"])
		if message == "" {
			message = "Runtime command failed."
		}
		if status == 409 && data["code"] == "base_version_mismatch" {
			v := max(1, bracketInt(data["currentVersion"]))
			if attempt == 0 {
				command["baseVersion"] = v
				continue
			}
			return 409, map[string]any{"error": message, "status": "resync_required", "code": "BASE_VERSION_MISMATCH", "currentVersion": v}
		}
		if (status == 400 || status == 409) && data["code"] == "command_failed" {
			return 400, map[string]any{"error": message}
		}
		return 503, map[string]any{"error": message}
	}
	return 503, map[string]any{"error": "Runtime command failed."}
}
func (s service) leaveActiveRoom(ctx context.Context, w http.ResponseWriter, id, gameID, user, display string) bool {
	fail := func(status int, message string) bool {
		writeJSON(w, status, map[string]string{"error": message})
		return true
	}
	internal := func() bool { return fail(500, "Internal server error.") }
	game, err := readObject(ctx, s.db, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, gameID)
	if err == pgx.ErrNoRows {
		return fail(404, "Room not found.")
	}
	if err != nil {
		return internal()
	}
	if activeConcessionNeeded(game, user) {
		if status, payload := dispatchLeaveConcession(ctx, game, user); status != 0 {
			writeJSON(w, status, payload)
			return true
		}
	}
	// Lock game before room, after the actor's durable handoff.
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return internal()
	}
	defer tx.Rollback(context.Background())
	game, err = readObject(ctx, tx, `SELECT to_jsonb(g) FROM game g WHERE id=$1 FOR UPDATE`, gameID)
	if err == pgx.ErrNoRows {
		return fail(404, "Room not found.")
	}
	if err != nil {
		return internal()
	}
	if activeConcessionNeeded(game, user) {
		writeJSON(w, 503, map[string]any{"error": "Gameplay lifecycle confirmation is pending. Retry leave_room.", "code": "LIFECYCLE_CONFIRMATION_PENDING"})
		return true
	}
	room, err := readObject(ctx, tx, `SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE`, id)
	if err != nil {
		return internal()
	}
	if room["status"] == "archived" {
		writeJSON(w, 409, map[string]any{"error": "Game evidence is being collected.", "code": "GAME_EVIDENCE_PENDING"})
		return true
	}
	if room["game_id"] != gameID {
		return fail(409, "Room has changed. Retry leave_room.")
	}
	var member bool
	var count int
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2),(SELECT count(*) FROM room_player WHERE room_id=$1)`, id, user).Scan(&member, &count); err != nil {
		return internal()
	}
	if !member {
		writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": false})
		return true
	}
	var event map[string]any
	rematch := analysisMap(game["rematch_state"])
	votes := analysisMap(rematch["votes"])
	if votes == nil {
		votes = map[string]any{}
	}
	if count > 1 && analysisMap(analysisPath(analysisMap(game["snapshot"]), "players", user)) != nil && analysisPath(votes, user, "vote") != "leave_room" {
		action, e := deckUUID()
		if e != nil {
			return internal()
		}
		eventID, e := deckUUID()
		if e != nil {
			return internal()
		}
		now := atom(time.Now())
		action = "system:" + action
		votes[user] = map[string]any{"playerId": user, "displayName": display, "vote": "leave_room", "votedAt": now, "clientActionId": action}
		rematch = map[string]any{"votes": votes, "deadlineAt": rematch["deadlineAt"]}
		raw, e := json.Marshal(rematch)
		if e != nil {
			return internal()
		}
		if _, err = tx.Exec(ctx, `UPDATE game SET rematch_state=$2::json,control_plane_revision=control_plane_revision+1,updated_at=now() WHERE id=$1`, gameID, string(raw)); err != nil {
			return internal()
		}
		game["control_plane_revision"] = bracketInt(game["control_plane_revision"]) + 1
		game["rematch_state"] = rematch
		event = map[string]any{"id": eventID, "type": "room.rematch.vote", "payload": map[string]any{"playerId": user, "vote": "leave_room", "votedAt": now}, "clientActionId": action, "createdBy": user, "createdAt": now}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM room_player WHERE room_id=$1 AND user_id=$2`, id, user); err != nil {
		return internal()
	}
	if count == 1 {
		if err = disposeActiveGame(ctx, tx, id, gameID, game["requires_moderation_review"] == true); err != nil {
			return internal()
		}
		if err = tx.Commit(ctx); err != nil {
			return internal()
		}
		status, _, e := runtimeRequest(ctx, "/lifecycle/stop", map[string]any{"gameId": gameID, "action": "stop"})
		if e == nil && status >= 200 && status < 300 {
			_, _ = s.db.Exec(ctx, `DELETE FROM game_runtime_stop_queue WHERE game_id=$1 AND action='stop'`, gameID)
		}
		eventID, e := deckUUID()
		if e != nil {
			return internal()
		}
		if e = s.events.publish(ctx, "games/"+gameID, map[string]any{"gameId": gameID, "version": nil, "event": map[string]any{"id": eventID, "type": "room.deleted", "payload": map[string]any{"roomId": id}, "clientActionId": nil, "createdBy": nil, "createdAt": atom(time.Now())}}, false); e != nil {
			return internal()
		}
		if e = s.publishRoomDeleted(ctx, id); e != nil {
			return internal()
		}
		writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": true})
		return true
	}
	owner := deckString(room["owner_id"])
	if owner == user {
		if err = tx.QueryRow(ctx, `SELECT user_id FROM room_player WHERE room_id=$1 ORDER BY joined_at,id LIMIT 1`, id).Scan(&owner); err != nil {
			return internal()
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE room SET owner_id=$2,updated_at=now() WHERE id=$1`, id, owner); err != nil {
		return internal()
	}
	logID, err := deckUUID()
	if err != nil {
		return internal()
	}
	name := strings.TrimSpace(display)
	if name == "" {
		name = "A player"
	}
	if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, logID, id, name+" left the room."); err != nil {
		return internal()
	}
	view, err := s.roomView(ctx, tx, id)
	if err != nil {
		return internal()
	}
	if err = s.enrichRoomBrackets(ctx, tx, view); err != nil {
		return internal()
	}
	if err = tx.Commit(ctx); err != nil {
		return internal()
	}
	if event != nil {
		control := project(game, "control_plane_revision:controlPlaneRevision status winner_player_id:winnerPlayerId finish_reason:finishReason")
		for _, p := range []struct{ db, api string }{{"finished_at", "finishedAt"}, {"all_disconnected_since", "allDisconnectedSince"}, {"next_lifecycle_at", "nextLifecycleAt"}} {
			control[p.api] = date(game[p.db])
		}
		control["ownerId"] = owner
		control["rematch"] = rematch
		version := analysisPath(analysisMap(game["snapshot"]), "version")
		if err = s.events.publish(ctx, "games/"+gameID, map[string]any{"gameId": gameID, "event": event, "version": version, "controlPlaneRevision": control["controlPlaneRevision"], "controlPlane": control}, false); err != nil {
			return internal()
		}
	}
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.player.left", "roomId": id, "room": view}, false); err != nil {
		return internal()
	}
	writeJSON(w, 200, map[string]any{"left": true, "roomDeleted": false})
	return true
}
func claimGameClosure(ctx context.Context, tx pgx.Tx, game string) error {
	for _, sql := range []string{`UPDATE game SET runtime_closing=true WHERE id=$1`, `INSERT INTO game_runtime_closing(game_id,claimed_at) VALUES($1,now()) ON CONFLICT(game_id) DO NOTHING`, `INSERT INTO game_runtime_stop_queue(game_id,action,queued_at,available_at) VALUES($1,'stop',now(),now()) ON CONFLICT(game_id) DO UPDATE SET action='stop',attempts=0,available_at=now() WHERE game_runtime_stop_queue.action<>'stop'`} {
		if _, err := tx.Exec(ctx, sql, game); err != nil {
			return err
		}
	}
	return nil
}
func disposeActiveGame(ctx context.Context, tx pgx.Tx, room, game string, retain bool) error {
	if err := claimGameClosure(ctx, tx, game); err != nil {
		return err
	}
	if retain {
		if _, err := tx.Exec(ctx, `UPDATE game SET all_disconnected_since=NULL,all_disconnected_hibernate_requested_at=NULL,next_lifecycle_at=NULL,updated_at=now() WHERE id=$1`, game); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE room SET status='archived',waiting_expires_at=NULL,updated_at=now() WHERE id=$1`, room); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO game_moderation_evidence_queue(game_id,queued_at,available_at) VALUES($1,now(),date_trunc('second',now())) ON CONFLICT(game_id) DO UPDATE SET available_at=least(game_moderation_evidence_queue.available_at,excluded.available_at)`, game)
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE room SET game_id=NULL WHERE id=$1`, room); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM game WHERE id=$1`, game); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, room)
	return err
}
