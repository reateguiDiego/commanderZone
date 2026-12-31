package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only fixed labels are exported. Paths can contain private slugs and IDs.
var readMetricRoutes = [...]string{
	"/me", "/rooms", "/rooms/current", "/decks", "/decks/summary", "/deck-folders",
	"/friends/summary", "/messages/summary", "/community", "/community/decks", "/community/precons",
	"/readyz", "/healthz", "/cards/search",
}

func newRouteMetrics() map[string]*routeMetrics {
	routes := map[string]*routeMetrics{}
	for _, name := range readMetricRoutes {
		routes[name] = &routeMetrics{}
	}
	for _, name := range []string{
		"/decks/:id/analysis", "/decks/:id/analysis/advanced", "/decks/:id/analysis/bracket",
		"/decks/:id", "/decks/:id/tokens/editor", "other", "/auth/login", "/auth/refresh",
	} {
		routes[name] = &routeMetrics{}
	}
	return routes
}

func metricRoute(r *http.Request) string {
	path := r.URL.Path
	if r.Method == http.MethodPost && (path == "/auth/login" || path == "/auth/refresh") {
		return path
	}
	if r.Method != http.MethodGet {
		return "other"
	}
	for _, name := range readMetricRoutes {
		if path == name {
			return name
		}
	}
	if deckAnalysisRoute(r.Method, path) {
		if strings.HasSuffix(path, "/advanced") {
			return "/decks/:id/analysis/advanced"
		}
		if r.URL.Query().Get("view") == "bracket" || r.URL.Query().Get("fields") == "bracket" {
			return "/decks/:id/analysis/bracket"
		}
		return "/decks/:id/analysis"
	}
	if deckDetailPath(path) {
		if strings.HasSuffix(path, "/tokens/editor") {
			return "/decks/:id/tokens/editor"
		}
		return "/decks/:id"
	}
	return "other"
}

type routeKey struct{}

func requestRoute(ctx context.Context) *routeMetrics {
	route, _ := ctx.Value(routeKey{}).(*routeMetrics)
	return route
}

// Non-cumulative buckets and totals can be subtracted between snapshots.
var routeBucketsUs = [...]int64{100, 250, 500, 1000, 2000, 5000, 10000, 25000, 50000, 100000, 250000, 500000, 1000000, 3000000}

type routeTiming struct {
	count, totalNs atomic.Uint64
	buckets        [len(routeBucketsUs) + 1]atomic.Uint64
}

func (t *routeTiming) record(d time.Duration) {
	t.count.Add(1)
	t.totalNs.Add(uint64(d))
	i := 0
	for i < len(routeBucketsUs) && d > time.Duration(routeBucketsUs[i])*time.Microsecond {
		i++
	}
	t.buckets[i].Add(1)
}

func (t *routeTiming) snapshot() map[string]any {
	buckets := make(map[string]uint64, len(t.buckets))
	for i, limit := range routeBucketsUs {
		buckets[(time.Duration(limit) * time.Microsecond).String()] = t.buckets[i].Load()
	}
	buckets["overflow"] = t.buckets[len(routeBucketsUs)].Load()
	return map[string]any{"count": t.count.Load(), "totalUs": t.totalNs.Load() / 1000, "buckets": buckets}
}

type routeMetrics struct {
	request, acquire, hold, query, serialize, write routeTiming
	errors, acquireErrors, queryErrors              atomic.Uint64
}

func (m *apiMetrics) routeSnapshot() map[string]any {
	routes := make(map[string]any)
	for name, r := range m.routes {
		if r.request.count.Load() == 0 && r.acquire.count.Load() == 0 {
			continue
		}
		routes[name] = map[string]any{
			"request": r.request.snapshot(), "errors": r.errors.Load(),
			"acquire": r.acquire.snapshot(), "acquireErrors": r.acquireErrors.Load(),
			"hold": r.hold.snapshot(), "query": r.query.snapshot(), "queryErrors": r.queryErrors.Load(),
			"serialize": r.serialize.snapshot(), "write": r.write.snapshot(),
		}
	}
	return routes
}

// Encode includes the synchronous Write. Subtract just this response's write
// time, never a shared counter that concurrent requests can change.
func encodeResponse(w http.ResponseWriter, data any) {
	measured, ok := w.(interface{ serializationMetrics() *routeMetrics })
	if !ok || measured.serializationMetrics() == nil {
		json.NewEncoder(w).Encode(data)
		return
	}
	start := time.Now()
	var writeBefore time.Duration
	response, direct := w.(*measuredResponse)
	if direct {
		writeBefore = response.writeTime
	}
	json.NewEncoder(w).Encode(data)
	elapsed := time.Since(start)
	if direct {
		elapsed -= response.writeTime - writeBefore
	}
	measured.serializationMetrics().serialize.record(elapsed)
}

type apiDatabaseTracer struct {
	mu     sync.Mutex
	leases map[*pgx.Conn]connectionLease
}

type connectionLease struct {
	start time.Time
	route *routeMetrics
}

type acquireStartKey struct{}
type queryStartKey struct{}

func (*apiDatabaseTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	if requestRoute(ctx) == nil {
		return ctx
	}
	return context.WithValue(ctx, acquireStartKey{}, time.Now())
}

func (t *apiDatabaseTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	start, ok := ctx.Value(acquireStartKey{}).(time.Time)
	if !ok {
		return
	}
	route := requestRoute(ctx)
	now := time.Now()
	route.acquire.record(now.Sub(start))
	if data.Err != nil {
		route.acquireErrors.Add(1)
		return
	}
	t.mu.Lock()
	if t.leases == nil {
		t.leases = make(map[*pgx.Conn]connectionLease)
	}
	t.leases[data.Conn] = connectionLease{now, route}
	t.mu.Unlock()
}

func (t *apiDatabaseTracer) TraceRelease(_ *pgxpool.Pool, data pgxpool.TraceReleaseData) {
	t.mu.Lock()
	lease, ok := t.leases[data.Conn]
	delete(t.leases, data.Conn)
	t.mu.Unlock()
	if ok {
		lease.route.hold.record(time.Since(lease.start))
	}
}

func (*apiDatabaseTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if requestRoute(ctx) == nil {
		return ctx
	}
	return context.WithValue(ctx, queryStartKey{}, time.Now())
}

// pgx ends the span when the rows close, including client-side scanning.
func (*apiDatabaseTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if start, ok := ctx.Value(queryStartKey{}).(time.Time); ok {
		route := requestRoute(ctx)
		route.query.record(time.Since(start))
		if data.Err != nil {
			route.queryErrors.Add(1)
		}
	}
}
