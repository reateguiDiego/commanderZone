package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCardViewCacheSharesLoadsAndIsolatesResponses(t *testing.T) {
	cache := &cardViewCache{}
	var calls atomic.Int32
	loader := func(ctx context.Context, ids []string, lang string, preserve bool) (map[string]map[string]any, error) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		result := map[string]map[string]any{}
		for _, id := range ids {
			result[id] = map[string]any{"name": lang, "cardFaces": []any{map[string]any{"name": "original"}}}
		}
		return result, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := cache.load(context.Background(), 1, []string{"a", "a", "b"}, "en", true, loader)
			if err != nil {
				t.Error(err)
				return
			}
			if len(result) != 2 || result["a"]["name"] != "en" {
				t.Errorf("unexpected result: %v", result)
				return
			}
			result["a"]["name"] = "changed"
			result["a"]["cardFaces"].([]any)[0].(map[string]any)["name"] = "changed"
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("loads = %d, want 1", calls.Load())
	}
	result, err := cache.load(context.Background(), 1, []string{"a"}, "en", true, loader)
	if err != nil || result["a"]["cardFaces"].([]any)[0].(map[string]any)["name"] != "original" {
		t.Fatalf("cached view mutated: %v %v", result, err)
	}
	for _, spec := range []struct {
		revision int64
		lang     string
		preserve bool
	}{{2, "en", true}, {2, "es", true}, {2, "es", false}} {
		if _, err := cache.load(context.Background(), spec.revision, []string{"a"}, spec.lang, spec.preserve, loader); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("cache key isolation: loads=%d", calls.Load())
	}
}

func TestCardViewCacheRetriesFailedLoads(t *testing.T) {
	cache := &cardViewCache{}
	calls := 0
	loader := func(context.Context, []string, string, bool) (map[string]map[string]any, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("temporary failure")
		}
		return map[string]map[string]any{"a": {"name": "original"}}, nil
	}
	if _, err := cache.load(context.Background(), 1, []string{"a"}, "en", true, loader); err == nil {
		t.Fatal("expected failure")
	}
	if result, err := cache.load(context.Background(), 1, []string{"a"}, "en", true, loader); err != nil || result["a"]["name"] != "original" {
		t.Fatalf("retry: %v %v", result, err)
	}
}

func TestCardViewCacheCatalogParity(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(ctx, `SELECT scryfall_id FROM card WHERE lang='en' AND json_array_length(card_faces)>1 ORDER BY scryfall_id LIMIT 20`)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		t.Fatal("no double-faced fixtures")
	}
	s := service{db: db, cardViews: &cardViewCache{}}
	for _, lang := range []string{"", "en", "es", "ja"} {
		for _, preserve := range []bool{true, false} {
			want, err := loadCardViewsFrom(ctx, db, ids, lang, preserve)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				got, err := s.loadCardViews(ctx, ids, lang, preserve)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("catalog parity lang=%s preserve=%v: %v", lang, preserve, err)
				}
			}
		}
	}
	// All source tables must invalidate the cache, even when the change comes
	// from a different process. Roll back the test updates.
	for _, table := range []string{"card", "card_print", "card_print_locale"} {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var before, after int64
		err = tx.QueryRow(ctx, "SELECT revision FROM card_view_revision WHERE id=1").Scan(&before)
		if err == nil {
			_, err = tx.Exec(ctx, "DELETE FROM "+table+" WHERE false")
		}
		if err == nil {
			err = tx.QueryRow(ctx, "SELECT revision FROM card_view_revision WHERE id=1").Scan(&after)
		}
		tx.Rollback(ctx)
		if err != nil || after != before+1 {
			t.Fatalf("revision trigger %s: %d -> %d, %v", table, before, after, err)
		}
	}
}

func BenchmarkCardViewCacheCatalog(b *testing.B) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		b.Skip("catalogue database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ids := []string{"0f16252d-0692-43f6-b980-ed9a6d937637"}
	for _, cached := range []bool{false, true} {
		name := "uncached"
		s := service{db: db}
		if cached {
			name = "cached"
			s.cardViews = &cardViewCache{}
		}
		b.Run(name, func(b *testing.B) {
			if _, err := s.loadCardViews(ctx, ids, "en", true); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := s.loadCardViews(ctx, ids, "en", true)
				if err != nil || len(out) != 1 {
					b.Fatalf("lookup: %v %v", out, err)
				}
			}
		})
	}
}
