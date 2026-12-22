package gateway

import (
	"context"
	"time"
)

// Timed ballots use live sockets, never a previous ballot's electorate. With
// no sockets, reserve the existing grace start and persist it before clearing
// votes; a failed enqueue leaves the next actor tick able to retry.
func (s *WebSocketServer) disconnectVotePresence(ctx context.Context, gameID string) ([]string, error) {
	s.mu.Lock()
	connected := s.connectedPlayerIDsForGameLocked(gameID)
	if len(connected) > 0 {
		s.mu.Unlock()
		return connected, nil
	}
	since := s.allDisconnectedSince[gameID]
	if since.IsZero() {
		since = time.Now().UTC()
	}
	handoff, idle, err := s.runtime.AllDisconnectedHandoffIfIdle(gameID, since)
	if err != nil || !idle {
		s.mu.Unlock()
		return nil, err
	}
	s.allDisconnectedSince[gameID] = since
	s.mu.Unlock()

	deliveryCtx, cancel := context.WithTimeout(ctx, s.commandTimeout)
	defer cancel()
	if s.presenceOutbox != nil {
		err = s.presenceOutbox.Enqueue(deliveryCtx, handoff)
	} else {
		err = s.runtime.DeliverPresenceHandoff(deliveryCtx, handoff)
	}
	if err != nil {
		return nil, err
	}
	// This rechecks reservations so an arriving connection cannot have its
	// presence cleared after its admission cancellation has been confirmed.
	return nil, s.runtime.ClearDisconnectVotesForAllOffline(deliveryCtx, gameID)
}
