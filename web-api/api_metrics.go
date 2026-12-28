package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Fixed buckets bound memory consumption regardless of traffic volume.
var apiLatencyBuckets = [...]int64{5, 10, 25, 50, 100, 250, 500, 1000, 2000, 5000, 10000, 30000}

type apiMetrics struct {
	routes    map[string]*routeMetrics
	inFlight  atomic.Int64
	completed atomic.Uint64
	errors    atomic.Uint64
	latency   [len(apiLatencyBuckets) + 1]atomic.Uint64
}

type measuredResponse struct {
	http.ResponseWriter
	status    int
	route     *routeMetrics
	writeTime time.Duration
}

func (w *measuredResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *measuredResponse) Write(body []byte) (int, error) {
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		w.writeTime += duration
		w.route.write.record(duration)
	}()
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}
func (w *measuredResponse) Unwrap() http.ResponseWriter         { return w.ResponseWriter }
func (w *measuredResponse) serializationMetrics() *routeMetrics { return w.route }

func (m *apiMetrics) handler(next http.Handler) http.Handler {
	m.routes = newRouteMetrics()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.inFlight.Add(1)
		start := time.Now()
		route := m.routes[metricRoute(r)]
		response := &measuredResponse{ResponseWriter: w, route: route}
		defer func() {
			route.request.record(time.Since(start))
			m.inFlight.Add(-1)
			m.completed.Add(1)
			if response.status >= 500 {
				m.errors.Add(1)
				route.errors.Add(1)
			}
			ms := time.Since(start).Milliseconds()
			i := 0
			for i < len(apiLatencyBuckets) && ms > apiLatencyBuckets[i] {
				i++
			}
			m.latency[i].Add(1)
		}()
		next.ServeHTTP(response, r.WithContext(context.WithValue(r.Context(), routeKey{}, route)))
	})
}
func (m *apiMetrics) snapshot(db *pgxpool.Pool) map[string]any {
	stat := db.Stat()
	buckets := map[string]uint64{}
	for i, limit := range apiLatencyBuckets {
		buckets[time.Duration(limit*time.Millisecond.Nanoseconds()).String()] = m.latency[i].Load()
	}
	buckets["overflow"] = m.latency[len(apiLatencyBuckets)].Load()
	return map[string]any{
		"inFlight": m.inFlight.Load(), "completed": m.completed.Load(), "errors": m.errors.Load(),
		"latencyBuckets": buckets, "goroutines": runtime.NumGoroutine(),
		"routes": m.routeSnapshot(),
		"database": map[string]any{
			"max": stat.MaxConns(), "acquired": stat.AcquiredConns(), "idle": stat.IdleConns(), "total": stat.TotalConns(),
			"acquireCount": stat.AcquireCount(), "emptyAcquireCount": stat.EmptyAcquireCount(),
			"canceledAcquireCount": stat.CanceledAcquireCount(), "acquireDurationMs": stat.AcquireDuration().Milliseconds(),
		},
	}
}
func instrumentAPI(next http.Handler, db *pgxpool.Pool, community *communityReadCache) http.Handler {
	addr := os.Getenv("API_METRICS_LISTEN")
	if addr == "" {
		return next
	}
	m := &apiMetrics{}
	handler := m.handler(next)
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		snapshot := m.snapshot(db)
		snapshot["communityCache"] = map[string]any{
			"revisions": community.revision.metrics.snapshot(),
			"responses": community.responses.snapshot(),
			"previews":  community.previews.snapshot(),
		}
		json.NewEncoder(w).Encode(snapshot)
	})
	server := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second}
	go func() { log.Printf("API metrics listener: %v", server.ListenAndServe()) }()
	return handler
}
