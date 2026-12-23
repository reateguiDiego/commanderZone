package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestChatReactionToggleReplacesAndRemoves(t *testing.T) {
	current := map[string]any{"like": []any{map[string]any{"userId": "a"}, map[string]any{"userId": "b"}}}
	updated := mutateChatReactions(current, "a", "Alice", "love", time.Now())
	if len(analysisList(updated["like"])) != 1 || len(analysisList(updated["love"])) != 1 {
		t.Fatal(updated)
	}
	updated = mutateChatReactions(updated, "a", "Alice", "love", time.Now())
	if updated["love"] != nil || len(analysisList(updated["like"])) != 1 {
		t.Fatal(updated)
	}
}

func TestHTTPCommandRoute(t *testing.T) {
	if !gameCommandPath(httptest.NewRequest("POST", "/games/g/commands", nil)) || gameCommandPath(httptest.NewRequest("GET", "/games/g/commands", nil)) {
		t.Fatal("incorrect route")
	}
}
