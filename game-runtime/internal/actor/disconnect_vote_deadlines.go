package actor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"commanderzone/game-runtime/internal/protocol"
)

// SetDisconnectVotePresence supplies live gateway presence. A missing source
// must never be replaced with voters retained in an older ballot.
func (a *GameActor) SetDisconnectVotePresence(source func(context.Context, string) ([]string, error)) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.disconnectVotePresence = source
}

// ClearDisconnectVotesForAllOffline removes actor-hot vote state and records
// the final offline presence in the compact snapshot without a gameplay event.
// With zero connected players there is no eligible voter; the persisted
// all-disconnected lifecycle is the only authority.
func (a *GameActor) ClearDisconnectVotesForAllOffline(isOffline func() bool) bool {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if !isOffline() {
		return false
	}
	changed := len(a.state.DisconnectVotes) > 0
	a.state.DisconnectVotes = map[string]map[string]any{}
	for playerID, player := range a.state.Players {
		if online, ok := player["isOnline"].(bool); ok && !online {
			continue
		}
		player["isOnline"] = false
		a.state.Players[playerID] = player
		changed = true
	}
	return changed
}

// resolveDueDisconnectVotes shares the actor's existing heartbeat tick. It
// resolves expired ballots and reopens cooldowns for targets that remain
// offline. The number of inspected votes is bounded by the current game,
// never global.
func (a *GameActor) resolveDueDisconnectVotes(ctx context.Context) {
	snapshot := a.Snapshot()
	if snapshot.Status == "finished" || a.isClosing() || len(snapshot.DisconnectVotes) == 0 {
		return
	}
	a.stateMu.RLock()
	presence := a.disconnectVotePresence
	a.stateMu.RUnlock()
	if presence == nil {
		return
	}
	connected, err := presence(ctx, a.gameID)
	if err != nil {
		slog.Warn("runtime disconnect vote presence unavailable", "gameId", a.gameID, "error", err)
		return
	}
	if len(connected) == 0 {
		// The gateway schedules all-disconnected grace and clears ballots only
		// after persisting its handoff. No gameplay event is needed here.
		return
	}
	now := time.Now().UTC()
	for targetPlayerID, vote := range snapshot.DisconnectVotes {
		if stringSliceContains(connected, targetPlayerID) || playerStatus(&snapshot, targetPlayerID) != "active" {
			continue
		}
		var actionID string
		var payload map[string]any
		switch vote["status"] {
		case "open":
			deadlineAt, ok := vote["deadlineAt"].(string)
			if !ok {
				continue
			}
			deadline, err := time.Parse(time.RFC3339, deadlineAt)
			if err != nil || now.Before(deadline) {
				continue
			}
			actionID = fmt.Sprintf("disconnect-timeout:%s:%s", targetPlayerID, deadlineAt)
			payload = map[string]any{"targetPlayerId": targetPlayerID, "status": "timeout", "connectedUserIds": connected}
		case "resolved_wait":
			cooldownUntil, ok := vote["cooldownUntil"].(string)
			if !ok {
				continue
			}
			cooldown, err := time.Parse(time.RFC3339, cooldownUntil)
			if err != nil || now.Before(cooldown) {
				continue
			}
			eligible := eligibleDisconnectVoters(&snapshot, targetPlayerID, connected)
			if len(eligible) == 0 {
				continue
			}
			actionID = fmt.Sprintf("disconnect-reopen:%s:%s", targetPlayerID, cooldownUntil)
			payload = map[string]any{"targetPlayerId": targetPlayerID, "status": "offline", "connectedUserIds": connected}
		default:
			continue
		}
		result := a.ApplyDirect(ctx, protocol.CommandEnvelopeV2{
			GameID: a.gameID, BaseVersion: a.Version(),
			ClientActionID: actionID,
			Type:           "disconnect.vote",
			Payload:        payload,
			Client:         map[string]any{"source": "runtime_actor_tick"},
		}, "")
		if result.Err != nil && !errors.Is(result.Err, ErrVersionConflict) {
			slog.Warn("runtime due disconnect vote transition failed", "gameId", a.gameID, "targetPlayerId", targetPlayerID, "error", result.Err)
			continue
		}
		if result.Err == nil {
			a.publishInternalResult(ctx, result)
		}
	}
}
