package persistence

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"commanderzone/game-runtime/internal/protocol"
)

var (
	ErrDuplicateVersion        = errors.New("duplicate game event version")
	ErrDuplicateClientActionID = errors.New("duplicate client action id")
	ErrGameNotFound            = errors.New("game not found")
)

type InMemoryEventStore struct {
	mu              sync.RWMutex
	eventsByGame    map[string][]protocol.EventPayloadV2
	actionIDsByGame map[string]map[string]struct{}
	snapshotsByGame map[string][]CompactSnapshot
}

func NewInMemoryEventStore() *InMemoryEventStore {
	return &InMemoryEventStore{
		eventsByGame:    map[string][]protocol.EventPayloadV2{},
		actionIDsByGame: map[string]map[string]struct{}{},
		snapshotsByGame: map[string][]CompactSnapshot{},
	}
}

func (s *InMemoryEventStore) AppendEvent(_ context.Context, event protocol.EventPayloadV2) error {
	if err := event.Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.eventsByGame[event.GameID] {
		if existing.Version == event.Version {
			return fmt.Errorf("%w: %s/%d", ErrDuplicateVersion, event.GameID, event.Version)
		}
	}
	if event.ClientActionID != "" {
		if s.actionIDsByGame[event.GameID] == nil {
			s.actionIDsByGame[event.GameID] = map[string]struct{}{}
		}
		if _, exists := s.actionIDsByGame[event.GameID][event.ClientActionID]; exists {
			return fmt.Errorf("%w: %s/%s", ErrDuplicateClientActionID, event.GameID, event.ClientActionID)
		}
		s.actionIDsByGame[event.GameID][event.ClientActionID] = struct{}{}
	}
	s.eventsByGame[event.GameID] = append(s.eventsByGame[event.GameID], event)
	return nil
}

func (s *InMemoryEventStore) LatestSnapshot(_ context.Context, gameID string) (CompactSnapshot, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.snapshotBeforeLocked(gameID, 0)
}

func (s *InMemoryEventStore) SnapshotBefore(_ context.Context, gameID string, version int64) (CompactSnapshot, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotBeforeLocked(gameID, version)
}

func (s *InMemoryEventStore) snapshotBeforeLocked(gameID string, before int64) (CompactSnapshot, bool, error) {
	var snapshot CompactSnapshot
	for _, candidate := range s.snapshotsByGame[gameID] {
		if candidate.Version > snapshot.Version && (before == 0 || candidate.Version < before) {
			snapshot = candidate
		}
	}
	if snapshot.Version == 0 {
		return CompactSnapshot{}, false, nil
	}
	if err := VerifySnapshot(snapshot); err != nil {
		return snapshot, true, err
	}
	snapshot.State = snapshot.State.Clone()
	return snapshot, true, nil
}

func (s *InMemoryEventStore) InitialSnapshot(context.Context, string) (CompactSnapshot, bool, error) {
	return CompactSnapshot{}, false, nil
}

func (s *InMemoryEventStore) EventByClientActionID(_ context.Context, gameID string, clientActionID string) (protocol.EventPayloadV2, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if clientActionID == "" {
		return protocol.EventPayloadV2{}, false, nil
	}
	for _, event := range s.eventsByGame[gameID] {
		if event.ClientActionID == clientActionID {
			return event, true, nil
		}
	}
	return protocol.EventPayloadV2{}, false, nil
}

func (s *InMemoryEventStore) EventsAfter(_ context.Context, gameID string, version int64) ([]protocol.EventPayloadV2, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	events := s.eventsByGame[gameID]
	result := make([]protocol.EventPayloadV2, 0, len(events))
	for _, event := range events {
		if event.Version > version {
			result = append(result, event)
		}
	}
	return result, nil
}

func (s *InMemoryEventStore) SaveSnapshot(_ context.Context, snapshot CompactSnapshot) error {
	if err := VerifySnapshot(snapshot); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for index, existing := range s.snapshotsByGame[snapshot.GameID] {
		if existing.Version == snapshot.Version {
			s.snapshotsByGame[snapshot.GameID][index] = snapshot
			return nil
		}
	}
	s.snapshotsByGame[snapshot.GameID] = append(s.snapshotsByGame[snapshot.GameID], snapshot)
	return nil
}
