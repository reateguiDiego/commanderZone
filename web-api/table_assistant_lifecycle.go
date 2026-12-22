package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s service) removeAssistantParticipant(ctx context.Context, tx pgx.Tx, room, user string) (bool, error) {
	assistant, err := readObject(ctx, tx, "SELECT to_jsonb(a) FROM table_assistant_room a WHERE room_id=$1 FOR UPDATE", room)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	state := analysisMap(assistant["snapshot"])
	participant := assistantParticipantForUser(state, user)
	if participant == nil {
		return false, nil
	}
	participantID := participant["id"]
	// Keep the seat and game history, and retain the participant record for
	// reconnection. Release the assignment so it cannot retain edit rights.
	participant["connected"] = false
	participant["assignedPlayerId"] = nil
	for _, value := range analysisList(state["players"]) {
		player := analysisMap(value)
		if player["assignedParticipantId"] == participantID {
			player["assignedParticipantId"] = nil
			player["assignedUserId"] = nil
		}
	}
	assistant, err = persistAssistantSnapshot(ctx, tx, assistant, state, nil, time.Now().UTC())
	if err != nil {
		return false, err
	}
	return true, queueAssistantEvent(ctx, tx, room, "participant.left", assistant, map[string]any{"userId": user})
}
