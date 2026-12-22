package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReconstructGameStateClient(t *testing.T) {
	t.Setenv("GAME_RUNTIME_TICKET_SECRET", "test-secret")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mac := hmac.New(sha256.New, []byte("test-secret"))
		mac.Write([]byte("GET\n/internal/state/game-1"))
		if r.URL.Path != "/internal/state/game-1" || r.Header.Get("X-CommanderZone-Signature") != hex.EncodeToString(mac.Sum(nil)) {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"gameId":"game-1","version":3,"state":{"gameId":"game-1","version":3}}`))
	}))
	defer server.Close()
	t.Setenv("GAME_RUNTIME_INTERNAL_URL", server.URL)
	state, err := reconstructGameState(context.Background(), "game-1")
	if err != nil || state["version"] != float64(3) {
		t.Fatal(state, err)
	}
}
