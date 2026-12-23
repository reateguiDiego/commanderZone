package main

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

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
