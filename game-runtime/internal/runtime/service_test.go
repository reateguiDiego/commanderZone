package runtime

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"commanderzone/game-runtime/internal/actor"
	"commanderzone/game-runtime/internal/lifecycle"
	"commanderzone/game-runtime/internal/persistence"
	"commanderzone/game-runtime/internal/protocol"
	"commanderzone/game-runtime/internal/state"
)

type confirmingLifecycleSink struct {
	handoffs chan lifecycle.Handoff
}

type concurrentOwnershipCheck struct {
	OwnershipManager
	entered chan string
	release chan struct{}
}

func (m *concurrentOwnershipCheck) EnsureHeld(ctx context.Context, lease OwnershipLease) error {
	m.entered <- lease.GameID
	select {
	case <-m.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return m.OwnershipManager.EnsureHeld(ctx, lease)
}

func TestWarmActorConnectionsCheckOwnershipConcurrently(t *testing.T) {
	manager := &concurrentOwnershipCheck{OwnershipManager: NewSingleNodeOwnershipManager(), entered: make(chan string, 2), release: make(chan struct{})}
	service := NewServiceWithStoreAndOptions(nil, 8, nil, WithOwnershipManager(manager))
	defer shutdownService(t, service)
	for _, id := range []string{"warm-a", "warm-b"} {
		if _, _, err := service.LoadActorFromInitialState(context.Background(), id, runtimeTestState(id)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	results := make(chan error, 2)
	for _, id := range []string{"warm-a", "warm-b"} {
		go func(gameID string) {
			_, _, release, err := service.AcquireConnection(ctx, gameID)
			if release != nil {
				release()
			}
			results <- err
		}(id)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-manager.entered:
		case <-ctx.Done():
			close(manager.release)
			for j := 0; j < 2; j++ {
				<-results
			}
			t.Fatal("warm ownership checks were serialized")
		}
	}
	close(manager.release)
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
}

func (s *confirmingLifecycleSink) Deliver(_ context.Context, handoff lifecycle.Handoff) error {
	s.handoffs <- handoff
	return nil
}

func TestServiceStopsFinishedActorOnlyAfterLifecycleConfirmation(t *testing.T) {
	gameID := "game-finished"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	sink := &confirmingLifecycleSink{handoffs: make(chan lifecycle.Handoff, 1)}
	service := NewServiceWithStoreAndOptions(store, 8, nil, WithLifecycleSink(sink, 1))
	defer shutdownService(t, service)

	gameActor, created, err := service.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil || !created {
		t.Fatalf("load actor: created=%v err=%v", created, err)
	}
	result := gameActor.Submit(context.Background(), protocol.CommandEnvelopeV2{
		GameID: gameID, BaseVersion: 1, ClientActionID: "concede-p2", Type: "game.concede", Payload: map[string]any{"playerId": "p2"},
	}, "p2")
	if result.Err != nil || result.Event.Version != 2 {
		t.Fatalf("finish command = %#v", result)
	}
	select {
	case handoff := <-sink.handoffs:
		if handoff.Type != lifecycle.GameFinished || handoff.WinnerPlayerID != "p1" || handoff.Version != result.Event.Version {
			t.Fatalf("finish handoff = %#v", handoff)
		}
	case <-time.After(time.Second):
		t.Fatal("expected lifecycle confirmation before runtime stop")
	}

	deadline := time.After(time.Second)
	for {
		if _, exists := service.Actor(gameID); !exists {
			break
		}
		select {
		case <-deadline:
			t.Fatal("finished actor remained registered after lifecycle confirmation")
		case <-time.After(time.Millisecond):
		}
	}
	events, err := store.EventsAfter(context.Background(), gameID, 0)
	if err != nil || len(events) != 1 || events[0].Version != 2 {
		t.Fatalf("game stream changed during runtime stop: events=%#v err=%v", events, err)
	}
}

func TestStopActorFencesCommandsUntilDeletionIsReleased(t *testing.T) {
	gameID := "game-closing"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	service := NewServiceWithStore(store, 8, nil)
	stopped := make(chan string, 1)
	service.SetActorStoppedHook(func(id string) { stopped <- id })
	gameActor, _, err := service.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("load actor: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.StopActor(ctx, gameID); err != nil {
		t.Fatalf("stop actor: %v", err)
	}
	if err := service.StopActor(ctx, gameID); err != nil {
		t.Fatalf("duplicate stop must be idempotent: %v", err)
	}
	if _, exists := service.Actor(gameID); exists || len(service.leases) != 0 {
		t.Fatalf("actor or lease retained after stop: actors=%#v leases=%#v", service.actors, service.leases)
	}
	select {
	case got := <-stopped:
		if got != gameID {
			t.Fatalf("stopped hook gameId = %s", got)
		}
	default:
		t.Fatal("expected stopped hook")
	}
	if result := gameActor.Submit(context.Background(), protocol.CommandEnvelopeV2{
		GameID: gameID, BaseVersion: 1, ClientActionID: "after-closing", Type: "life.changed", Payload: map[string]any{"playerId": "p1", "life": 39},
	}, "p1"); !errors.Is(result.Err, actor.ErrGameClosing) {
		t.Fatalf("command after closing = %#v", result)
	}
	if _, _, err := service.LoadActorRecovered(context.Background(), gameID, nil); !errors.Is(err, ErrActorClosing) {
		t.Fatalf("load after closing = %v, want ErrActorClosing", err)
	}
	if events, err := store.EventsAfter(context.Background(), gameID, 0); err != nil || len(events) != 0 {
		t.Fatalf("closing must not append gameplay events: events=%#v err=%v", events, err)
	}

	service.ReleaseClosingTombstone(gameID)
	if _, created, err := service.LoadActorRecovered(context.Background(), gameID, nil); err != nil || !created {
		t.Fatalf("load after deletion release: created=%v err=%v", created, err)
	}
	shutdownService(t, service)
}

func TestAllDisconnectedClearsVotesInSnapshotWithoutGameplayEvent(t *testing.T) {
	gameID := "game-all-offline"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	service := NewServiceWithStore(store, 8, nil)
	defer shutdownService(t, service)
	gameActor, _, err := service.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("load actor: %v", err)
	}
	open := protocol.CommandEnvelopeV2{
		GameID: gameID, BaseVersion: 1, ClientActionID: "open-disconnect", Type: "disconnect.vote",
		Payload: map[string]any{"targetPlayerId": "p2", "status": "offline", "connectedUserIds": []string{"p1"}},
		Client:  map[string]any{"source": "runtime_ws_presence"},
	}
	if result := gameActor.Submit(context.Background(), open, ""); result.Err != nil {
		t.Fatalf("open vote: %v", result.Err)
	}
	_, _, release, err := service.AcquireConnection(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	since := time.Now().UTC()
	if _, idle, err := service.AllDisconnectedHandoffIfIdle(gameID, since); err != nil || idle {
		t.Fatalf("pending handshake was treated as absent: idle=%v err=%v", idle, err)
	}
	if err := service.ClearDisconnectVotesForAllOffline(context.Background(), gameID); err != nil {
		t.Fatal(err)
	}
	if len(gameActor.Snapshot().DisconnectVotes) == 0 {
		t.Fatal("pending reconnect allowed an obsolete cleanup")
	}
	release()
	if handoff, idle, err := service.AllDisconnectedHandoffIfIdle(gameID, since); err != nil || !idle || !handoff.OccurredAt.Equal(since) {
		t.Fatalf("idle observation = %#v idle=%v err=%v", handoff, idle, err)
	}
	if err := service.ClearDisconnectVotesForAllOffline(context.Background(), gameID); err != nil {
		t.Fatalf("clear all disconnected votes: %v", err)
	}
	if votes := gameActor.Snapshot().DisconnectVotes; len(votes) != 0 {
		t.Fatalf("votes retained with zero connected players: %#v", votes)
	}
	for playerID, player := range gameActor.Snapshot().Players {
		if online, ok := player["isOnline"].(bool); !ok || online {
			t.Fatalf("player %s presence = %#v, want offline", playerID, player["isOnline"])
		}
	}
	if hibernated, err := service.HibernateActor(context.Background(), gameID); err != nil || !hibernated {
		t.Fatalf("hibernate all-offline actor = %v, %v", hibernated, err)
	}
	recovered, _, err := service.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("recover all-offline actor: %v", err)
	}
	for playerID, player := range recovered.Snapshot().Players {
		if online, ok := player["isOnline"].(bool); !ok || online {
			t.Fatalf("recovered player %s presence = %#v, want offline", playerID, player["isOnline"])
		}
	}
	if events, err := store.EventsAfter(context.Background(), gameID, 0); err != nil || len(events) != 1 {
		t.Fatalf("all-disconnected cleanup appended gameplay event: events=%#v err=%v", events, err)
	}
}

func TestHibernateActorDefersToAnActiveConnectionAndThenReleasesIt(t *testing.T) {
	gameID := "game-hibernate-connection"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	service := NewServiceWithStore(store, 8, nil)
	defer shutdownService(t, service)

	gameActor, first, release, err := service.AcquireConnection(context.Background(), gameID)
	if err != nil || !first || gameActor == nil {
		t.Fatalf("acquire connection: actor=%v first=%v err=%v", gameActor, first, err)
	}
	if hibernated, err := service.HibernateActor(context.Background(), gameID); err != nil || hibernated {
		t.Fatalf("hibernate while connected = hibernated=%v err=%v", hibernated, err)
	}
	if current, ok := service.Actor(gameID); !ok || current != gameActor {
		t.Fatal("active connection lost its actor")
	}

	release()
	if hibernated, err := service.HibernateActor(context.Background(), gameID); err != nil || !hibernated {
		t.Fatalf("hibernate after release = hibernated=%v err=%v", hibernated, err)
	}
	if _, ok := service.Actor(gameID); ok {
		t.Fatal("hibernated actor remained registered")
	}

	recovered, created, err := service.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil || !created || recovered == nil {
		t.Fatalf("recover hibernated actor: actor=%v created=%v err=%v", recovered, created, err)
	}
}

func TestServiceLoadActorIsIdempotentByGameID(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, EmptyInitialState("game-1")); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	service := NewServiceWithStore(store, 8, nil)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := service.Shutdown(ctx); err != nil {
			t.Fatalf("shutdown failed: %v", err)
		}
	}()

	first, created := service.LoadActor(context.Background(), "game-1")
	if !created {
		t.Fatal("expected first load to create actor")
	}
	second, created := service.LoadActor(context.Background(), "game-1")
	if created {
		t.Fatal("expected second load to reuse actor")
	}
	if first != second {
		t.Fatal("expected same actor for same gameId")
	}
	metrics := service.RuntimeMetrics()
	if metrics.ActorCacheMissCount != 1 || metrics.ActorCacheHitCount != 1 || metrics.ActorLoadFromSnapshotCount != 1 {
		t.Fatalf("runtime metrics mismatch: %#v", metrics)
	}
}

func TestServiceOwnershipRejectsSecondRuntimeForSameGame(t *testing.T) {
	gameID := "game-owned"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	ownership := NewInMemoryOwnershipManager("test-shared-in-memory", 0)
	first := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-a"), WithOwnershipManager(ownership))
	second := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-b"), WithOwnershipManager(ownership))
	defer shutdownService(t, first)
	defer shutdownService(t, second)

	firstActor, created, err := first.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("first recover: %v", err)
	}
	if !created {
		t.Fatal("expected first runtime to create actor")
	}
	command := protocol.CommandEnvelopeV2{
		GameID:         gameID,
		BaseVersion:    1,
		ClientActionID: "life-owned",
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 37},
	}
	result := firstActor.Submit(context.Background(), command, "p1")
	if result.Err != nil {
		t.Fatalf("first command failed: %v", result.Err)
	}
	duplicate := firstActor.Submit(context.Background(), command, "p1")
	if duplicate.Err != nil {
		t.Fatalf("duplicate retry failed: %v", duplicate.Err)
	}
	if duplicate.Event.Version != result.Event.Version {
		t.Fatalf("duplicate version got %d want %d", duplicate.Event.Version, result.Event.Version)
	}

	if _, _, err := second.LoadActorRecovered(context.Background(), gameID, nil); !errors.Is(err, ErrOwnershipNotHeld) {
		t.Fatalf("second recover err = %v, want %v", err, ErrOwnershipNotHeld)
	}
	if _, ok := second.Actor(gameID); ok {
		t.Fatal("second runtime registered actor without ownership")
	}
	events, err := store.EventsAfter(context.Background(), gameID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events got %d want 1", len(events))
	}
	firstActorMetrics := firstActor.Metrics()
	if firstActorMetrics.DuplicateActionCount != 1 ||
		firstActorMetrics.DuplicateMemoryCount != 1 ||
		firstActorMetrics.CommandAppliedCount != 1 ||
		firstActorMetrics.LegacyFallbackCount != 0 {
		t.Fatalf("first actor metrics mismatch: %#v", firstActorMetrics)
	}
	secondMetrics := second.RuntimeMetrics()
	if secondMetrics.OwnershipRejectCount != 1 || secondMetrics.CommandLegacyFallbackCount != 0 {
		t.Fatalf("second runtime metrics mismatch: %#v", secondMetrics)
	}
}

func TestServiceOwnershipFenceRejectsStaleActorAfterTokenLoss(t *testing.T) {
	gameID := "game-stale-owner"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	ownership := NewInMemoryOwnershipManager("test-shared-in-memory", 0)
	first := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-a"), WithOwnershipManager(ownership))
	second := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-b"), WithOwnershipManager(ownership))
	defer shutdownService(t, first)
	defer shutdownService(t, second)

	staleActor, _, err := first.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("first recover: %v", err)
	}
	ownership.forceOwnerForTest(gameID, "node-b")

	staleCommand := protocol.CommandEnvelopeV2{
		GameID:         gameID,
		BaseVersion:    1,
		ClientActionID: "stale-life",
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 36},
	}
	staleResult := staleActor.Submit(context.Background(), staleCommand, "p1")
	if !errors.Is(staleResult.Err, ErrOwnershipNotHeld) {
		t.Fatalf("stale command err = %v, want %v", staleResult.Err, ErrOwnershipNotHeld)
	}
	events, err := store.EventsAfter(context.Background(), gameID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("stale actor appended %d events", len(events))
	}

	recoveredByNewOwner, _, err := second.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("second recover: %v", err)
	}
	newOwnerResult := recoveredByNewOwner.Submit(context.Background(), protocol.CommandEnvelopeV2{
		GameID:         gameID,
		BaseVersion:    1,
		ClientActionID: "new-owner-life",
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 35},
	}, "p1")
	if newOwnerResult.Err != nil {
		t.Fatalf("new owner command failed: %v", newOwnerResult.Err)
	}
	firstMetrics := first.RuntimeMetrics()
	if firstMetrics.OwnershipLostCount != 1 || firstMetrics.OwnershipRejectCount != 1 {
		t.Fatalf("stale owner metrics mismatch: %#v", firstMetrics)
	}
}

func TestServiceOwnershipRecordsExpiredLeaseSteal(t *testing.T) {
	gameID := "game-expired-owner"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(gameID)); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	ownership := NewInMemoryOwnershipManager("test-shared-in-memory", time.Minute)
	first := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-a"), WithOwnershipManager(ownership))
	second := NewServiceWithStoreAndOptions(store, 8, nil, WithInstanceID("node-b"), WithOwnershipManager(ownership))
	defer shutdownService(t, first)
	defer shutdownService(t, second)

	if _, _, err := first.LoadActorRecovered(context.Background(), gameID, nil); err != nil {
		t.Fatalf("first recover: %v", err)
	}
	ownership.expireForTest(gameID)
	if _, _, err := second.LoadActorRecovered(context.Background(), gameID, nil); err != nil {
		t.Fatalf("second recover after expiry: %v", err)
	}

	secondMetrics := second.RuntimeMetrics()
	if secondMetrics.OwnershipAcquireCount != 1 ||
		secondMetrics.OwnershipStolenCount != 1 ||
		secondMetrics.OwnershipExpiredCount != 1 {
		t.Fatalf("second ownership metrics mismatch: %#v", secondMetrics)
	}
}

func TestServiceShutdownStopsActors(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, EmptyInitialState("game-1")); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	service := NewServiceWithStore(store, 8, nil)
	gameActor, _ := service.LoadActor(context.Background(), "game-1")
	before := gameActor.Heartbeat()
	gameActor.TouchHeartbeat()
	if !gameActor.Heartbeat().After(before) && !gameActor.Heartbeat().Equal(before) {
		t.Fatal("heartbeat moved backwards")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
	if _, ok := service.Actor("game-1"); ok {
		t.Fatal("actor still registered after shutdown")
	}
}

func TestServiceRecoversFromCompactSnapshotAndEvents(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	initial := runtimeTestState("game-1")
	first := protocol.EventPayloadV2{
		GameID:         "game-1",
		Version:        2,
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 38},
		CreatedBy:      "p1",
		ClientActionID: "a1",
		CreatedAt:      time.Now().UTC(),
	}
	second := protocol.EventPayloadV2{
		GameID:         "game-1",
		Version:        3,
		Type:           "turn.changed",
		Payload:        map[string]any{"activePlayerId": "p2"},
		CreatedBy:      "p1",
		ClientActionID: "a2",
		CreatedAt:      time.Now().UTC(),
	}
	if err := store.AppendEvent(context.Background(), first); err != nil {
		t.Fatalf("append first: %v", err)
	}
	if err := store.AppendEvent(context.Background(), second); err != nil {
		t.Fatalf("append second: %v", err)
	}
	if err := saveRuntimeSnapshot(t, store, initial); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}

	service := NewServiceWithStore(store, 8, nil)
	gameActor, _, err := service.LoadActorRecovered(context.Background(), "game-1", nil)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	snapshot := gameActor.Snapshot()
	if snapshot.Version != 3 || snapshot.Players["p1"]["life"] != 38 || snapshot.Turn["activePlayerId"] != "p2" {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	metrics := service.RuntimeMetrics()
	if metrics.ActorLoadFromSnapshotCount != 1 || metrics.ActorLoadFromEventsCount != 1 || metrics.ActorRecoveredEventCount != 2 || metrics.ActorCacheMissCount != 1 {
		t.Fatalf("runtime metrics mismatch: %#v", metrics)
	}
}

func TestServiceRestartRecoversFromSavedCompactSnapshotWithoutInitialState(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	initial := runtimeTestState("game-1")
	if err := saveRuntimeSnapshot(t, store, initial); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	firstService := NewServiceWithStore(store, 8, nil)
	gameActor, _, err := firstService.LoadActorRecovered(context.Background(), "game-1", nil)
	if err != nil {
		t.Fatalf("initial recover: %v", err)
	}
	result := gameActor.ApplyDirect(context.Background(), protocol.CommandEnvelopeV2{
		GameID:         "game-1",
		BaseVersion:    1,
		ClientActionID: "life-1",
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 37},
	}, "p1")
	if result.Err != nil {
		t.Fatalf("apply failed: %v", result.Err)
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), time.Second)
	defer cancelShutdown()
	if err := firstService.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}

	restarted := NewServiceWithStore(store, 8, nil)
	recoveredActor, created, err := restarted.LoadActorRecovered(context.Background(), "game-1", nil)
	if err != nil {
		t.Fatalf("restart recover: %v", err)
	}
	if !created {
		t.Fatal("expected restart recovery to create a fresh actor")
	}
	recovered := recoveredActor.Snapshot()
	if recovered.Version != 2 || recovered.Players["p1"]["life"] != 37 {
		t.Fatalf("recovered snapshot = %#v", recovered)
	}
	metrics := restarted.RuntimeMetrics()
	if metrics.ActorCacheMissCount != 1 || metrics.ActorLoadFromSnapshotCount != 1 || metrics.ActorRecoveredEventCount != 0 {
		t.Fatalf("restart metrics mismatch: %#v", metrics)
	}
}

func TestServiceRetryPostRestartReconstructsPatchesAfterSnapshotFailure(t *testing.T) {
	gameID := "game-retry"
	store := persistence.NewInMemoryEventStore()
	initial := runtimePrivateState(gameID)
	if err := saveRuntimeSnapshot(t, store, initial); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	failingStore := snapshotFailRuntimeStore{
		EventStore: store,
		err:        errors.New("snapshot failed"),
	}
	firstActor := actor.NewGameActorWithSnapshotPolicy(gameID, initial, failingStore, 8, actor.DefaultAppliers(), actor.SnapshotPolicy{EveryEvents: 1})
	command := protocol.CommandEnvelopeV2{
		GameID:         gameID,
		BaseVersion:    1,
		ClientActionID: "face-private-retry",
		Type:           "card.face.changed",
		Payload: map[string]any{
			"instanceId": "h1",
			"faceIndex":  1,
		},
	}
	first := firstActor.ApplyDirect(context.Background(), command, "p1")
	if first.Err != nil {
		t.Fatalf("first command failed: %v", first.Err)
	}
	if firstActor.Metrics().SnapshotPostAppendFailureCount != 1 {
		t.Fatalf("snapshot failure metric = %#v, want one post-append failure", firstActor.Metrics())
	}
	events, err := store.EventsAfter(context.Background(), gameID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events got %d want 1", len(events))
	}

	restarted := NewServiceWithStore(store, 8, actor.DefaultAppliers())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := restarted.Shutdown(ctx); err != nil {
			t.Fatalf("shutdown failed: %v", err)
		}
	}()
	recoveredActor, created, err := restarted.LoadActorRecovered(context.Background(), gameID, nil)
	if err != nil {
		t.Fatalf("restart recovery failed: %v", err)
	}
	if !created {
		t.Fatal("expected cache miss to create recovered actor")
	}

	retryCtx, cancelRetry := context.WithTimeout(context.Background(), time.Second)
	defer cancelRetry()
	retry := recoveredActor.Submit(retryCtx, command, "p1")
	if retry.Err != nil {
		t.Fatalf("retry failed: %v", retry.Err)
	}
	if retry.Event.Version != first.Event.Version {
		t.Fatalf("retry version got %d want %d", retry.Event.Version, first.Event.Version)
	}
	if !reflect.DeepEqual(retry.Patches, first.Patches) {
		t.Fatalf("retry patches mismatch:\nretry=%#v\nfirst=%#v", retry.Patches, first.Patches)
	}
	if len(retry.Patches) != 2 || retry.Patches[1].Visibility != protocol.VisibilityPublic || retry.Patches[1].Ops[0].Op != "version.advance" {
		t.Fatalf("retry did not preserve private patch plus public carrier: %#v", retry.Patches)
	}
	events, err = store.EventsAfter(context.Background(), gameID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("retry appended duplicate events: got %d want 1", len(events))
	}
	actorMetrics := recoveredActor.Metrics()
	if actorMetrics.DuplicateActionCount != 1 ||
		actorMetrics.DuplicateDurableCount != 1 ||
		actorMetrics.DuplicateMemoryCount != 0 ||
		actorMetrics.DuplicateReceiptMissingCount != 0 ||
		actorMetrics.CommandAppliedCount != 0 ||
		actorMetrics.LegacyFallbackCount != 0 {
		t.Fatalf("retry actor metrics mismatch: %#v", actorMetrics)
	}
	runtimeMetrics := restarted.RuntimeMetrics()
	if runtimeMetrics.ActorCacheMissCount != 1 || runtimeMetrics.ActorLoadFromSnapshotCount != 1 || runtimeMetrics.ActorLoadFromEventsCount != 1 || runtimeMetrics.ActorRecoveredEventCount != 1 || runtimeMetrics.CommandLegacyFallbackCount != 0 {
		t.Fatalf("restart runtime metrics mismatch: %#v", runtimeMetrics)
	}
}

func TestServiceRecoveryRejectsVersionGapAfterCompactSnapshot(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState("game-1")); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	gap := protocol.EventPayloadV2{
		GameID:         "game-1",
		Version:        3,
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 36},
		CreatedBy:      "p1",
		ClientActionID: "gap-3",
		CreatedAt:      time.Now().UTC(),
	}
	if err := store.AppendEvent(context.Background(), gap); err != nil {
		t.Fatalf("append gap event: %v", err)
	}

	service := NewServiceWithStore(store, 8, nil)
	if _, _, err := service.LoadActorRecovered(context.Background(), "game-1", nil); !errors.Is(err, actor.ErrVersionConflict) {
		t.Fatalf("err = %v, want %v", err, actor.ErrVersionConflict)
	}
	if _, ok := service.Actor("game-1"); ok {
		t.Fatal("actor should not be registered after failed recovery")
	}
	metrics := service.RuntimeMetrics()
	if metrics.ActorLoadFromSnapshotCount != 1 || metrics.ActorLoadFromEventsCount != 1 || metrics.ActorRecoveredEventCount != 1 {
		t.Fatalf("gap recovery metrics mismatch: %#v", metrics)
	}
}

func TestServiceRecoveryWithoutCompactSnapshotIgnoresEventsAsInvalidFinalState(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	event := protocol.EventPayloadV2{
		GameID:         "game-1",
		Version:        2,
		Type:           "life.changed",
		Payload:        map[string]any{"playerId": "p1", "life": 39},
		CreatedBy:      "p1",
		ClientActionID: "event-only",
		CreatedAt:      time.Now().UTC(),
	}
	if err := store.AppendEvent(context.Background(), event); err != nil {
		t.Fatalf("append event: %v", err)
	}

	service := NewServiceWithStore(store, 8, nil)
	if _, _, err := service.LoadActorRecovered(context.Background(), "game-1", nil); !errors.Is(err, ErrActorStateNotFound) {
		t.Fatalf("err = %v, want %v", err, ErrActorStateNotFound)
	}
	metrics := service.RuntimeMetrics()
	if metrics.ActorCacheMissCount != 1 || metrics.ActorLoadFromSnapshotCount != 0 || metrics.ActorLoadFromEventsCount != 0 || metrics.ActorRecoveredEventCount != 0 {
		t.Fatalf("event-only metrics mismatch: %#v", metrics)
	}
}

func TestServiceRecoveryFailsOnCorruptSnapshotChecksum(t *testing.T) {
	snapshot, err := persistence.NewCompactSnapshot(runtimeTestState("game-1"))
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	snapshot.Checksum = "corrupt"

	service := NewServiceWithStore(corruptSnapshotStore{snapshot: snapshot}, 8, nil)
	if _, _, err := service.LoadActorRecovered(context.Background(), "game-1", nil); !errors.Is(err, persistence.ErrSnapshotChecksumMismatch) {
		t.Fatalf("err = %v, want %v", err, persistence.ErrSnapshotChecksumMismatch)
	}
}

func TestServiceRecoveryRepairsCorruptSnapshotFromAuthoritativeSource(t *testing.T) {
	corrupt, err := persistence.NewCompactSnapshot(runtimeTestState("game-1"))
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	corrupt.Checksum = "corrupt"

	loads := 0
	service := NewServiceWithStoreAndOptions(
		corruptSnapshotStore{snapshot: corrupt},
		8,
		nil,
		WithAuthoritativeSnapshotSource(authoritativeSnapshotSourceFunc(func(_ context.Context, gameID string) (persistence.CompactSnapshot, error) {
			loads++
			if gameID != "game-1" {
				return persistence.CompactSnapshot{}, errors.New("unexpected game ID")
			}
			return persistence.NewCompactSnapshot(runtimeTestState(gameID))
		})),
	)

	gameActor, created, err := service.LoadActorRecovered(context.Background(), "game-1", nil)
	if err != nil {
		t.Fatalf("recover from authoritative snapshot: %v", err)
	}
	if !created || loads != 1 || gameActor.Snapshot().Version != 1 {
		t.Fatalf("created=%v loads=%d snapshot=%#v", created, loads, gameActor.Snapshot())
	}
}

func TestServiceRecoveryWithoutSnapshotOrMigrationInitialStateFails(t *testing.T) {
	service := NewServiceWithStore(persistence.NewInMemoryEventStore(), 8, nil)
	if _, _, err := service.LoadActorRecovered(context.Background(), "missing-game", nil); !errors.Is(err, ErrActorStateNotFound) {
		t.Fatalf("err = %v, want %v", err, ErrActorStateNotFound)
	}
}

type corruptSnapshotStore struct {
	snapshot persistence.CompactSnapshot
}

type authoritativeSnapshotSourceFunc func(context.Context, string) (persistence.CompactSnapshot, error)

func (f authoritativeSnapshotSourceFunc) Load(ctx context.Context, gameID string) (persistence.CompactSnapshot, error) {
	return f(ctx, gameID)
}

func (s corruptSnapshotStore) AppendEvent(context.Context, protocol.EventPayloadV2) error {
	return nil
}

func (s corruptSnapshotStore) EventByClientActionID(context.Context, string, string) (protocol.EventPayloadV2, bool, error) {
	return protocol.EventPayloadV2{}, false, nil
}

func (s corruptSnapshotStore) LatestSnapshot(context.Context, string) (persistence.CompactSnapshot, bool, error) {
	return s.snapshot, true, persistence.VerifySnapshot(s.snapshot)
}

func (s corruptSnapshotStore) EventsAfter(context.Context, string, int64) ([]protocol.EventPayloadV2, error) {
	return nil, nil
}

func (s corruptSnapshotStore) SaveSnapshot(context.Context, persistence.CompactSnapshot) error {
	return nil
}

type snapshotFailRuntimeStore struct {
	persistence.EventStore
	err error
}

func (s snapshotFailRuntimeStore) SaveSnapshot(context.Context, persistence.CompactSnapshot) error {
	return s.err
}

func runtimeTestState(gameID string) state.GameState {
	gameState := EmptyInitialState(gameID)
	gameState.Players["p1"] = map[string]any{"life": 40, "status": "active"}
	gameState.Players["p2"] = map[string]any{"life": 40, "status": "active"}
	gameState.Turn = map[string]any{"activePlayerId": "p1"}
	return gameState
}

func runtimePrivateState(gameID string) state.GameState {
	gameState := runtimeTestState(gameID)
	gameState.Instances["h1"] = state.CardInstanceRuntime{
		InstanceID:   "h1",
		CardKey:      "hand-1@1",
		OwnerID:      "p1",
		ControllerID: "p1",
		Zone:         state.ZoneHand,
	}
	gameState.Zones["p1"] = state.PlayerZones{Hand: []string{"h1"}}
	gameState.Loc["h1"] = state.Location{PlayerID: "p1", Zone: state.ZoneHand, Index: 0, ControllerID: "p1"}
	return gameState
}

func saveRuntimeSnapshot(t *testing.T, store *persistence.InMemoryEventStore, game state.GameState) error {
	t.Helper()
	snapshot, err := persistence.NewCompactSnapshot(game)
	if err != nil {
		return err
	}
	return store.SaveSnapshot(context.Background(), snapshot)
}

func shutdownService(t *testing.T, service *Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
}

func TestReconstructStateReplaysWithoutStartingActor(t *testing.T) {
	ctx := context.Background()
	id := "reconstruct-test"
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState(id)); err != nil {
		t.Fatal(err)
	}
	writer := NewServiceWithStore(store, 8, nil)
	a, _, err := writer.LoadActorRecovered(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	result := a.Submit(ctx, protocol.CommandEnvelopeV2{GameID: id, BaseVersion: 1, ClientActionID: "life-replay", Type: "life.changed", Payload: map[string]any{"playerId": "p1", "delta": -3}}, "p1")
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	want := a.Snapshot()
	shutdownService(t, writer)
	reader := NewServiceWithStore(store, 8, nil)
	defer shutdownService(t, reader)
	got, err := reader.ReconstructState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != want.Version || !reflect.DeepEqual(got.Players, want.Players) {
		t.Fatalf("reconstruction mismatch: %#v %#v", got.Players, want.Players)
	}
	if _, ok := reader.Actor(id); ok {
		t.Fatal("read created actor")
	}
	events, err := store.EventsAfter(ctx, id, 1)
	if err != nil || len(events) != 1 {
		t.Fatal(events, err)
	}
	if _, err = reader.ReconstructState(ctx, "missing"); !errors.Is(err, ErrActorStateNotFound) {
		t.Fatal(err)
	}
}

func TestReconstructionUsesEarlierCheckpointAfterCorruption(t *testing.T) {
	ctx := context.Background()
	store := persistence.NewInMemoryEventStore()
	game := runtimeTestState("game-1")
	first, err := persistence.NewCompactSnapshot(game)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SaveSnapshot(ctx, first); err != nil {
		t.Fatal(err)
	}
	writer := NewServiceWithStore(store, 8, nil)
	a, _, err := writer.LoadActorRecovered(ctx, "game-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	result := a.ApplyDirect(ctx, protocol.CommandEnvelopeV2{GameID: "game-1", BaseVersion: 1, ClientActionID: "life-recovery", Type: "life.changed", Payload: map[string]any{"playerId": "p1", "delta": -3}}, "p1")
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	corrupt := a.Snapshot()
	corrupt.Zones["p1"] = state.PlayerZones{Hand: []string{"missing"}}
	bad, err := persistence.NewCompactSnapshot(corrupt)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SaveSnapshot(ctx, bad); err != nil {
		t.Fatal(err)
	}
	reader := NewServiceWithStore(store, 8, nil)
	recovered, err := reader.ReconstructState(ctx, "game-1")
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Version != 2 || recovered.Players["p1"]["life"] != 37 {
		t.Fatalf("incorrect recovered state: %#v", recovered)
	}
	if _, ok := reader.Actor("game-1"); ok {
		t.Fatal("read recovery started actor")
	}
}
