package main

import (
	"errors"
	"sort"
	"time"
)

var assistantPhases = []string{"untap", "upkeep", "draw", "main-1", "combat", "main-2", "end"}

func assistantRequiredInt(payload map[string]any, key string) (int, error) {
	n, ok := assistantInt(payload[key])
	if !ok {
		return 0, errors.New(key + " must be an integer.")
	}
	return n, nil
}

func assistantPlayerEliminated(player map[string]any) bool {
	return player["eliminated"] == true || bracketInt(player["life"]) <= 0
}

func assistantNextPlayer(state map[string]any) (any, bool) {
	players := append([]any{}, analysisList(state["players"])...)
	sort.SliceStable(players, func(i, j int) bool {
		return bracketInt(analysisMap(players[i])["turnOrder"]) < bracketInt(analysisMap(players[j])["turnOrder"])
	})
	current := 0
	active := analysisPath(state, "turn", "activePlayerId")
	for i, value := range players {
		if analysisMap(value)["id"] == active {
			current = i
			break
		}
	}
	for offset := 1; offset <= len(players); offset++ {
		index := (current + offset) % len(players)
		candidate := analysisMap(players[index])
		if !assistantPlayerEliminated(candidate) {
			return candidate["id"], index <= current
		}
	}
	return active, false
}

func assistantInitialPhase(state map[string]any) any {
	if analysisPath(state, "settings", "phasesEnabled") == true {
		return assistantPhases[0]
	}
	return nil
}

func assistantResetTimer(state map[string]any) {
	timer := analysisMap(state["timer"])
	if timer["mode"] == nil || timer["mode"] == "none" {
		return
	}
	timer["status"] = "idle"
	timer["remainingSeconds"] = timer["durationSeconds"]
	timer["startedAt"] = nil
}

func assistantAdvanceTurn(state map[string]any) error {
	next, round := assistantNextPlayer(state)
	if next == nil {
		return errors.New("No players available.")
	}
	turn := analysisMap(state["turn"])
	turn["activePlayerId"] = next
	number := 1
	if turn["number"] != nil {
		number = bracketInt(turn["number"])
	}
	if round {
		number++
	}
	turn["number"] = number
	turn["phaseId"] = assistantInitialPhase(state)
	assistantResetTimer(state)
	return nil
}

func assistantTurnAction(state, payload map[string]any, user, kind string) error {
	turn := analysisMap(state["turn"])
	switch kind {
	case "turn.passed":
		if !assistantCanEditGlobal(state, user) {
			return errors.New("Only the host can pass turns in this room.")
		}
		return assistantAdvanceTurn(state)
	case "turn.reverted":
		if !assistantCanEditGlobal(state, user) {
			return errors.New("Only the host can revert turns in this room.")
		}
		player, err := assistantRequiredString(payload, "activePlayerId")
		if err != nil {
			return err
		}
		number, err := assistantRequiredInt(payload, "number")
		if err != nil {
			return err
		}
		if assistantEntry(state, "players", player) == nil {
			return errors.New("Player not found.")
		}
		turn["activePlayerId"] = player
		turn["number"] = max(1, number)
		turn["phaseId"] = assistantInitialPhase(state)
		assistantResetTimer(state)
	case "phase.passed":
		if !assistantCanEditGlobal(state, user) {
			return errors.New("Only the host can pass phases in this room.")
		}
		if analysisPath(state, "settings", "phasesEnabled") != true || turn["phaseId"] == nil {
			return errors.New("Phases are disabled.")
		}
		for i, phase := range assistantPhases {
			if turn["phaseId"] != phase {
				continue
			}
			if i == len(assistantPhases)-1 {
				return assistantAdvanceTurn(state)
			}
			turn["phaseId"] = assistantPhases[i+1]
			assistantResetTimer(state)
			return nil
		}
		return errors.New("Invalid phase.")
	}
	return nil
}

func assistantTimerAction(state, payload map[string]any, user, kind string, now time.Time) error {
	timer := analysisMap(state["timer"])
	if timer["mode"] == nil || timer["mode"] == "none" {
		return errors.New("Timer is disabled.")
	}
	if timer["mode"] == "phase" && analysisPath(state, "settings", "phasesEnabled") != true {
		return errors.New("Phase timer requires phases.")
	}
	if !assistantCanEditGlobal(state, user) {
		return errors.New("Only the host can control the timer.")
	}
	switch kind {
	case "timer.started":
		duration, err := assistantRequiredInt(payload, "durationSeconds")
		if err != nil {
			return err
		}
		timer["status"] = "running"
		timer["durationSeconds"] = max(1, duration)
		timer["remainingSeconds"] = max(1, duration)
		timer["startedAt"] = atom(now)
	case "timer.paused", "timer.resumed":
		remaining, err := assistantRequiredInt(payload, "remainingSeconds")
		if err != nil {
			return err
		}
		timer["remainingSeconds"] = max(0, remaining)
		timer["status"] = "paused"
		timer["startedAt"] = nil
		if kind == "timer.resumed" {
			timer["status"] = "running"
			timer["startedAt"] = atom(now)
		}
	case "timer.reset":
		assistantResetTimer(state)
	}
	return nil
}
