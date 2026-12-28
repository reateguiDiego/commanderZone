package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCommunitySharedRevisionAndPreviews(t *testing.T) {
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
	cache := &communityReadCache{}
	s := service{db: db, communityCache: cache}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.sharedCommunityRevision(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := cache.revision.metrics.builds.Load(); got != 1 {
		t.Fatalf("40 requests: %d revision queries", got)
	}
	first, err := s.communityHomePreviews(ctx, db, "en")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.communityHomePreviews(ctx, db, "en")
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if err != nil || cache.previews.hits.Load() != 1 || string(firstJSON) != string(secondJSON) {
		t.Fatal("preview cache mismatch", err)
	}
	// A maintenance process publishes a new catalog revision on commit.
	if _, err = db.Exec(ctx, "UPDATE card_print_locale SET lang=lang WHERE false"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.communityHomePreviews(ctx, db, "en"); err != nil || cache.previews.builds.Load() != 2 {
		t.Fatal("catalog update did not refresh previews", err)
	}
}

func TestCommunityCacheBoundsAndExpiry(t *testing.T) {
	c := &communityReadCache{}
	now := time.Now()
	c.put("first", []byte("first"), now, time.Second)
	if _, ok := c.get("first", now); !ok {
		t.Fatal("missing cached value")
	}
	if _, ok := c.get("first", now.Add(time.Second)); ok {
		t.Fatal("expired value returned")
	}
	for i := 0; i < communityMaxCacheEntries+5; i++ {
		c.put(fmt.Sprint(i), []byte("value"), now.Add(time.Duration(i)*time.Millisecond), time.Minute)
	}
	if len(c.entries) != communityMaxCacheEntries {
		t.Fatal("entry limit exceeded")
	}
	if _, ok := c.get("0", now.Add(time.Second)); ok {
		t.Fatal("oldest entry retained")
	}
}

func TestCommunityCacheSeparatesLanguagesAndViewers(t *testing.T) {
	scope := func(path string) (string, bool) {
		key, _, _, ok := communityCacheScope(httptest.NewRequest("GET", path, nil))
		return key, ok
	}
	a, _ := scope("/community/decks")
	b, _ := scope("/community/decks?lang=en")
	if a == b {
		t.Fatal("language keys collide")
	}
	a, _ = scope("/community/decks?q=Test&page=1")
	b, _ = scope("/community/decks?page=1&q=Test")
	if a != b {
		t.Fatal("query order must not affect key")
	}
	for _, path := range []string{"/community/decks/abc", "/community/decks/abc/analysis", "/landing/preview"} {
		if _, ok := scope(path); ok {
			t.Fatalf("cached viewer-specific or random endpoint %s", path)
		}
	}
}
