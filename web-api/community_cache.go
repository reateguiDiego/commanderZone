package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"
)

const responseMaxCacheEntries = 256
const responseMaxCacheBytes = 32 * 1024 * 1024

type responseCacheEntry struct {
	body    []byte
	expires time.Time
	used    time.Time
}

type responseCache struct {
	maxEntries int
	mu         sync.Mutex
	entries    map[string]responseCacheEntry
	bytes      int
	flights    singleflight.Group
}

type communityReadCache struct {
	responseCache
	revision  communityRevisionCache
	responses communityCacheMetrics
	previews  communityCacheMetrics
}

type communityCacheMetrics struct {
	hits, misses, builds, buildUs atomic.Uint64
}

func (m *communityCacheMetrics) snapshot() map[string]uint64 {
	return map[string]uint64{"hits": m.hits.Load(), "misses": m.misses.Load(), "builds": m.builds.Load(), "buildUs": m.buildUs.Load()}
}

func (m *communityCacheMetrics) built(start time.Time) {
	m.builds.Add(1)
	m.buildUs.Add(uint64(time.Since(start).Microseconds()))
}

type communityRevisionCache struct {
	mu         sync.Mutex
	value      string
	until      time.Time
	generation uint64
	flight     singleflight.Group
	metrics    communityCacheMetrics
}

func (c *communityReadCache) invalidateRevision() {
	if c == nil {
		return
	}
	r := &c.revision
	r.mu.Lock()
	defer r.mu.Unlock()
	r.until = time.Time{}
	r.generation++
}

var sharedCommunityTags = []string{"community.home", "community.decks", "community.catalog"}

// Home and deck lists cover the same public deck changes. Keep per-user
// revisions separate so a change to one profile leaves other profiles warm.
func (s service) sharedCommunityRevision(ctx context.Context) (string, error) {
	r := &s.communityCache.revision
	r.mu.Lock()
	if time.Now().Before(r.until) {
		value := r.value
		r.mu.Unlock()
		r.metrics.hits.Add(1)
		return value, nil
	}
	generation := r.generation
	r.mu.Unlock()
	r.metrics.misses.Add(1)
	result := r.flight.DoChan(strconv.FormatUint(generation, 10), func() (any, error) {
		r.mu.Lock()
		if r.generation == generation && time.Now().Before(r.until) {
			value := r.value
			r.mu.Unlock()
			return value, nil
		}
		r.mu.Unlock()
		start := time.Now()
		defer r.metrics.built(start)
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		value, err := s.communityRevision(work, sharedCommunityTags)
		if err == nil {
			r.mu.Lock()
			if r.generation == generation {
				r.value, r.until = value, start.Add(time.Second)
			}
			r.mu.Unlock()
		}
		return value, err
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-result:
		if res.Err != nil {
			return "", res.Err
		}
		return res.Val.(string), nil
	}
}

func (c *responseCache) get(key string, now time.Time) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !now.Before(entry.expires) {
		delete(c.entries, key)
		c.bytes -= len(entry.body)
		return nil, false
	}
	entry.used = now
	c.entries[key] = entry
	return entry.body, true
}

func (c *responseCache) put(key string, body []byte, now time.Time, ttl time.Duration) {
	if len(body) > responseMaxCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]responseCacheEntry{}
	}
	if previous, ok := c.entries[key]; ok {
		c.bytes -= len(previous.body)
		delete(c.entries, key)
	}
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
			c.bytes -= len(e.body)
		}
	}
	maxEntries := c.maxEntries
	if maxEntries == 0 {
		maxEntries = responseMaxCacheEntries
	}
	for len(c.entries) >= maxEntries || c.bytes+len(body) > responseMaxCacheBytes {
		oldest := ""
		var used time.Time
		for k, e := range c.entries {
			if oldest == "" || e.used.Before(used) {
				oldest = k
				used = e.used
			}
		}
		c.bytes -= len(c.entries[oldest].body)
		delete(c.entries, oldest)
	}
	c.entries[key] = responseCacheEntry{body: body, expires: now.Add(ttl), used: now}
	c.bytes += len(body)
}

type communityResponse struct {
	route  *routeMetrics
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *communityResponse) serializationMetrics() *routeMetrics { return r.route }

func (r *communityResponse) Header() http.Header { return r.header }
func (r *communityResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}
func (r *communityResponse) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = 200
	}
	return r.body.Write(p)
}

func communityCacheScope(r *http.Request) (string, []string, time.Duration, bool) {
	path := r.URL.Path
	query := r.URL.Query()
	normalized := url.Values{}
	if query.Has("lang") {
		lang := strings.ToLower(strings.TrimSpace(query.Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			return "", nil, 0, false
		}
		normalized.Set("lang", lang)
	}
	tags := []string{}
	ttl := 60 * time.Second
	switch {
	case path == "/community":
		tags = []string{"community.home"}
	case path == "/community/decks" || path == "/community/precons":
		tags = []string{"community.decks"}
	case path == "/community/indexable":
		tags = []string{"community.decks", "community.profiles"}
	case communityUserPath(path):
		tags = []string{"community.profiles"}
	case path == "/community/top-commanders" || path == "/community/top-cards":
		ttl = 300 * time.Second
	case communityDiscoveryPath(path):
		tags = []string{"community.decks"}
	// Viewer-specific likedByViewer and analysis snapshots must remain live.
	default:
		return "", nil, 0, false
	}
	if path == "/community/decks" || path == "/community/precons" || communityUserPath(path) {
		for _, key := range []string{"q", "commander", "format", "colors", "bracket"} {
			if key == "bracket" && communityUserPath(path) {
				continue
			}
			v := strings.TrimSpace(query.Get(key))
			if utf8.RuneCountInString(v) > 100 {
				return "", nil, 0, false
			}
			if v != "" {
				normalized.Set(key, v)
			}
		}
		page, _ := strconv.Atoi(strings.TrimSpace(query.Get("page")))
		normalized.Set("page", strconv.Itoa(max(1, page)))
	} else if path == "/community/top-commanders" || path == "/community/top-cards" {
		kind := strings.ToLower(strings.TrimSpace(query.Get("type")))
		colors := strings.ToUpper(strings.TrimSpace(query.Get("colors")))
		if len(kind) > 32 || len(colors) > 32 {
			return "", nil, 0, false
		}
		normalized.Set("type", kind)
		normalized.Set("colors", colors)
	}
	if len(path) > 512 {
		return "", nil, 0, false
	}
	return path + "?" + normalized.Encode(), append(tags, "community.catalog"), ttl, true
}

func (s service) communityRevision(ctx context.Context, tags []string) (string, error) {
	var revision string
	// Card view revisions also cover imports and locale changes made by workers.
	err := s.db.QueryRow(ctx, `SELECT jsonb_build_array(
  (SELECT revision FROM card_view_revision WHERE id=1),
  (SELECT coalesce(jsonb_object_agg(tag,revision),'{}'::jsonb) FROM community_analysis_cache_revision WHERE tag=ANY($1::text[])), (SELECT coalesce(jsonb_object_agg(key,version),'{}'::jsonb) FROM deck_analysis_data_version)
 )::text`, tags).Scan(&revision)
	return revision, err
}

func writeCommunityResponse(w http.ResponseWriter, response *communityResponse, cacheStatus string) {
	for k, values := range response.header {
		for _, value := range values {
			w.Header().Add(k, value)
		}
	}
	w.Header().Set("X-CZ-Cache", cacheStatus)
	w.WriteHeader(response.status)
	_, _ = w.Write(response.body.Bytes())
}

func writeCommunityCacheHit(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-CZ-Backend", "go")
	w.Header().Set("X-CZ-Cache", "hit")
	_, _ = w.Write(body)
}

func (s service) cachedCommunityRead(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) {
	key, tags, ttl, ok := communityCacheScope(r)
	if !ok || s.communityCache == nil {
		s.communityPublicRead(ctx, w, r, viewer)
		return
	}
	if communityUserPath(r.URL.Path) {
		raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/community/users/"), "/"))
		decoded, err := url.PathUnescape(raw)
		if err != nil {
			decoded = raw
		}
		handle := strings.ToLower(decoded)
		var user string
		if err = s.db.QueryRow(ctx, "SELECT id FROM app_user WHERE lower(public_handle)=$1 OR lower(display_name) IN ($1,$2) LIMIT 1", handle, strings.ReplaceAll(handle, "-", " ")).Scan(&user); err != nil {
			s.communityPublicRead(ctx, w, r, viewer)
			return
		}
		tags = append(tags, "community.user."+user)
	}
	var revision string
	var err error
	shared := r.URL.Path == "/community" || r.URL.Path == "/community/decks"
	if shared {
		tags = sharedCommunityTags
		revision, err = s.sharedCommunityRevision(ctx)
	} else {
		revision, err = s.communityRevision(ctx, tags)
	}
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		return
	}
	key = fmt.Sprintf("%s|%s", key, revision)
	if body, ok := s.communityCache.get(key, time.Now()); ok {
		s.communityCache.responses.hits.Add(1)
		writeCommunityCacheHit(w, body)
		return
	}
	s.communityCache.responses.misses.Add(1)
	// Independent computation context lets simultaneous callers share one
	// miss even if the request that initiated it disconnects.
	result := s.communityCache.flights.DoChan(key, func() (any, error) {
		if body, ok := s.communityCache.get(key, time.Now()); ok {
			return body, nil
		}
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		defer s.communityCache.responses.built(time.Now())
		response := &communityResponse{header: make(http.Header), route: requestRoute(work)}
		s.communityPublicRead(work, response, r.WithContext(work), viewer)
		if response.status == 200 && json.Valid(response.body.Bytes()) {
			body := append([]byte(nil), response.body.Bytes()...)
			current, e := s.communityRevision(work, tags)
			if e == nil && current == revision {
				s.communityCache.put(key, body, time.Now(), ttl)
			} else if shared {
				s.communityCache.invalidateRevision()
			}
			return response, nil
		}
		return response, nil
	})
	select {
	case <-ctx.Done():
		return
	case value := <-result:
		if value.Err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
		switch v := value.Val.(type) {
		case []byte:
			writeCommunityCacheHit(w, v)
		case *communityResponse:
			writeCommunityResponse(w, v, "miss")
		}
	}
}
