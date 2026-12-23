package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func rematchPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == "POST" && len(p) == 3 && p[0] == "games" && p[2] == "rematch-vote"
}

func rematchControl(game, room map[string]any) map[string]any {
	control := project(game, "control_plane_revision:controlPlaneRevision status winner_player_id:winnerPlayerId finish_reason:finishReason")
	for _, p := range []struct{ db, api string }{{"finished_at", "finishedAt"}, {"all_disconnected_since", "allDisconnectedSince"}, {"next_lifecycle_at", "nextLifecycleAt"}} {
		control[p.api] = date(game[p.db])
	}
	control["ownerId"] = room["owner_id"]
	state := analysisMap(game["rematch_state"])
	control["rematch"] = map[string]any{"votes": phpArray(state["votes"]), "deadlineAt": state["deadlineAt"]}
	return control
}

func rematchAction(v any) string {
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if len(s) > 120 {
		return ""
	}
	return s
}

func rematchVotes(game map[string]any) map[string]any {
	votes := analysisMap(analysisMap(game["rematch_state"])["votes"])
	if votes == nil {
		return map[string]any{}
	}
	return votes
}

func recordRematch(ctx context.Context, tx pgx.Tx, game map[string]any, user, display, vote, action string) (map[string]any, error) {
	votes := rematchVotes(game)
	now := atom(time.Now())
	votes[user] = map[string]any{"playerId": user, "displayName": display, "vote": vote, "votedAt": now, "clientActionId": action}
	state := map[string]any{"votes": votes, "deadlineAt": analysisMap(game["rematch_state"])["deadlineAt"]}
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, "UPDATE game SET rematch_state=$2::json,control_plane_revision=control_plane_revision+1,updated_at=now() WHERE id=$1", game["id"], string(raw))
	if err != nil {
		return nil, err
	}
	game["rematch_state"] = state
	game["control_plane_revision"] = bracketInt(game["control_plane_revision"]) + 1
	id, err := deckUUID()
	return map[string]any{"id": id, "type": "room.rematch.vote", "payload": map[string]any{"playerId": user, "vote": vote, "votedAt": now}, "clientActionId": action, "createdBy": user, "createdAt": now}, err
}

func rematchMembers(ctx context.Context, q queryer, room any) ([]map[string]any, error) {
	return readObjects(ctx, q, "SELECT to_jsonb(p) FROM (SELECT p.user_id,u.display_name FROM room_player p JOIN app_user u ON u.id=p.user_id WHERE p.room_id=$1 ORDER BY p.joined_at,p.id) p", room)
}

func rematchOutcome(game map[string]any, members []map[string]any) (string, []string) {
	if len(members) == 0 || game["status"] == "finished" && game["requires_moderation_review"] == true {
		return "room_deleted", nil
	}
	if game["status"] != "finished" {
		return "waiting_for_game_end", nil
	}
	votes := rematchVotes(game)
	eligible := []string{}
	for _, member := range members {
		id := deckString(member["user_id"])
		vote := analysisPath(votes, id, "vote")
		if vote == nil {
			return "waiting_for_votes", nil
		}
		if vote == "play_again" {
			eligible = append(eligible, id)
		}
	}
	if len(eligible) < 2 {
		return "room_deleted", nil
	}
	return "room_ready", eligible
}

func finishRematch(ctx context.Context, tx pgx.Tx, game, room map[string]any, outcome string, eligible []string) error {
	id, rid := deckString(game["id"]), deckString(room["id"])
	if outcome != "room_ready" && outcome != "room_deleted" {
		return nil
	}
	for _, sql := range []string{"DELETE FROM game_snapshot_compact WHERE game_id=$1", "DELETE FROM game_runtime_lifecycle_outbox WHERE game_id=$1"} {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			return err
		}
	}
	if outcome == "room_deleted" {
		return disposeActiveGame(ctx, tx, rid, id, game["requires_moderation_review"] == true)
	}
	if err := claimGameClosure(ctx, tx, id); err != nil {
		return err
	}
	owner := eligible[0]
	for _, p := range eligible {
		if p == room["owner_id"] {
			owner = p
		}
	}
	grace := 1800
	if n, err := strconv.Atoi(os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS")); err == nil && n > 0 {
		grace = n
	}
	if _, err := tx.Exec(ctx, "DELETE FROM room_player WHERE room_id=$1 AND NOT(user_id=ANY($2::text[]))", rid, eligible); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE room_player SET turn_roll=NULL,turn_rolls='[]',updated_at=now() WHERE room_id=$1", rid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE room SET game_id=NULL,status='waiting',owner_id=$2,waiting_expires_at=now()+make_interval(secs=>$3),updated_at=now() WHERE id=$1", rid, owner, grace); err != nil {
		return err
	}
	room["owner_id"] = owner
	_, err := tx.Exec(ctx, "DELETE FROM game WHERE id=$1", id)
	return err
}

func (s service) publishRematch(ctx context.Context, game, room, view, event map[string]any, outcome string, actor any, left bool) error {
	id, rid := deckString(game["id"]), deckString(room["id"])
	terminal := outcome == "room_ready" || outcome == "room_deleted"
	if terminal {
		status, _, err := runtimeRequest(ctx, "/lifecycle/stop", map[string]any{"gameId": id, "action": "stop"})
		if err == nil && status >= 200 && status < 300 {
			_, _ = s.db.Exec(ctx, "DELETE FROM game_runtime_stop_queue WHERE game_id=$1 AND action='stop'", id)
		}
	}
	if outcome == "room_deleted" {
		eid, err := deckUUID()
		if err != nil {
			return err
		}
		if err = s.events.publish(ctx, "games/"+id, map[string]any{"gameId": id, "version": nil, "event": map[string]any{"id": eid, "type": "room.deleted", "payload": map[string]any{"roomId": rid}, "createdBy": nil, "clientActionId": nil, "createdAt": atom(time.Now())}}, false); err != nil {
			return err
		}
		return s.publishRoomDeleted(ctx, rid)
	}
	waitingView := view
	if view != nil {
		waitingView = make(map[string]any, len(view))
		raw, err := json.Marshal(view)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &waitingView); err != nil {
			return err
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(context.Background())
		if err = s.enrichRoomBrackets(ctx, tx, waitingView); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
	}
	if left {
		if err := s.events.publish(ctx, "rooms/"+rid+"/waiting", map[string]any{"type": "room.player.left", "roomId": rid, "room": waitingView}, false); err != nil {
			return err
		}
	}
	if outcome == "room_ready" {
		eid, err := deckUUID()
		if err != nil {
			return err
		}
		event = map[string]any{"id": eid, "type": "room.rematch.created", "payload": map[string]any{"roomId": rid, "room": view}, "createdBy": actor, "clientActionId": nil, "createdAt": atom(time.Now())}
	}
	if event != nil {
		control := rematchControl(game, room)
		if err := s.events.publish(ctx, "games/"+id, map[string]any{"gameId": id, "version": analysisPath(analysisMap(game["snapshot"]), "version"), "event": event, "controlPlane": control, "controlPlaneRevision": control["controlPlaneRevision"]}, false); err != nil {
			return err
		}
	}
	if outcome == "room_ready" {
		return s.events.publish(ctx, "rooms/"+rid+"/waiting", map[string]any{"type": "room.rematch.created", "roomId": rid, "room": waitingView}, false)
	}
	return nil
}

func (s service) voteRematch(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]any{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	var payload map[string]any
	_ = json.NewDecoder(r.Body).Decode(&payload)
	action, previous, vote := rematchAction(payload["clientActionId"]), rematchAction(payload["previousActionId"]), deckString(payload["vote"])
	if action == "" {
		fail(422, "clientActionId must be between 1 and 120 characters.")
		return
	}
	if payload["previousActionId"] != nil && previous == "" {
		fail(422, "previousActionId must be between 1 and 120 characters when provided.")
		return
	}
	id := strings.Split(r.URL.Path, "/")[2]
	game, err := readObject(ctx, s.db, "SELECT to_jsonb(g) FROM game g WHERE id=$1", id)
	if err == pgx.ErrNoRows {
		fail(404, "Game not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	room, err := readObject(ctx, s.db, "SELECT to_jsonb(r) FROM room r WHERE id=$1", game["room_id"])
	if err != nil {
		internal()
		return
	}
	authorize := func(q queryer) (bool, bool) {
		if room["status"] == "archived" {
			writeJSON(w, 409, map[string]any{"error": "Game evidence is being collected.", "code": "GAME_EVIDENCE_PENDING"})
			return false, false
		}
		var closing, member bool
		if e := q.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM game_runtime_closing WHERE game_id=$1),EXISTS(SELECT 1 FROM room_player WHERE room_id=$2 AND user_id=$3)", id, room["id"], user).Scan(&closing, &member); e != nil {
			internal()
			return false, false
		}
		if closing || game["runtime_closing"] == true {
			writeJSON(w, 409, map[string]any{"error": "Game lifecycle is closing.", "code": "GAME_CLOSING"})
			return false, false
		}
		if !member && analysisPath(rematchVotes(game), user, "clientActionId") != action {
			if room["owner_id"] == user {
				fail(403, "Only room players can vote for a rematch.")
			} else {
				fail(403, "Game access denied.")
			}
			return false, false
		}
		return true, member
	}
	if ok, _ := authorize(s.db); !ok {
		return
	}
	if vote != "play_again" && vote != "leave_room" {
		fail(400, "Unsupported rematch vote.")
		return
	}
	if vote == "leave_room" && analysisPath(rematchVotes(game), user, "clientActionId") != action && activeConcessionNeeded(game, user) {
		if status, data := dispatchLeaveConcession(ctx, game, user); status != 0 {
			writeJSON(w, status, data)
			return
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	game, err = readObject(ctx, tx, "SELECT to_jsonb(g) FROM game g WHERE id=$1 FOR UPDATE", id)
	if err == pgx.ErrNoRows {
		fail(404, "Game not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	room, err = readObject(ctx, tx, "SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE", game["room_id"])
	if err != nil {
		internal()
		return
	}
	ok, member := authorize(tx)
	if !ok {
		return
	}
	current := deckString(analysisPath(rematchVotes(game), user, "clientActionId"))
	replay := current == action
	conflict := ""
	if replay && analysisPath(rematchVotes(game), user, "vote") != vote {
		conflict = "This rematch action id was already accepted with a different vote."
	} else if !replay && current != previous {
		conflict = "The rematch vote was changed by a newer action."
	}
	if conflict != "" {
		writeJSON(w, 409, map[string]any{"error": conflict, "code": "CONTROL_PLANE_ACTION_STALE", "controlPlane": rematchControl(game, room)})
		return
	}
	var event, view map[string]any
	outcome := "waiting_for_votes"
	left := false
	if !replay {
		if !member {
			fail(400, "Only game players can vote for a rematch.")
			return
		}
		if vote == "leave_room" && activeConcessionNeeded(game, user) {
			writeJSON(w, 503, map[string]any{"error": "Gameplay lifecycle confirmation is pending. Retry leave_room.", "code": "LIFECYCLE_CONFIRMATION_PENDING"})
			return
		}
		var display string
		if err = tx.QueryRow(ctx, "SELECT display_name FROM app_user WHERE id=$1", user).Scan(&display); err != nil {
			internal()
			return
		}
		event, err = recordRematch(ctx, tx, game, user, display, vote, action)
		if err != nil {
			internal()
			return
		}
		if vote == "leave_room" {
			left = true
			if _, err = tx.Exec(ctx, "DELETE FROM room_player WHERE room_id=$1 AND user_id=$2", room["id"], user); err != nil {
				internal()
				return
			}
			if _, err = tx.Exec(ctx, "UPDATE room SET updated_at=now() WHERE id=$1", room["id"]); err != nil {
				internal()
				return
			}
		}
		members, e := rematchMembers(ctx, tx, room["id"])
		if e != nil {
			internal()
			return
		}
		if left && room["owner_id"] == user && len(members) > 0 {
			room["owner_id"] = members[0]["user_id"]
			if _, err = tx.Exec(ctx, "UPDATE room SET owner_id=$2,updated_at=now() WHERE id=$1", room["id"], room["owner_id"]); err != nil {
				internal()
				return
			}
		}
		var eligible []string
		outcome, eligible = rematchOutcome(game, members)
		if err = finishRematch(ctx, tx, game, room, outcome, eligible); err != nil {
			internal()
			return
		}
		if outcome == "room_ready" || left && outcome != "room_deleted" {
			view, err = s.roomView(ctx, tx, deckString(room["id"]))
			if err != nil {
				internal()
				return
			}
		}
	} else if game["status"] != "finished" {
		outcome = "waiting_for_game_end"
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	if !replay {
		if err = s.publishRematch(ctx, game, room, view, event, outcome, user, left); err != nil {
			internal()
			return
		}
	}
	response := map[string]any{"status": outcome, "clientActionId": action, "deduplicated": replay, "controlPlane": rematchControl(game, room)}
	switch outcome {
	case "room_deleted":
		response["left"] = true
		response["roomDeleted"] = true
	case "room_ready":
		response["room"] = view
	default:
		if left || !member {
			response["status"] = "left"
			response["left"] = true
			response["roomDeleted"] = false
		} else {
			if event != nil {
				response["event"] = event
			}
			if outcome == "waiting_for_game_end" {
				response["message"] = "Tu voto se ha guardado. Espera a que termine la partida."
			}
		}
	}
	writeJSON(w, 200, response)
}

func (s service) sweepFinishedRematches(ctx context.Context, now time.Time, limit int) (int, error) {
	for i := 0; i < limit; i++ {
		found, err := s.sweepFinishedRematch(ctx, now)
		if err != nil || !found {
			return i, err
		}
	}
	return limit, nil
}

func (s service) sweepFinishedRematch(ctx context.Context, now time.Time) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	game, err := readObject(ctx, tx, "SELECT to_jsonb(g) FROM game g WHERE status='finished' AND next_lifecycle_at<=$1 ORDER BY next_lifecycle_at,id LIMIT 1 FOR UPDATE SKIP LOCKED", now)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	room, err := readObject(ctx, tx, "SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE", game["room_id"])
	if err != nil {
		return false, err
	}
	members, err := rematchMembers(ctx, tx, room["id"])
	if err != nil {
		return false, err
	}
	if game["requires_moderation_review"] != true {
		for _, member := range members {
			user := deckString(member["user_id"])
			if analysisPath(rematchVotes(game), user, "vote") != nil {
				continue
			}
			action, e := deckUUID()
			if e != nil {
				return false, e
			}
			if _, err = recordRematch(ctx, tx, game, user, deckString(member["display_name"]), "leave_room", "system:"+action); err != nil {
				return false, err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM room_player WHERE room_id=$1 AND user_id=$2", room["id"], user); err != nil {
				return false, err
			}
		}
		members, err = rematchMembers(ctx, tx, room["id"])
		if err != nil {
			return false, err
		}
	}
	outcome, eligible := rematchOutcome(game, members)
	if err = finishRematch(ctx, tx, game, room, outcome, eligible); err != nil {
		return false, err
	}
	var view map[string]any
	if outcome == "room_ready" {
		view, err = s.roomView(ctx, tx, deckString(room["id"]))
		if err != nil {
			return false, err
		}
	}
	if outcome == "room_deleted" {
		if err = queueLifecycleDeletion(ctx, tx, deckString(game["id"]), deckString(room["id"]), now); err != nil {
			return false, err
		}
	}
	if outcome == "room_ready" {
		rid, gid := deckString(room["id"]), deckString(game["id"])
		eid, e := deckUUID()
		if e != nil {
			return false, e
		}
		event := map[string]any{"id": eid, "type": "room.rematch.created", "payload": map[string]any{"roomId": rid, "room": view}, "createdBy": nil, "clientActionId": nil, "createdAt": atom(now)}
		control := rematchControl(game, room)
		if err = queueLifecycleNotification(ctx, tx, "games/"+gid, map[string]any{"gameId": gid, "version": analysisPath(analysisMap(game["snapshot"]), "version"), "event": event, "controlPlane": control, "controlPlaneRevision": control["controlPlaneRevision"]}, false); err != nil {
			return false, err
		}
		if err = s.enrichRoomBrackets(ctx, tx, view); err != nil {
			return false, err
		}
		if err = queueLifecycleNotification(ctx, tx, "rooms/"+rid+"/waiting", map[string]any{"type": "room.rematch.created", "roomId": rid, "room": view}, false); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
