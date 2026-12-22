package runtime

import (
	"context"
	"sync"
	"testing"
	"time"

	"commanderzone/game-runtime/internal/lifecycle"
	"commanderzone/game-runtime/internal/persistence"
)

func TestConnectionPresenceDoesNotLoadColdGames(t *testing.T) {
	service := NewService()
	got, err := service.ConnectionPresence([]string{"cold"})
	if err != nil || got["cold"] || len(got) != 1 {
		t.Fatalf("presence=%v err=%v", got, err)
	}
	if _, exists := service.Actor("cold"); exists || service.RuntimeMetrics().ActorCacheMissCount != 0 {
		t.Fatal("presence probe loaded an actor")
	}
}

func TestConnectionPresenceCountsHandshakesAndAllConnections(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState("game")); err != nil {
		t.Fatal(err)
	}
	service := NewServiceWithStore(store, 8, nil)
	defer shutdownService(t, service)
	_, _, releaseFirst, err := service.AcquireConnection(context.Background(), "game")
	if err != nil {
		t.Fatal(err)
	}
	_, _, releaseSecond, err := service.AcquireConnection(context.Background(), "game")
	if err != nil {
		t.Fatal(err)
	}
	assertConnected := func(want bool) {
		t.Helper()
		got, err := service.ConnectionPresence([]string{"game"})
		if err != nil || got["game"] != want {
			t.Fatalf("presence=%v err=%v want=%v", got, err, want)
		}
	}
	assertConnected(true)
	releaseFirst()
	assertConnected(true)
	releaseSecond()
	assertConnected(false)
	// Probing in parallel with handshakes must be race-free.
	var workers sync.WaitGroup
	for i := 0; i < 10; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			_, _, release, err := service.AcquireConnection(context.Background(), "game")
			if err != nil {
				t.Error(err)
				return
			}
			_, err = service.ConnectionPresence([]string{"game"})
			if err != nil {
				t.Error(err)
			}
			release()
		}()
	}
	workers.Wait()
	assertConnected(false)
}

func TestConnectionPresenceFailsClosedForDistributedOwnership(t *testing.T) {
	service := NewServiceWithStoreAndOptions(persistence.NewInMemoryEventStore(), 8, nil,
		WithOwnershipManager(NewInMemoryOwnershipManager("postgres-lease", time.Minute)))
	if _, err := service.ConnectionPresence([]string{"remote-game"}); err == nil {
		t.Fatal("local absence was treated as authoritative in distributed mode")
	}
}

func TestAdmissionPresenceIdentifiesSingleNodeFencingResets(t *testing.T) {
	store := persistence.NewInMemoryEventStore()
	if err := saveRuntimeSnapshot(t, store, runtimeTestState("game")); err != nil {
		t.Fatal(err)
	}
	sink := &confirmingLifecycleSink{handoffs: make(chan lifecycle.Handoff, 1)}
	service := NewServiceWithStoreAndOptions(store, 8, nil, WithLifecycleSink(sink, 1))
	defer shutdownService(t, service)
	_, _, release, err := service.AcquireConnection(context.Background(), "game")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := service.DeliverPresenceLifecycle(context.Background(), "game", lifecycle.AllDisconnectedCanceled, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	handoff := <-sink.handoffs
	if handoff.OwnershipMode != "single-node" || handoff.Type != lifecycle.AllDisconnectedCanceled {
		t.Fatalf("admission handoff=%+v", handoff)
	}
}
