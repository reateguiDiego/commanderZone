package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func assistantActionPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(p) == 4 && p[0] == "table-assistant" && p[1] == "rooms" && p[3] == "actions"
}

func assistantParticipantForUser(state map[string]any, user string) map[string]any {
	for _, value := range analysisList(state["participants"]) {
		p := analysisMap(value)
		if analysisPath(p, "user", "id") == user {
			return p
		}
	}
	return nil
}

func assistantIsHost(state map[string]any, user string) bool {
	participant := assistantParticipantForUser(state, user)
	return participant != nil && participant["id"] == state["hostParticipantId"]
}

func assistantCanEditGlobal(state map[string]any, user string) bool {
	return analysisPath(state, "settings", "permissionPolicy", "mode") == "everyone" || assistantIsHost(state, user)
}

func assistantCanEditPlayer(state map[string]any, user, player string) bool {
	participant := assistantParticipantForUser(state, user)
	if participant == nil || participant["role"] == "viewer" {
		return false
	}
	if assistantCanEditGlobal(state, user) {
		return true
	}
	return participant["assignedPlayerId"] == player && analysisPath(state, "settings", "permissionPolicy", "playerCanEditOwnPanel") == true
}

func assistantEntry(state map[string]any, collection, id string) map[string]any {
	for _, value := range analysisList(state[collection]) {
		entry := analysisMap(value)
		if entry["id"] == id {
			return entry
		}
	}
	return nil
}

func assistantRequiredString(payload map[string]any, key string) (string, error) {
	value := assistantString(payload[key])
	if value == nil {
		return "", errors.New(key + " is required.")
	}
	return value.(string), nil
}

func assistantAssignParticipant(state, payload map[string]any, user string) error {
	if !assistantIsHost(state, user) {
		return errors.New("Only the host can assign participants.")
	}
	participantID, err := assistantRequiredString(payload, "participantId")
	if err != nil {
		return err
	}
	playerID, err := assistantRequiredString(payload, "playerId")
	if err != nil {
		return err
	}
	participant := assistantEntry(state, "participants", participantID)
	if participant == nil {
		return errors.New("Participant not found.")
	}
	player := assistantEntry(state, "players", playerID)
	if player == nil {
		return errors.New("Player not found.")
	}
	// When moving to an occupied panel, remove the previous participant's
	// assignment as well so permission checks have one authoritative owner.
	for _, value := range analysisList(state["participants"]) {
		existing := analysisMap(value)
		if existing["id"] != participantID && existing["assignedPlayerId"] == playerID {
			existing["assignedPlayerId"] = nil
		}
	}
	participant["assignedPlayerId"] = playerID
	for _, value := range analysisList(state["players"]) {
		existing := analysisMap(value)
		if existing["assignedParticipantId"] == participantID {
			existing["assignedParticipantId"] = nil
			existing["assignedUserId"] = nil
		}
	}
	player["assignedParticipantId"] = participantID
	player["assignedUserId"] = analysisPath(participant, "user", "id")
	return nil
}

func appendAssistantActionLog(state map[string]any, kind, user string, action any, now time.Time) {
	log := analysisList(state["actionLog"])
	id := action
	if id == nil {
		id = "action-" + strconv.Itoa(len(log))
	}
	participant := assistantParticipantForUser(state, user)
	state["actionLog"] = append(log, map[string]any{"id": id, "type": kind, "actorParticipantId": participant["id"], "createdAt": atom(now)})
}

func assistantActionApplied(assistant map[string]any, action any) bool {
	if action == nil {
		return false
	}
	for _, id := range analysisList(assistant["applied_action_ids"]) {
		if id == action {
			return true
		}
	}
	return false
}

func (s service) assistantAction(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	if err != nil {
		fail(400, "Invalid request body.")
		return
	}
	body := map[string]any{}
	_ = json.Unmarshal(raw, &body)
	kind := assistantString(body["type"])
	if kind == nil {
		fail(400, "type is required.")
		return
	}
	actionType := kind.(string)
	payload := analysisMap(body["payload"])
	action := assistantString(body["clientActionId"])
	id := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	_, assistant, err := assistantLockedRoom(ctx, tx, id)
	if err == pgx.ErrNoRows {
		fail(404, "Table assistant room not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	applied := !assistantActionApplied(assistant, action)
	if applied {
		var member bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2)", id, user).Scan(&member); err != nil {
			fail(500, "Internal server error.")
			return
		}
		if !member {
			fail(422, "Only room participants can apply actions.")
			return
		}
		state := analysisMap(assistant["snapshot"])
		now := time.Now().UTC().Truncate(time.Second)
		switch actionType {
		case "participant.assigned":
			err = assistantAssignParticipant(state, payload, user)
		case "turn.passed", "turn.reverted", "phase.passed":
			err = assistantTurnAction(state, payload, user, actionType)
		case "life.changed", "life.set", "player.elimination.changed":
			err = assistantLifeAction(state, payload, user, actionType)
		case "commander-damage.changed":
			err = assistantCommanderDamage(state, payload, user)
		case "tracker.changed":
			err = assistantTrackerAction(state, payload, user)
		case "game.reset":
			err = assistantGameReset(state, payload, user)
		case "timer.started", "timer.paused", "timer.resumed", "timer.reset":
			err = assistantTimerAction(state, payload, user, actionType, now)
		default:
			err = errors.New("Unsupported table assistant action.")
		}
		if err != nil {
			fail(422, err.Error())
			return
		}
		appendAssistantActionLog(state, actionType, user, action, now)
		assistant, err = persistAssistantSnapshot(ctx, tx, assistant, state, action, now)
		if err != nil {
			fail(500, "Internal server error.")
			return
		}
	}
	result, err := s.assistantRoomView(ctx, tx, id, assistant)
	if err == nil && applied {
		err = queueAssistantEvent(ctx, tx, id, "action.applied", assistant, map[string]any{"type": actionType, "clientActionId": action})
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	s.flushAssistantEvents(ctx, id, 10)
	writeJSON(w, 200, map[string]any{"tableAssistantRoom": result, "applied": applied})
}
