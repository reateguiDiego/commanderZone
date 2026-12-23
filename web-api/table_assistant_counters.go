package main

import "errors"

func assistantEditablePlayer(state map[string]any, user, id string) (map[string]any, error) {
	player := assistantEntry(state, "players", id)
	if player == nil {
		return nil, errors.New("Player not found.")
	}
	if !assistantCanEditPlayer(state, user, id) {
		return nil, errors.New("You cannot edit this player.")
	}
	return player, nil
}

func assistantMoveFromEliminated(state map[string]any) {
	active := analysisPath(state, "turn", "activePlayerId")
	player := assistantEntry(state, "players", deckString(active))
	if player == nil || !assistantPlayerEliminated(player) {
		return
	}
	next, _ := assistantNextPlayer(state)
	if next != nil && next != active {
		_ = assistantAdvanceTurn(state)
	}
}

func assistantLifeAction(state, payload map[string]any, user, kind string) error {
	id, err := assistantRequiredString(payload, "playerId")
	if err != nil {
		return err
	}
	var value int
	if kind == "life.changed" {
		value, err = assistantRequiredInt(payload, "delta")
	} else if kind == "life.set" {
		value, err = assistantRequiredInt(payload, "life")
	}
	if err != nil {
		return err
	}
	player, err := assistantEditablePlayer(state, user, id)
	if err != nil {
		return err
	}
	switch kind {
	case "life.changed":
		player["life"] = bracketInt(player["life"]) + value
		player["eliminated"] = bracketInt(player["life"]) <= 0
	case "life.set":
		player["life"] = value
		player["eliminated"] = value <= 0
	case "player.elimination.changed":
		player["eliminated"] = assistantBool(payload["eliminated"])
	}
	assistantMoveFromEliminated(state)
	return nil
}

func assistantCommanderDamage(state, payload map[string]any, user string) error {
	if analysisPath(state, "settings", "commanderDamageEnabled") != true {
		return errors.New("Commander damage is disabled.")
	}
	target, err := assistantRequiredString(payload, "targetPlayerId")
	if err != nil {
		return err
	}
	source, err := assistantRequiredString(payload, "sourcePlayerId")
	if err != nil {
		return err
	}
	delta, err := assistantRequiredInt(payload, "delta")
	if err != nil {
		return err
	}
	if _, err = assistantEditablePlayer(state, user, target); err != nil {
		return err
	}
	damage := analysisMap(analysisMap(state["commanderDamage"])[target])
	if target == source || damage == nil {
		return errors.New("Invalid commander damage target.")
	}
	damage[source] = max(0, bracketInt(damage[source])+delta)
	return nil
}

func assistantTrackerAction(state, payload map[string]any, user string) error {
	tracker, err := assistantRequiredString(payload, "trackerId")
	if err != nil {
		return err
	}
	value, err := assistantRequiredInt(payload, "value")
	if err != nil {
		return err
	}
	active := false
	for _, id := range analysisList(analysisPath(state, "settings", "activeTrackerIds")) {
		if id == tracker {
			active = true
			break
		}
	}
	if !active {
		return errors.New("Tracker is not active.")
	}
	if member(tracker, "poison|commander-tax|energy|experience") {
		id, err := assistantRequiredString(payload, "playerId")
		if err != nil {
			return err
		}
		player, err := assistantEditablePlayer(state, user, id)
		if err != nil {
			return err
		}
		trackers := analysisMap(player["trackers"])
		if trackers == nil {
			trackers = map[string]any{}
			player["trackers"] = trackers
		}
		trackers[tracker] = value
		assistantMoveFromEliminated(state)
		return nil
	}
	if !member(tracker, "monarch|initiative|storm") || !assistantCanEditGlobal(state, user) {
		return errors.New("Invalid global tracker action.")
	}
	trackers := analysisMap(state["globalTrackers"])
	if trackers == nil {
		trackers = map[string]any{}
		state["globalTrackers"] = trackers
	}
	trackers[tracker] = value
	return nil
}
