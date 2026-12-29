package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type searchOrderTracer struct {
	queries int
}

func (t *searchOrderTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "distinct_cards AS") {
		t.queries++
	}
	return ctx
}

func (*searchOrderTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestCardSearchReusesOrderedResults(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue database required")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	tracer := &searchOrderTracer{}
	config.ConnConfig.Tracer = tracer
	ctx := context.Background()
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := service{db: db, catalog: newCatalogCache(), cardViews: &cardViewCache{}}
	for _, step := range []struct {
		params   string
		revision int64
		want     int
	}{
		{"q=dragon&lang=en&page=1&limit=25", 1, 1},
		{"q=dragon&lang=en&page=2&limit=10", 1, 1},
		{"q=dragon&lang=en&page=99999", 1, 1},
		{"q=dragon&lang=en&sort=name_desc", 1, 2},
		{"q=dragon&lang=en&commanderLegal=true", 1, 3},
		{"q=dragon&lang=en&page=2", 2, 4},
		{"q=zznomatchzz&lang=en", 2, 4},
	} {
		q, err := url.ParseQuery(step.params)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.searchCardPage(ctx, q, q.Get("lang"), q.Get("sort"), step.revision); err != nil {
			t.Fatal(err)
		}
		if tracer.queries != step.want {
			t.Fatalf("%s: got %d queries, want %d", step.params, tracer.queries, step.want)
		}
	}
}

func TestCardSearchConcurrentCatalog(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue database required")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 12
	config.ConnConfig.Tracer = &apiDatabaseTracer{}
	db, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := service{db: db, catalog: &catalogCache{}, cardViews: &cardViewCache{}}
	route := &routeMetrics{}
	ctx := context.WithValue(context.Background(), routeKey{}, route)
	const users = 100
	for _, phase := range []string{"cold", "warm"} {
		before := route.query.count.Load()
		start := time.Now()
		var wg sync.WaitGroup
		for i := 0; i < users; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req := httptest.NewRequest("GET", "/cards/search?q=dragon&commanderLegal=true&lang=en&limit=25&page=2", nil)
				w := httptest.NewRecorder()
				if !s.searchCards(ctx, w, req) || w.Code != 200 || w.Body.Len() == 0 {
					t.Errorf("search failed: %d", w.Code)
				}
			}()
		}
		wg.Wait()
		queries := route.query.count.Load() - before
		t.Logf("%s: %d requests, %d SQL queries, %v", phase, users, queries, time.Since(start))
		if queries < users || queries > users+4 || (phase == "warm" && queries != users) {
			t.Fatalf("unexpected SQL count: %d", queries)
		}
	}
}

func TestCardSearchSharesLoadsAndRetries(t *testing.T) {
	var cache responseCache
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	load := func(ctx context.Context) ([]byte, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return []byte("page"), ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := cache.loadSearch(ctx, "key", load)
		done <- err
	}()
	<-started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			page, err := cache.loadSearch(context.Background(), "key", load)
			if err != nil || string(page) != "page" {
				t.Errorf("page %q: %v", page, err)
			}
		}()
	}
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("loads: %d", calls.Load())
	}
	failure := errors.New("temporary failure")
	_, err := cache.loadSearch(context.Background(), "retry", func(context.Context) ([]byte, error) { return nil, failure })
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if page, err := cache.loadSearch(context.Background(), "retry", load); err != nil || string(page) != "page" {
		t.Fatalf("retry: %q %v", page, err)
	}
}

func TestCardSearchCacheCatalogParity(t *testing.T) {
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
	cached := service{db: db, catalog: &catalogCache{}, cardViews: &cardViewCache{}}
	uncached := service{db: db}
	for _, query := range []string{
		"q=sol&lang=en&limit=25",
		"q=Sol%20Ring&lang=en&limit=25",
		"q=anillo&lang=es&limit=25",
		"q=dragon&commanderLegal=true&lang=en&limit=25&page=2",
		"q=dragon&commanderLegal=true&lang=en&limit=25&page=3",
		"q=dragon&lang=es&colors=R&types=creature",
		"q=dragon&lang=en&sort=colors",
		"q=sol&sets=cmm&lang=en",
		"q=token&gameplayKind=token&lang=en",
		"q=anillo&lang=fr&sort=name_desc",
		"q=anillo&lang=fr&sort=name_asc",
		"q=dragon&lang=en&page=99999",
		"q=zznomatchzz&lang=en&limit=25",
		"lang=en&limit=2&sort=name_asc",
		"lang=es&limit=2&sort=name_asc",
		"lang=en&limit=2&sort=name_asc&page=2",
		"lang=en&limit=2&sort=name_desc",
		"lang=en&limit=2&sort=name_asc&colors=U",
		"lang=en&limit=2&sort=name_asc&colors=INVALID",
	} {
		req := httptest.NewRequest("GET", "/cards/search?"+query, nil)
		want := httptest.NewRecorder()
		if !uncached.searchCards(ctx, want, req) {
			t.Fatalf("uncached: %s", query)
		}
		for i := 0; i < 2; i++ {
			got := httptest.NewRecorder()
			if !cached.searchCards(ctx, got, req) || got.Code != want.Code || got.Body.String() != want.Body.String() || got.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("search mismatch: %s, status %d vs %d", query, got.Code, want.Code)
			}
		}
	}
}

func TestCardSearchSharesNameMatchesAcrossPages(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue database required")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = &apiDatabaseTracer{}
	db, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := service{db: db, catalog: &catalogCache{}}
	route := &routeMetrics{}
	ctx := context.WithValue(context.Background(), routeKey{}, route)
	for _, step := range []struct {
		term     string
		revision int64
		queries  uint64
	}{
		{"dragon", 1, 1},
		{"dragon", 1, 0},
		{"dragon", 2, 1},
		{"zznomatchzz", 2, 1},
		{"zznomatchzz", 2, 0},
	} {
		before := route.query.count.Load()
		matches, err := s.searchNameMatches(ctx, step.term, step.revision)
		if err != nil || matches == nil || len(matches.IDs) != len(matches.Ranks) {
			t.Fatalf("matches for %s: %v", step.term, err)
		}
		if got := route.query.count.Load() - before; got != step.queries {
			t.Fatalf("%s revision %d: got %d queries, want %d", step.term, step.revision, got, step.queries)
		}
	}
}
