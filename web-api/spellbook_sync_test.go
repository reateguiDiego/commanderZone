package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSpellbookPageRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if r.Header.Get("User-Agent") != "CommanderZone/1.0 deck-analysis" {
			t.Error("missing user agent")
		}
		if attempts == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[{"id":1}],"next":null}`))
	}))
	defer server.Close()
	page, err := spellPage(context.Background(), server.Client(), server.URL)
	if err != nil || attempts != 2 || len(spellList(page["results"])) != 1 {
		t.Fatalf("retry failed: attempts=%d page=%v err=%v", attempts, page, err)
	}
}

func TestSpellbookPagePermanentFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer server.Close()
	if _, err := spellPage(context.Background(), server.Client(), server.URL); err == nil {
		t.Fatal("expected HTTP error")
	}
}
