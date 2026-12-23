package state

import (
	"sort"
	"strconv"
)

// ProjectCardZones produces the viewer-specific compact card projection.
// Hidden hand slots use synthetic identifiers and hidden library cards are
// omitted. The canonical state and its visibility indexes remain private.
func ProjectCardZones(game GameState, viewer string, member bool) map[string]any {
	players := map[string]any{}
	instances := map[string]any{}
	for playerID, player := range game.Players {
		zones := game.Zones[playerID]
		own := member && playerID == viewer
		cards := map[string]any{}
		counts := map[string]int{}
		for zone, ids := range map[string][]string{
			"hand": zones.Hand, "library": zones.Library, "battlefield": zones.Battlefield,
			"graveyard": zones.Graveyard, "exile": zones.Exile, "command": zones.Command,
		} {
			counts[zone] = len(ids)
			visible := []map[string]any{}
			for index, id := range ids {
				instance, ok := game.Instances[id]
				if !ok {
					continue
				}
				canSee := cardIdentityVisible(game, viewer, member, playerID, zone, id, instance)
				if zone == "library" && !canSee {
					continue
				}
				if zone == "hand" && !canSee {
					placeholder := playerID + "-hidden-hand-" + strconv.Itoa(index)
					visible = append(visible, map[string]any{"instanceId": placeholder, "ownerId": playerID, "controllerId": playerID, "name": "Hidden card", "hidden": true, "tapped": false, "faceDown": true, "zone": "hand"})
					continue
				}
				var card map[string]any
				if !canSee {
					card = map[string]any{"instanceId": id, "ownerId": instance.OwnerID, "controllerId": instance.ControllerID, "name": "Face-down card", "hidden": true, "faceDown": true, "zone": zone, "tapped": instance.Tapped, "rotation": instance.Rotation, "position": instance.Position, "counters": instance.Counters}
				} else {
					card = map[string]any{"instanceId": id, "cardKey": instance.CardKey, "printId": instance.PrintID, "cardVersion": instance.CardVersion, "ownerId": instance.OwnerID, "controllerId": instance.ControllerID, "zone": zone, "isCommander": instance.IsCommander, "isToken": instance.IsToken, "tokenMeta": instance.TokenMeta, "tapped": instance.Tapped, "rotation": instance.Rotation, "counters": instance.Counters, "mutableStats": instance.MutableStats, "faceRuntimeStats": instance.FaceRuntimeStats, "position": instance.Position, "faceDown": instance.FaceDown, "activeFaceIndex": instance.ActiveFace}
				}
				if zone != "battlefield" {
					card["tapped"] = false
					card["rotation"] = 0
				}
				visible = append(visible, card)
				instances[id] = card
			}
			cards[zone] = visible
		}
		projected := map[string]any{"playerId": playerID, "zones": cards, "zoneCounts": counts, "handCount": counts["hand"]}
		for _, key := range []string{"life", "status", "isOnline", "deckName", "colorIdentity", "backgroundName", "sleevesName", "commanderDamage", "counters", "concededAt"} {
			if value, ok := player[key]; ok {
				projected[key] = value
			}
		}
		if game.Phase == PhaseMulligan {
			m := game.Mulligan.PlayerStatus[playerID]
			v := map[string]any{"handCount": counts["hand"], "mulligansTaken": m.MulliganCount, "effectiveMulligans": m.EffectiveMulligans, "status": m.Status, "ready": game.Mulligan.ReadyPlayers[playerID] || m.Status == MulliganStatusReady}
			if own {
				v["bottomSelectionCount"] = m.CardsToBottom
				v["needsBottomSelection"] = m.BottomPending
				v["bottomOrderMode"] = m.BottomOrderMode
				v["needsScryAfterKeep"] = m.ScryPending
				if m.ScryPending && m.Status == MulliganStatusScrying && len(zones.Library) > 0 && zones.Library[0] == m.ScryCardInstanceID {
					if card, ok := game.Instances[m.ScryCardInstanceID]; ok && card.OwnerID == viewer {
						v["scryCardInstanceId"] = card.InstanceID
						v["scryCardKey"] = card.CardKey
					}
				}
			}
			projected["mulligan"] = v
		}
		revealed := []int{}
		for i, id := range zones.Hand {
			if len(game.Visibility.HandRevealAudiences[id]) > 0 || game.Visibility.InstanceMasks[id] != 0 {
				revealed = append(revealed, i)
			}
		}
		projected["revealedHandIndexes"] = revealed
		window, hasWindow := game.Visibility.TopRevealWindows[playerID]
		projected["topLibraryRevealMarker"] = hasWindow && window.Epoch == game.Visibility.LibraryEpochByOwner[playerID] && window.Count > 0
		projected["playTopLibraryRevealed"] = own && player["playTopLibraryRevealed"] == true
		if own && hasWindow {
			projected["topLibraryRevealedTo"] = window.To
		}
		players[playerID] = projected
	}
	for _, raw := range instances {
		card := raw.(map[string]any)
		meta, ok := card["tokenMeta"].(map[string]any)
		if !ok {
			continue
		}
		source, _ := meta["copiedFromInstanceId"].(string)
		if source != "" && instances[source] == nil {
			meta = cloneAnyMap(meta)
			delete(meta, "copiedFromInstanceId")
			card["tokenMeta"] = meta
		}
	}
	return map[string]any{"gameId": game.GameID, "version": game.Version, "gamePhase": game.Phase, "status": game.Status, "players": players, "instances": instances, "turn": game.Turn, "sharedCounters": game.SharedCounters, "disconnectVotes": game.DisconnectVotes, "mulligan": map[string]any{"rule": game.Mulligan.Rule, "firstMulliganFree": game.Mulligan.FirstMulliganFree}, "relations": projectBootstrapRelations(game, instances)}
}

func cardIdentityVisible(game GameState, viewer string, member bool, player, zone, id string, card CardInstanceRuntime) bool {
	own := member && viewer == player
	if zone == "library" && game.Phase == PhaseMulligan {
		return false
	}
	if zone == "library" {
		location, exists := game.Loc[id]
		return own || member && exists && game.canViewerSeeTopRevealWindow(viewer, location)
	}
	if card.FaceDown && !(member && viewer == card.OwnerID) {
		return member && game.Visibility.ViewerBits[viewer] != 0 && game.Visibility.ViewerBits[viewer]&(card.VisibleToMask|game.Visibility.InstanceMasks[id]) != 0 && zone != "library"
	}
	switch zone {
	case "hand":
		if own {
			return true
		}
		if !member {
			return false
		}
		for _, recipient := range game.Visibility.HandRevealAudiences[id] {
			if recipient == viewer || recipient == "all" {
				return true
			}
		}
		return game.Visibility.ViewerBits[viewer]&(card.VisibleToMask|game.Visibility.InstanceMasks[id]) != 0
	default:
		return true
	}
}

func projectBootstrapRelations(game GameState, instances map[string]any) map[string]any {
	arrows, attachments, stacks, helpers, stack := []map[string]any{}, []map[string]any{}, []map[string]any{}, []map[string]any{}, []map[string]any{}
	for _, r := range game.Relations.Arrows {
		if instances[r.SourceID] == nil || instances[r.TargetID] == nil {
			continue
		}
		arrows = append(arrows, map[string]any{"id": r.ID, "ownerId": r.Meta["ownerId"], "fromInstanceId": r.SourceID, "toInstanceId": r.TargetID, "color": r.Meta["color"], "createdAt": r.Meta["createdAt"]})
	}
	for _, r := range game.Relations.Attachments {
		if instances[r.SourceID] == nil || instances[r.TargetID] == nil {
			continue
		}
		attachments = append(attachments, map[string]any{"id": r.ID, "ownerId": r.Meta["ownerId"], "equipmentInstanceId": r.SourceID, "attachedToInstanceId": r.TargetID, "createdAt": r.Meta["createdAt"]})
	}
	for _, r := range game.Relations.BattlefieldStacks {
		if instances[r.StackedInstanceID] == nil || instances[r.StackTopInstanceID] == nil {
			continue
		}
		stacks = append(stacks, map[string]any{"id": r.ID, "ownerId": r.OwnerID, "stackedInstanceId": r.StackedInstanceID, "stackTopInstanceId": r.StackTopInstanceID, "createdAt": r.CreatedAt})
	}
	for _, r := range game.Relations.Helpers {
		h := map[string]any{"id": r.ID}
		for _, key := range []string{"template", "scope", "ownerPlayerId", "state", "createdAt", "card"} {
			h[key] = r.Meta[key]
		}
		helpers = append(helpers, h)
	}
	for _, r := range game.Stack {
		item := map[string]any{"id": r.StackID, "stackId": r.StackID, "kind": "card", "controllerId": r.ControllerID, "text": r.Text, "createdAt": r.Meta["createdAt"]}
		if kind, ok := r.Meta["kind"].(string); ok && kind != "" {
			item["kind"] = kind
		}
		if card, ok := instances[r.SourceInstanceID].(map[string]any); ok {
			item["sourceInstanceId"] = r.SourceInstanceID
			if card["hidden"] != true && card["cardKey"] != nil {
				item["cardRef"] = card["cardKey"]
				item["cardKey"] = card["cardKey"]
			}
		}
		stack = append(stack, item)
	}
	for _, list := range [][]map[string]any{arrows, attachments, stacks, helpers} {
		sort.Slice(list, func(i, j int) bool { return list[i]["id"].(string) < list[j]["id"].(string) })
	}
	return map[string]any{"arrows": arrows, "attachments": attachments, "battlefieldStacks": stacks, "specialEntities": helpers, "stack": stack}
}
