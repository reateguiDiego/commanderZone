package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPresenceProjectionOrdering(t *testing.T) {
	now := time.Now().UTC()
	earlier := now.Add(-time.Second)
	fence := int64(1)
	h := runtimeHandoff{EventID: "event", Type: "game.all_disconnected_cancelled", Generation: 1, Version: 2, Fencing: &fence, OccurredAt: now, OwnershipMode: "single-node"}
	if got := lifecycleProjectionResult(h, 1, 2, 9, nil, &earlier, nil); got != "applied" {
		t.Fatal(got)
	}
	h.OwnershipMode = "postgres-lease"
	if got := lifecycleProjectionResult(h, 1, 2, 9, nil, &earlier, nil); got != "stale" {
		t.Fatal(got)
	}
	h.OwnershipMode = "single-node"
	if got := lifecycleProjectionResult(h, 1, 2, 9, nil, &earlier, &now); got != "stale" {
		t.Fatal(got)
	}
	h.Generation = 2
	if got := lifecycleProjectionResult(h, 1, 2, 9, nil, &earlier, &now); got != "stale" {
		t.Fatal(got)
	}
	if got := lifecycleProjectionResult(h, 1, 2, 9, &h.EventID, &earlier, &now); got != "duplicate" {
		t.Fatal(got)
	}
}

func TestRuntimePresenceProbe(t *testing.T) {
	response := map[string]any{"connections": map[string]any{"g": false}}
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lifecycle/presence" {
			t.Error(r.URL.Path)
		}
		json.NewEncoder(w).Encode(response)
	}))
	defer hub.Close()
	t.Setenv("GAME_RUNTIME_INTERNAL_URL", hub.URL)
	if got, err := probeRuntimePresence(context.Background(), []string{"g"}); err != nil || got["g"] {
		t.Fatal(got, err)
	}
	if _, err := probeRuntimePresence(context.Background(), []string{"g", "missing"}); err == nil {
		t.Fatal("accepted incomplete response")
	}
}

func TestOrphanedGameReconciliationAndReconnect(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := service{db: db}
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	user, room, game := id(), id(), id()
	defer func() {
		db.Exec(ctx, `DELETE FROM lifecycle_notification_outbox WHERE topic=$1`, "games/"+game)
		db.Exec(ctx, `UPDATE room SET game_id=NULL WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM game WHERE id=$1`, game)
		db.Exec(ctx, `DELETE FROM room WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, user)
	}()
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, user, user+"@example.test", user[len(user)-20:], now)
	exec(`INSERT INTO room(id,owner_id,status,created_at,updated_at,visibility,mulligan_rule,first_mulligan_free) VALUES($1,$2,'started',$3,$3,'private','LONDON',true)`, room, user, now)
	exec(`INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision) VALUES($1,$2,'active','{"version":1}',$3,$3,'{}','{}',1,9,1,1)`, game, room, now)
	exec(`UPDATE room SET game_id=$2 WHERE id=$1`, room, game)
	cursor := ""
	probe := func(_ context.Context, ids []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, g := range ids {
			out[g] = g != game
		}
		return out, nil
	}
	if n, err := s.reconcileOrphanedGames(ctx, now, 100, 120, &cursor, func(context.Context, []string) (map[string]bool, error) { return map[string]bool{}, nil }); err == nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := s.reconcileOrphanedGames(ctx, now, 100, 120, &cursor, func(ctx context.Context, ids []string) (map[string]bool, error) {
		exec(`UPDATE game SET control_plane_revision=control_plane_revision+1 WHERE id=$1`, game)
		return probe(ctx, ids)
	}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := s.reconcileOrphanedGames(ctx, now, 100, 120, &cursor, probe); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	fence := int64(1)
	h := runtimeHandoff{GameID: game, EventID: "old", Type: "game.all_disconnected_cancelled", Generation: 1, Version: 1, Fencing: &fence, OccurredAt: now, OwnershipMode: "single-node"}
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "stale" {
		t.Fatal(got, err)
	}
	h.EventID = "fresh"
	h.OccurredAt = now.Add(time.Second)
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "applied" {
		t.Fatal(got, err)
	}
	var since, deadline *time.Time
	if err = db.QueryRow(ctx, `SELECT all_disconnected_since,next_lifecycle_at FROM game WHERE id=$1`, game).Scan(&since, &deadline); err != nil || since != nil || deadline != nil {
		t.Fatal(since, deadline, err)
	}
	// Sequential presence events within one second must retain their true order.
	h.EventID = "subsecond-disconnect"
	h.Type = "game.all_players_disconnected"
	h.OccurredAt = now.Add(1600 * time.Millisecond)
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "applied" {
		t.Fatal(got, err)
	}
	h.EventID = "subsecond-reconnect"
	h.Type = "game.all_disconnected_cancelled"
	h.OccurredAt = now.Add(1700 * time.Millisecond)
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "applied" {
		t.Fatal(got, err)
	}
	h.Type = "game.all_players_disconnected"
	h.EventID = "disconnect"
	h.OccurredAt = now.Add(2 * time.Second)
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "applied" {
		t.Fatal(got, err)
	}
	first := h.OccurredAt
	h.EventID = "another-disconnect"
	h.OccurredAt = now.Add(3 * time.Second)
	if got, err := s.applyRuntimeHandoff(ctx, h); err != nil || got["result"] != "applied" {
		t.Fatal(got, err)
	}
	if err = db.QueryRow(ctx, `SELECT all_disconnected_since FROM game WHERE id=$1`, game).Scan(&since); err != nil || since == nil || !since.Equal(first.Truncate(time.Second)) {
		t.Fatal(since, first, err)
	}
}
