package state

import (
	"encoding/json"
	"testing"
)

func TestCardInstanceRuntimeAcceptsEmptyArrayCountersFromLegacyJSON(t *testing.T) {
	payload := []byte(`{
		"instanceId": "i1",
		"cardKey": "card:plains",
		"ownerId": "p1",
		"controllerId": "p1",
		"zone": "hand",
		"counters": []
	}`)

	var instance CardInstanceRuntime
	if err := json.Unmarshal(payload, &instance); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if instance.Counters == nil {
		t.Fatal("counters should be normalized to an empty map")
	}
	if len(instance.Counters) != 0 {
		t.Fatalf("counters got %#v want empty", instance.Counters)
	}
}

func TestCardInstanceRuntimePreservesObjectCounters(t *testing.T) {
	payload := []byte(`{
		"instanceId": "i1",
		"cardKey": "card:plains",
		"ownerId": "p1",
		"controllerId": "p1",
		"zone": "battlefield",
		"counters": {"charge": 2}
	}`)

	var instance CardInstanceRuntime
	if err := json.Unmarshal(payload, &instance); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got := instance.Counters["charge"]; got != 2 {
		t.Fatalf("charge counter got %d want 2", got)
	}
}

func TestRelationsAcceptsLegacyEmptyArrayMaps(t *testing.T) {
	payload := []byte(`{
		"attachments": [],
		"arrows": [],
		"helpers": [],
		"indexes": {
			"attachmentsByEquipment": [],
			"attachmentsByTarget": [],
			"arrowsBySource": [],
			"arrowsByTarget": []
		}
	}`)

	var relations Relations
	if err := json.Unmarshal(payload, &relations); err != nil {
		t.Fatalf("expected legacy empty relation arrays to decode: %v", err)
	}
	if len(relations.Attachments) != 0 || len(relations.Arrows) != 0 || len(relations.Helpers) != 0 {
		t.Fatalf("expected empty relation maps, got %#v", relations)
	}
	if relations.Indexes.BySource == nil || relations.Indexes.ByTarget == nil {
		t.Fatalf("expected relation indexes to be initialized, got %#v", relations.Indexes)
	}
}

func TestGameStateAcceptsLegacyGamePhaseAndNormalizesRecoveryMaps(t *testing.T) {
	payload := []byte(`{
		"gameId": "game-1",
		"version": 1,
		"status": "active",
		"gamePhase": "MULLIGAN",
		"players": {},
		"turn": {},
		"instances": {},
		"zones": {},
		"loc": {},
		"visibility": {},
		"relations": {}
	}`)

	var game GameState
	if err := json.Unmarshal(payload, &game); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	NormalizeForRecovery("game-1", &game)
	if game.Phase != PhaseMulligan {
		t.Fatalf("phase got %q want %q", game.Phase, PhaseMulligan)
	}
	if game.Visibility.InstanceMasks == nil || game.Relations.Attachments == nil || game.Mulligan.PlayerStatus == nil {
		t.Fatalf("expected recovery maps to be initialized: %#v", game)
	}
}

func TestGameStateNormalizesEmptyDisconnectVotesArray(t *testing.T) {
	payload := []byte(`{
		"gameId": "game-1",
		"version": 1,
		"status": "active",
		"players": {},
		"turn": {},
		"disconnectVotes": [],
		"instances": {},
		"zones": {},
		"loc": {},
		"visibility": {},
		"relations": {}
	}`)

	var game GameState
	if err := json.Unmarshal(payload, &game); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if game.DisconnectVotes == nil || len(game.DisconnectVotes) != 0 {
		t.Fatalf("disconnectVotes = %#v, want empty map", game.DisconnectVotes)
	}
}

func TestGameStatePreservesPresenceGenerationsForRecovery(t *testing.T) {
	payload := []byte(`{
		"gameId": "game-1",
		"version": 3,
		"status": "active",
		"players": {},
		"turn": {},
		"disconnectVotes": [],
		"presenceGenerations": {"p2": 1234},
		"instances": {},
		"zones": {},
		"loc": {},
		"visibility": {},
		"relations": {}
	}`)

	var game GameState
	if err := json.Unmarshal(payload, &game); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if game.PresenceGenerations["p2"] != 1234 {
		t.Fatalf("presence generations = %#v, want p2=1234", game.PresenceGenerations)
	}
}

func TestNormalizeForRecoveryMigratesTailTopLibrariesToTopFirst(t *testing.T) {
	game := GameState{
		GameID:  "game-1",
		Players: map[string]map[string]any{"p1": {"libraryOrientation": "tail_top"}},
		Zones:   map[string]PlayerZones{"p1": {Library: []string{"bottom", "top"}}},
		Loc:     map[string]Location{},
	}

	NormalizeForRecovery("game-1", &game)
	if got, want := join(game.Zones["p1"].Library), "top,bottom"; got != want {
		t.Fatalf("library got %s want %s", got, want)
	}
	if got := game.Players["p1"]["libraryOrientation"]; got != "top_first" {
		t.Fatalf("orientation got %#v want top_first", got)
	}
}

func TestInitialGenerousMulliganProjectionBeforeFirstCommand(t *testing.T) {
	game := GameState{
		GameID: "game-1", Version: 1, Phase: PhaseMulligan,
		Players: map[string]map[string]any{"p1": {}, "p2": {}},
		Zones: map[string]PlayerZones{
			"p1": {Hand: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}},
			"p2": {Hand: []string{"11", "12", "13", "14", "15", "16", "17"}},
		},
		Mulligan: MulliganState{Rule: "GENEROUS", PlayerStatus: map[string]MulliganPlayerState{
			"p2": {Status: MulliganStatusReady, MulliganCount: 2},
		}},
	}
	NormalizeForRecovery(game.GameID, &game)
	projection := ProjectCardZones(game, "p1", true)
	players := projection["players"].(map[string]any)
	own := players["p1"].(map[string]any)["mulligan"].(map[string]any)
	if own["status"] != MulliganStatusDeciding || own["bottomSelectionCount"] != 3 || own["needsBottomSelection"] != true || own["bottomOrderMode"] != "RANDOM_SERVER_SIDE" {
		t.Fatalf("initial mulligan projection = %#v", own)
	}
	opponent := players["p2"].(map[string]any)["mulligan"].(map[string]any)
	if _, exists := opponent["bottomSelectionCount"]; exists {
		t.Fatal("opponent bottom selection leaked")
	}
	if game.Mulligan.PlayerStatus["p2"].MulliganCount != 2 || game.Mulligan.PlayerStatus["p2"].Status != MulliganStatusReady {
		t.Fatal("existing mulligan state changed")
	}
}
