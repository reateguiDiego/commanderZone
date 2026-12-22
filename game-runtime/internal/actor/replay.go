package actor

import (
	"context"
	"encoding/json"
	"fmt"

	"commanderzone/game-runtime/internal/protocol"
	"commanderzone/game-runtime/internal/state"
)

func ReplayEvents(initial state.GameState, events []protocol.EventPayloadV2, appliers []Applier) (state.GameState, error) {
	recovered := initial.Clone()
	recoveryGameID := recovered.GameID
	if recoveryGameID == "" && len(events) > 0 {
		recoveryGameID = events[0].GameID
	}
	state.NormalizeForRecovery(recoveryGameID, &recovered)
	state.RebuildLocIndexForRecoveryOnly(&recovered)
	if err := state.ValidateInvariants(recovered); err != nil {
		return state.GameState{}, err
	}
	for _, event := range events {
		if event.GameID != recovered.GameID {
			return state.GameState{}, fmt.Errorf("event game identity mismatch: %s", event.GameID)
		}
		if event.Version != recovered.Version+1 {
			return state.GameState{}, fmt.Errorf("%w: event version %d after state version %d", ErrVersionConflict, event.Version, recovered.Version)
		}
		if actorExternalNoopEvent(event.Type) {
			recovered.Version = event.Version
			continue
		}
		if err := ReplayEventWithAppliers(&recovered, eventWithoutRuntimePatchReceipt(event), appliers); err != nil {
			return state.GameState{}, err
		}
		recovered.Version = event.Version
	}
	state.RebuildLocIndexForRecoveryOnly(&recovered)
	if err := state.ValidateInvariants(recovered); err != nil {
		return state.GameState{}, err
	}
	return recovered, nil
}

func ReplayEventWithAppliers(game *state.GameState, event protocol.EventPayloadV2, appliers []Applier) error {
	if replayed, err := replayLegacyOpsEvent(game, event); replayed || err != nil {
		return err
	}

	switch event.Type {
	case "game.started":
		return nil
	case "life.changed", "turn.changed", "dice.rolled", "card.tapped", "card.face_down.changed", "card.revealed", "card.controller.changed", "card.counter.changed", "card.position.changed", "cards.position.changed", "counter.changed", "commander.damage.changed", "card.power_toughness.changed":
		return replayViaApplier(game, event, appliers)
	case "card.face_down.inspected":
		return nil
	case "card.moved", "cards.moved", "zone.reorderedByIds", "zone.move_all", "battlefield.untap_all":
		return replayViaApplier(game, event, appliers)
	case "library.reveal", "library.play_top_revealed":
		return replayViaApplier(game, event, appliers)
	case "card.token.created":
		return replayTokenCreated(game, event, appliers)
	case "card.token_copy.created", "zone.random_card.selected", "card.dungeon_marker.changed", "card.face.changed":
		return replayViaApplier(game, event, appliers)
	case "stack.card_added", "stack.item_removed", "arrow.created", "arrow.removed", "attachment.created", "attachment.removed", "battlefield_stack.created", "battlefield_stack.removed", "helper.created", "helper.updated", "helper.removed":
		return replayViaApplier(game, event, appliers)
	case "game.concede":
		return replayViaApplier(game, event, appliers)
	case "game.close":
		return replayHistoricGameClose(game, event)
	case "mulligan.player_took", "mulligan.player_kept", "mulligan.cards_bottomed", "mulligan.scry_confirmed", "mulligan.player_ready", "mulligan.completed", "game.phase_changed":
		return replayMulliganEvent(game, event)
	case "disconnect.vote.updated":
		return replayViaApplierWithType(game, event, appliers, "disconnect.vote")
	default:
		return ReplayEvent(game, event)
	}
}

// replayHistoricGameClose preserves existing streams written before the public
// owner-close command was removed. New runtime command catalogs never emit it.
func replayHistoricGameClose(game *state.GameState, event protocol.EventPayloadV2) error {
	game.Status = "finished"
	game.Phase = state.PhaseFinished
	if finishedAt, ok := event.Payload["finishedAt"].(string); ok {
		game.FinishedAt = finishedAt
	}
	if finishReason, ok := event.Payload["finishReason"].(string); ok {
		game.FinishReason = finishReason
	}
	return nil
}

func replayLegacyOpsEvent(game *state.GameState, event protocol.EventPayloadV2) (bool, error) {
	replayPayload, ok := event.Payload["replay"].(map[string]any)
	if !ok {
		return false, nil
	}
	ops, ok := replayPayload["ops"].([]any)
	if !ok {
		return true, nil
	}
	for _, rawOp := range ops {
		op, ok := rawOp.(map[string]any)
		if !ok {
			continue
		}
		switch op["op"] {
		case "mulligan.player_state.set":
			playerID, _ := op["playerId"].(string)
			if playerID == "" {
				continue
			}
			zones := game.Zones[playerID]
			if handIDs, ok := stringSliceFromAny(op["handIds"]); ok {
				zones.Hand = handIDs
			}
			if libraryIDs, ok := stringSliceFromAny(op["libraryIds"]); ok {
				zones.Library = libraryIDs
			}
			game.Zones[playerID] = zones
			if phaseString, ok := op["gamePhase"].(string); ok && phaseString != "" {
				game.Phase = state.GamePhase(phaseString)
				game.Status = phaseStatus(game.Phase)
				if game.Phase == state.PhasePlaying {
					game.Mulligan.Completed = true
				}
			}
		case "zone.cards.move":
			instanceID, _ := op["instanceId"].(string)
			to, _ := op["to"].(map[string]any)
			toPlayerID, _ := to["playerId"].(string)
			toZoneRaw, _ := to["zone"].(string)
			if instanceID == "" || toPlayerID == "" || toZoneRaw == "" {
				continue
			}
			toIndex := -1
			if index, ok := intFromAny(to["index"]); ok {
				toIndex = index
			}
			if card, ok := op["card"].(map[string]any); ok {
				mergeLegacyCardRuntimeFields(game, instanceID, card)
			}
			if _, err := state.MoveInstance(game, instanceID, toPlayerID, state.Zone(toZoneRaw), toIndex); err != nil {
				return true, err
			}
		}
	}
	state.RebuildLocIndexForRecoveryOnly(game)
	return true, nil
}

func mergeLegacyCardRuntimeFields(game *state.GameState, instanceID string, card map[string]any) {
	if game.Instances == nil {
		game.Instances = map[string]state.CardInstanceRuntime{}
	}
	instance := game.Instances[instanceID]
	if ownerID, ok := card["ownerId"].(string); ok && ownerID != "" {
		instance.OwnerID = ownerID
	}
	if controllerID, ok := card["controllerId"].(string); ok && controllerID != "" {
		instance.ControllerID = controllerID
	}
	if cardKey, ok := cardKeyFromLegacyCard(card, instanceID); ok {
		instance.CardKey = cardKey
	}
	if printID, ok := card["printId"].(string); ok && printID != "" {
		instance.PrintID = printID
	}
	if cardVersion, ok := card["cardVersion"].(string); ok && cardVersion != "" {
		instance.CardVersion = cardVersion
	}
	if language, ok := card["language"].(string); ok && language != "" {
		instance.Language = language
	}
	if tapped, ok := card["tapped"].(bool); ok {
		instance.Tapped = tapped
	}
	if faceDown, ok := card["faceDown"].(bool); ok {
		instance.FaceDown = faceDown
	}
	if rotation, ok := intFromAny(card["rotation"]); ok {
		instance.Rotation = rotation
	}
	if position, ok := card["position"].(map[string]any); ok {
		instance.Position = cloneMap(position)
	}
	game.Instances[instanceID] = instance
}

func cardKeyFromLegacyCard(card map[string]any, instanceID string) (string, bool) {
	if tokenMeta, ok := card["tokenMeta"].(map[string]any); ok {
		if key, ok := tokenMeta["templateCardKey"].(string); ok && key != "" {
			return key, true
		}
	}
	if scryfallID, ok := card["scryfallId"].(string); ok && scryfallID != "" {
		return scryfallID + ":card", true
	}
	if instanceID != "" {
		return "instance:" + instanceID, true
	}
	return "", false
}

func stringSliceFromAny(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok || text == "" {
			continue
		}
		out = append(out, text)
	}
	return out, true
}

func ReplayEvent(game *state.GameState, event protocol.EventPayloadV2) error {
	switch event.Type {
	case "library.draw", "library.draw_many":
		playerID, err := stringField(event.Payload, "playerId")
		if err != nil {
			return err
		}
		instanceIDs, err := stringSliceField(event.Payload, "instanceIds")
		if err != nil {
			return err
		}
		for _, instanceID := range instanceIDs {
			if _, err := state.MoveInstance(game, instanceID, playerID, state.ZoneHand, -1); err != nil {
				return err
			}
		}
		return nil
	case "library.reveal_top", "library.view":
		return nil
	case "library.reorder_top":
		playerID, err := stringField(event.Payload, "playerId")
		if err != nil {
			return err
		}
		instanceIDs, err := stringSliceField(event.Payload, "instanceIds")
		if err != nil {
			return err
		}
		return state.NewLibraryOps().ReorderTop(game, playerID, instanceIDs)
	case "library.move_top":
		playerID, err := stringField(event.Payload, "playerId")
		if err != nil {
			return err
		}
		instanceIDs, err := stringSliceField(event.Payload, "instanceIds")
		if err != nil {
			return err
		}
		targetPlayerID := playerID
		if value, ok := event.Payload["targetPlayerId"].(string); ok && value != "" {
			targetPlayerID = value
		}
		destinationRaw, err := stringField(event.Payload, "destination")
		if err != nil {
			return err
		}
		destination := state.Zone(destinationRaw)
		if destination == state.ZoneLibrary {
			_, err = state.NewLibraryOps().MoveTopToBottom(game, playerID, len(instanceIDs))
			return err
		}
		_, err = state.NewLibraryOps().MoveTopToPlayerZone(game, playerID, len(instanceIDs), targetPlayerID, destination)
		if err != nil {
			return err
		}
		if destination == state.ZoneBattlefield && len(instanceIDs) == 1 {
			if position, ok := event.Payload["position"].(map[string]any); ok {
				instance := game.Instances[instanceIDs[0]]
				instance.Position = cloneMap(position)
				game.Instances[instanceIDs[0]] = instance
			}
		}
		return nil
	case "library.put_top", "library.put_bottom":
		playerID, err := stringField(event.Payload, "playerId")
		if err != nil {
			return err
		}
		instanceID, err := stringField(event.Payload, "instanceId")
		if err != nil {
			return err
		}
		if _, err := state.RemoveFromCurrentZone(game, instanceID); err != nil {
			return err
		}
		if event.Type == "library.put_top" {
			return state.NewLibraryOps().PutOnTop(game, playerID, instanceID)
		}
		return state.NewLibraryOps().PutOnBottom(game, playerID, instanceID)
	case "library.shuffle":
		playerID, err := stringField(event.Payload, "playerId")
		if err != nil {
			return err
		}
		if seed, ok := intField(event.Payload, "shuffleSeed"); ok {
			algorithm, _ := event.Payload["shuffleAlgorithm"].(string)
			if algorithm != "" && algorithm != state.DeterministicShuffleAlgorithm {
				return fmt.Errorf("%w: shuffleAlgorithm", ErrInvalidPayloadField)
			}
			if seed < 0 || int64(seed) > int64(^uint32(0)) {
				return fmt.Errorf("%w: shuffleSeed", ErrInvalidPayloadField)
			}
			return state.NewLibraryOps().ShuffleWithSeed(game, playerID, uint32(seed))
		}
		libraryOrder, err := stringSliceField(event.Payload, "libraryOrder")
		if err != nil {
			return err
		}
		zones := game.Zones[playerID]
		zones.Library = append([]string(nil), libraryOrder...)
		game.Zones[playerID] = zones
		state.ReindexZone(game, playerID, state.ZoneLibrary)
		return nil
	default:
		return fmt.Errorf("%w: %s", ErrUnknownCommand, event.Type)
	}
}

func replayMulliganEvent(game *state.GameState, event protocol.EventPayloadV2) error {
	if phaseValue, ok := event.Payload["phase"].(state.GamePhase); ok {
		game.Phase = phaseValue
		game.Status = phaseStatus(phaseValue)
	} else if phaseString, ok := event.Payload["phase"].(string); ok && phaseString != "" {
		game.Phase = state.GamePhase(phaseString)
		game.Status = phaseStatus(game.Phase)
	}
	if event.Type == "game.phase_changed" {
		return nil
	}
	playerID, hasPlayer := event.Payload["playerId"].(string)
	if hasPlayer && playerID != "" {
		if replayed, err := replayLegacyMulliganZoneSnapshot(game, event, playerID); replayed || err != nil {
			if err != nil {
				return err
			}
		} else {
			if err := replayCompactMulliganOperation(game, event, playerID); err != nil {
				return err
			}
		}
	}
	if mulligan, ok := mulliganStateFromAny(event.Payload["mulligan"]); ok {
		game.Mulligan = mulligan.Clone()
	}
	state.RebuildLocIndexForRecoveryOnly(game)
	return nil
}

func replayLegacyMulliganZoneSnapshot(game *state.GameState, event protocol.EventPayloadV2, playerID string) (bool, error) {
	zones := game.Zones[playerID]
	replayed := false
	if handIDs, err := stringSliceField(event.Payload, "handIds"); err == nil {
		zones.Hand = handIDs
		replayed = true
	}
	if libraryOrder, err := stringSliceField(event.Payload, "libraryOrder"); err == nil {
		zones.Library = libraryOrder
		replayed = true
	}
	if replayed {
		game.Zones[playerID] = zones
	}
	return replayed, nil
}

func replayCompactMulliganOperation(game *state.GameState, event protocol.EventPayloadV2, playerID string) error {
	switch event.Type {
	case "mulligan.player_took":
		seed, ok := intField(event.Payload, "shuffleSeed")
		if !ok {
			return nil
		}
		algorithm, _ := event.Payload["shuffleAlgorithm"].(string)
		if algorithm != "" && algorithm != state.DeterministicShuffleAlgorithm {
			return fmt.Errorf("%w: shuffleAlgorithm", ErrInvalidPayloadField)
		}
		if seed < 0 || int64(seed) > int64(^uint32(0)) {
			return fmt.Errorf("%w: shuffleSeed", ErrInvalidPayloadField)
		}
		drawCount, ok := intField(event.Payload, "drawCount")
		if !ok || drawCount < 0 {
			return fmt.Errorf("%w: drawCount", ErrInvalidPayloadField)
		}
		handIDs := append([]string(nil), game.Zones[playerID].Hand...)
		if err := moveHandToLibraryAndShuffle(game, playerID, handIDs, uint32(seed)); err != nil {
			return err
		}
		_, err := state.NewLibraryOps().DrawMany(game, playerID, drawCount)
		return err
	case "mulligan.player_kept", "mulligan.cards_bottomed":
		bottomedIDs, err := stringSliceField(event.Payload, "bottomedIds")
		if err != nil || len(bottomedIDs) == 0 {
			return nil
		}
		return replayMulliganBottomed(game, playerID, bottomedIDs)
	case "mulligan.scry_confirmed":
		choice, _ := event.Payload["choice"].(string)
		if choice != "bottom" {
			return nil
		}
		movedIDs, err := stringSliceField(event.Payload, "movedIds")
		if err != nil || len(movedIDs) == 0 {
			if topID, _ := event.Payload["topId"].(string); topID != "" {
				movedIDs = []string{topID}
			}
		}
		if len(movedIDs) == 0 {
			return nil
		}
		moved, err := state.NewLibraryOps().MoveTopToBottom(game, playerID, len(movedIDs))
		if err != nil {
			return err
		}
		for index, instanceID := range movedIDs {
			if index >= len(moved) || moved[index] != instanceID {
				return fmt.Errorf("%w: movedIds", ErrInvalidPayloadField)
			}
		}
		return nil
	default:
		return nil
	}
}

func replayMulliganBottomed(game *state.GameState, playerID string, bottomedIDs []string) error {
	for _, instanceID := range bottomedIDs {
		if _, err := state.RemoveFromCurrentZone(game, instanceID); err != nil {
			return err
		}
	}
	return state.NewLibraryOps().PutManyOnBottom(game, playerID, bottomedIDs)
}

func mulliganStateFromAny(value any) (state.MulliganState, bool) {
	switch typed := value.(type) {
	case state.MulliganState:
		return typed.Clone(), true
	case map[string]any:
		payload, err := json.Marshal(typed)
		if err != nil {
			return state.MulliganState{}, false
		}
		var mulligan state.MulliganState
		if err := json.Unmarshal(payload, &mulligan); err != nil {
			return state.MulliganState{}, false
		}
		return mulligan.Clone(), true
	default:
		return state.MulliganState{}, false
	}
}

func replayViaApplier(game *state.GameState, event protocol.EventPayloadV2, appliers []Applier) error {
	return replayViaApplierWithType(game, event, appliers, event.Type)
}

func replayViaApplierWithType(game *state.GameState, event protocol.EventPayloadV2, appliers []Applier, commandType string) error {
	for _, applier := range appliers {
		if applier.Type() != commandType {
			continue
		}
		command := protocol.CommandEnvelopeV2{
			GameID:         event.GameID,
			BaseVersion:    game.Version,
			ClientActionID: event.ClientActionID,
			Type:           commandType,
			Payload:        cloneMap(event.Payload),
		}
		_, err := applier.Apply(context.Background(), game, command, NewPatchEmitter())
		return err
	}
	return fmt.Errorf("%w: %s", ErrUnknownCommand, commandType)
}

// Token creation persists the applied instances, including their positions and stats.
func replayTokenCreated(game *state.GameState, event protocol.EventPayloadV2, appliers []Applier) error {
	raw, err := json.Marshal(event.Payload["tokens"])
	if err != nil {
		return err
	}
	var tokens []map[string]any
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return err
	}
	if len(tokens) == 0 {
		return replayViaApplier(game, event, appliers)
	}
	playerID, err := stringField(event.Payload, "playerId")
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(tokens))
	for _, token := range tokens {
		id, err := stringField(token, "instanceId")
		if err != nil {
			return err
		}
		cardKey, err := stringField(token, "cardKey")
		if err != nil {
			return err
		}
		counters := map[string]int{}
		for name, value := range mapField(token, "counters") {
			if count, ok := intFromAny(value); ok {
				counters[name] = count
			}
		}
		stats := map[string]any{}
		for _, name := range []string{"power", "toughness", "loyalty", "defense", "saga"} {
			if value, ok := token[name]; ok {
				stats[name] = value
			}
		}
		game.Instances[id] = state.CardInstanceRuntime{InstanceID: id, CardKey: cardKey, OwnerID: playerID, ControllerID: playerID, Zone: state.ZoneBattlefield, IsToken: true, TokenMeta: mapField(token, "tokenMeta"), Position: mapField(token, "position"), Counters: counters, MutableStats: stats, VisibleToMask: 1}
		ids = append(ids, id)
	}
	_, err = state.NewZoneOps().AddMany(game, playerID, state.ZoneBattlefield, ids, state.ZoneInsertAppend)
	return err
}
