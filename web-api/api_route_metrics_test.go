package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRouteMetricsBoundedAndConcurrent(t *testing.T) {
	m := &apiMetrics{}
	handler := m.handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"value": "ok"})
	}))
	const total = 40
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "/decks/private-id/analysis/advanced?token=private-value", nil))
			if w.Code != 200 || w.Body.String() != "{\"value\":\"ok\"}\n" {
				t.Error("response changed")
			}
		}()
	}
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/unknown/private-id", nil))
	wg.Wait()
	routes := m.routeSnapshot()
	if len(routes) != 2 || routes["other"] == nil {
		t.Fatal("unexpected route labels")
	}
	raw, err := json.Marshal(routes)
	if err != nil || strings.Contains(string(raw), "private") {
		t.Fatal("unexpected data in route metrics")
	}
	r := m.routes["/decks/:id/analysis/advanced"]
	if r.request.count.Load() != total || r.serialize.count.Load() != total || r.write.count.Load() != total {
		t.Fatal("missing response measurements")
	}
	var timing routeTiming
	timing.record(100 * time.Microsecond)
	timing.record(100*time.Microsecond + time.Nanosecond)
	timing.record(4 * time.Second)
	if timing.buckets[0].Load() != 1 || timing.buckets[1].Load() != 1 || timing.buckets[len(routeBucketsUs)].Load() != 1 {
		t.Fatal("invalid histogram boundaries")
	}
}

func TestRouteMetricsPoolAndSQL(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("API_METRICS_LISTEN", "127.0.0.1:0")
	t.Setenv("API_DB_MAX_CONNS", "1")
	t.Setenv("API_DB_MIN_CONNS", "0")
	ctx := context.Background()
	db, err := apiPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := &apiMetrics{}
	handler := m.handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tx, err := db.Begin(r.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		wait, cancel := context.WithTimeout(r.Context(), 10*time.Millisecond)
		defer cancel()
		if _, err := db.Exec(wait, "SELECT 1"); err != context.DeadlineExceeded {
			t.Fatalf("expected pool timeout, got %v", err)
		}
		if _, err := tx.Exec(r.Context(), "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(r.Context()); err != nil {
			t.Fatal(err)
		}
		writeJSON(w, 200, true)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/decks", nil))
	route := m.routes["/decks"]
	if route.acquire.count.Load() != 2 || route.acquireErrors.Load() != 1 || route.hold.count.Load() != 1 || route.query.count.Load() != 3 {
		t.Fatal("unexpected pool or query timings")
	}
	if db.Stat().AcquiredConns() != 0 || db.Stat().CanceledAcquireCount() != 1 || db.Stat().AcquireCount() != 1 {
		t.Fatal("unexpected pool counters")
	}
}

func TestEmptyNavigationPagesUseOneQuery(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("API_METRICS_LISTEN", "127.0.0.1:0")
	db, err := apiPool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := service{db: db}
	m := &apiMetrics{}
	handler := m.handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const viewer = "00000000-0000-0000-0000-000000000000"
		if r.URL.Path == "/rooms" {
			s.listRooms(r.Context(), w, r, viewer)
			return
		}
		s.deckList(r.Context(), w, r, viewer)
	}))
	for _, path := range []string{"/decks", "/rooms"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path+"?q=missing", nil))
		if w.Code != 200 || w.Body.String() != "{\"data\":[],\"nextCursor\":null}\n" {
			t.Fatalf("%s: unexpected response %s", path, w.Body.String())
		}
		if got := m.routes[path].query.count.Load(); got != 1 {
			t.Fatalf("%s: %d queries", path, got)
		}
	}
}
