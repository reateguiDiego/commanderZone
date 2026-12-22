package state

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjectCardZonesPrivacy(t *testing.T) {
	g := GameState{GameID: "g", Version: 1, Phase: PhasePlaying, Players: map[string]map[string]any{"a": {}, "b": {}}, Zones: map[string]PlayerZones{"a": {Hand: []string{"hand"}, Library: []string{"lib"}, Battlefield: []string{"down"}}}, Instances: map[string]CardInstanceRuntime{
		"hand": {InstanceID: "hand", CardKey: "secret-hand", OwnerID: "a", Zone: ZoneHand},
		"lib":  {InstanceID: "lib", CardKey: "secret-library", OwnerID: "a", Zone: ZoneLibrary},
		"down": {InstanceID: "down", CardKey: "secret-down", OwnerID: "a", Zone: ZoneBattlefield, FaceDown: true},
	}}
	g.Visibility.ViewerBits = map[string]uint64{"a": 1, "b": 2}
	RebuildLocIndexForRecoveryOnly(&g)
	encode := func(viewer string, member bool) string {
		b, e := json.Marshal(ProjectCardZones(g, viewer, member))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	for _, secret := range []string{"secret-hand", "secret-library", "secret-down"} {
		if strings.Contains(encode("b", true), secret) {
			t.Fatal("opponent saw", secret)
		}
		if !strings.Contains(encode("a", true), secret) {
			t.Fatal("owner missing", secret)
		}
		if strings.Contains(encode("a", false), secret) {
			t.Fatal("spectator saw", secret)
		}
	}
	g.Visibility.HandRevealAudiences = map[string][]string{"hand": {"b"}}
	if !strings.Contains(encode("b", true), "secret-hand") {
		t.Fatal("directed reveal missing")
	}
	g.Phase = PhaseMulligan
	if strings.Contains(encode("a", true), "secret-library") {
		t.Fatal("mulligan library exposed")
	}
}

func TestBootstrapRelationsAndPrivateScry(t *testing.T) {
	g := GameState{GameID: "g", Phase: PhaseMulligan, Players: map[string]map[string]any{"a": {}, "b": {}}, Zones: map[string]PlayerZones{"a": {Library: []string{"secret"}, Battlefield: []string{"token", "target"}}}, Instances: map[string]CardInstanceRuntime{
		"secret": {InstanceID: "secret", CardKey: "private-scry-key", OwnerID: "a", Zone: ZoneLibrary},
		"token":  {InstanceID: "token", CardKey: "token-copy:x", OwnerID: "a", Zone: ZoneBattlefield, TokenMeta: map[string]any{"isCopy": true, "copiedFromInstanceId": "secret"}},
		"target": {InstanceID: "target", CardKey: "public-target", OwnerID: "a", Zone: ZoneBattlefield},
	}, Mulligan: MulliganState{PlayerStatus: map[string]MulliganPlayerState{"a": {Status: MulliganStatusScrying, ScryPending: true, ScryCardInstanceID: "secret"}}}, Relations: Relations{Arrows: map[string]Relation{"arrow": {ID: "arrow", SourceID: "token", TargetID: "target"}, "private": {ID: "private", SourceID: "secret", TargetID: "target"}}, Attachments: map[string]Relation{"attachment": {ID: "attachment", SourceID: "token", TargetID: "target"}}, BattlefieldStacks: map[string]BattlefieldStack{"stack": {ID: "stack", StackedInstanceID: "token", StackTopInstanceID: "target"}}, Helpers: map[string]Relation{"helper": {ID: "helper", Meta: map[string]any{"template": "dungeon"}}}}, Stack: []StackItem{{StackID: "item", SourceInstanceID: "token", CardKey: "token-copy:x"}}}
	owner := ProjectCardZones(g, "a", true)
	opponent := ProjectCardZones(g, "b", true)
	ownerJSON, _ := json.Marshal(owner)
	opponentJSON, _ := json.Marshal(opponent)
	if !strings.Contains(string(ownerJSON), "private-scry-key") || strings.Contains(string(opponentJSON), "private-scry-key") || strings.Contains(string(opponentJSON), `"copiedFromInstanceId"`) {
		t.Fatal("private scry or copy source exposed incorrectly")
	}
	relations := opponent["relations"].(map[string]any)
	for _, key := range []string{"arrows", "attachments", "battlefieldStacks", "specialEntities", "stack"} {
		if len(relations[key].([]map[string]any)) != 1 {
			t.Fatalf("unexpected %s: %v", key, relations[key])
		}
	}
	if g.Instances["token"].TokenMeta["copiedFromInstanceId"] != "secret" {
		t.Fatal("projection mutated canonical state")
	}
}
