package main

import (
	"testing"
	"time"
)

func TestAssistantParticipantAssignmentPermissions(t *testing.T) {
	state := assistantInitialState("01234567-0000-7000-8000-000000000001", map[string]any{"id": "host"}, map[string]any{"mode": "per-player-device"}, 4, time.Now())
	assistantAttachParticipant(state, map[string]any{"id": "guest"}, nil, time.Now())
	assistantAttachParticipant(state, map[string]any{"id": "other"}, nil, time.Now())
	if !assistantCanEditPlayer(state, "guest", "player-2") || assistantCanEditPlayer(state, "guest", "player-1") || assistantCanEditGlobal(state, "guest") {
		t.Fatal("initial permissions invalid")
	}
	if err := assistantAssignParticipant(state, map[string]any{"participantId": "participant-2", "playerId": "player-3"}, "guest"); err == nil {
		t.Fatal("guest assigned a position")
	}
	if err := assistantAssignParticipant(state, map[string]any{"participantId": "participant-2", "playerId": "player-3"}, "host"); err != nil {
		t.Fatal(err)
	}
	if assistantCanEditPlayer(state, "other", "player-3") || assistantCanEditPlayer(state, "guest", "player-2") || !assistantCanEditPlayer(state, "guest", "player-3") {
		t.Fatal("reassignment did not transfer permission")
	}
	if assistantEntry(state, "players", "player-2")["assignedParticipantId"] != nil {
		t.Fatal("previous position still assigned")
	}
	if !assistantCanEditGlobal(state, "host") || !assistantCanEditPlayer(state, "host", "player-3") {
		t.Fatal("host lost permission")
	}
}
