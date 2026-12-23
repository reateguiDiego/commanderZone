package main

import (
	"errors"
	"sort"
)

func assistantResetOrder(state map[string]any, raw any) map[string]int {
	players := analysisList(state["players"])
	requested := analysisList(raw)
	if len(requested) != len(players) {
		return nil
	}
	order := map[string]int{}
	for i, value := range requested {
		id, ok := value.(string)
		if !ok || id == "" || assistantEntry(state, "players", id) == nil {
			return nil
		}
		if _, duplicate := order[id]; duplicate {
			return nil
		}
		order[id] = i
	}
	return order
}

func assistantResetValues(raw any) any {
	values := map[string]any{}
	for key := range analysisMap(raw) {
		values[key] = 0
	}
	return phpArray(values)
}

func assistantGameReset(state, payload map[string]any, user string) error {
	if !assistantCanEditGlobal(state, user) {
		return errors.New("Only the host can reset this room.")
	}
	turnOrder := assistantResetOrder(state, payload["turnOrder"])
	seatOrder := assistantResetOrder(state, payload["seatOrder"])
	players := analysisList(state["players"])
	for _, value := range players {
		player := analysisMap(value)
		id := deckString(player["id"])
		if n, ok := turnOrder[id]; ok {
			player["turnOrder"] = n
		}
		if n, ok := seatOrder[id]; ok {
			player["seatIndex"] = n
		}
		life := 40
		if initial := analysisPath(state, "settings", "initialLife"); initial != nil {
			life = bracketInt(initial)
		}
		if initial := player["startingLife"]; initial != nil {
			life = bracketInt(initial)
		}
		player["life"] = life
		player["eliminated"] = false
		player["trackers"] = assistantResetValues(player["trackers"])
	}
	ordered := append([]any{}, players...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return bracketInt(analysisMap(ordered[i])["turnOrder"]) < bracketInt(analysisMap(ordered[j])["turnOrder"])
	})
	var active any
	if len(ordered) > 0 {
		active = analysisMap(ordered[0])["id"]
	}
	state["turn"] = map[string]any{"activePlayerId": active, "number": 1, "phaseId": assistantInitialPhase(state)}
	assistantResetTimer(state)
	state["globalTrackers"] = assistantResetValues(state["globalTrackers"])
	damage := map[string]any{}
	for _, target := range players {
		id := deckString(analysisMap(target)["id"])
		if id == "" {
			continue
		}
		values := map[string]any{}
		for _, source := range players {
			sid := deckString(analysisMap(source)["id"])
			if sid != "" && sid != id {
				values[sid] = 0
			}
		}
		damage[id] = phpArray(values)
	}
	state["commanderDamage"] = phpArray(damage)
	state["actionLog"] = []any{}
	return nil
}
