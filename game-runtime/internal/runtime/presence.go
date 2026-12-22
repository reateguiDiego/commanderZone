package runtime

import (
	"context"
	"fmt"
	"time"

	"commanderzone/game-runtime/internal/actor"
	"commanderzone/game-runtime/internal/lifecycle"
)

func (s *Service) SetDisconnectVotePresence(source func(context.Context, string) ([]string, error)) {
	s.mu.Lock()
	s.disconnectVotePresence = source
	actors := make([]*actor.GameActor, 0, len(s.actors))
	for _, gameActor := range s.actors {
		actors = append(actors, gameActor)
	}
	s.mu.Unlock()
	for _, gameActor := range actors {
		gameActor.SetDisconnectVotePresence(source)
	}
}

// Capture the handoff before checking reservations. Reading actor state must
// not hold the service lock: command guards acquire locks in the other order.
// A later reconnect supersedes this frozen version/time even if delivery lags.
func (s *Service) AllDisconnectedHandoffIfIdle(gameID string, since time.Time) (lifecycle.Handoff, bool, error) {
	handoff, err := s.PresenceLifecycleHandoff(gameID, lifecycle.AllPlayersDisconnected, since)
	if err != nil {
		return lifecycle.Handoff{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, closing := s.closing[gameID]; closing || s.connections[gameID] > 0 {
		return lifecycle.Handoff{}, false, nil
	}
	if lease, exists := s.leases[gameID]; !exists || lease.Token != handoff.Fencing || s.actors[gameID] == nil {
		return lifecycle.Handoff{}, false, ErrActorStateNotFound
	}
	return handoff, true, nil
}

// ConnectionPresence includes reserved handshakes, not persisted isOnline flags.
// A local absence is authoritative only in the single-node ownership mode.
// Cold games are inspected without loading actors or reading snapshots.
func (s *Service) ConnectionPresence(gameIDs []string) (map[string]bool, error) {
	if s.OwnershipMode() != "single-node" {
		return nil, fmt.Errorf("presence reconciliation requires single-node ownership")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	presence := make(map[string]bool, len(gameIDs))
	for _, gameID := range gameIDs {
		_, closing := s.closing[gameID]
		presence[gameID] = closing || s.connections[gameID] > 0
	}
	return presence, nil
}
