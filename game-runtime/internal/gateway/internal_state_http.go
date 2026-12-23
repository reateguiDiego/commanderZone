package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	runtimesvc "commanderzone/game-runtime/internal/runtime"
	"commanderzone/game-runtime/internal/state"
)

// InternalStateHTTPServer exposes authoritative reconstruction only to trusted
// control-plane callers. Its response is never a public viewer projection.
type InternalStateHTTPServer struct {
	runtime *runtimesvc.Service
	secret  []byte
}

func NewInternalStateHTTPServer(runtime *runtimesvc.Service, secret string) *InternalStateHTTPServer {
	return &InternalStateHTTPServer{runtime: runtime, secret: []byte(secret)}
}

func (s *InternalStateHTTPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(r.Method + "\n" + r.URL.EscapedPath()))
	signature, err := hex.DecodeString(strings.TrimSpace(r.Header.Get("X-CommanderZone-Signature")))
	if len(s.secret) == 0 || err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		http.Error(w, "invalid runtime state signature", 401)
		return
	}
	gameID := strings.TrimPrefix(r.URL.Path, "/internal/state/")
	viewer := ""
	member := false
	projection := strings.HasPrefix(r.URL.Path, "/internal/projection/")
	if projection {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/internal/projection/"), "/")
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || (parts[2] != "member" && parts[2] != "viewer") {
			http.Error(w, "invalid projection request", 400)
			return
		}
		gameID, viewer, member = parts[0], parts[1], parts[2] == "member"
	}
	if gameID == "" || strings.Contains(gameID, "/") {
		http.Error(w, "gameId is required", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	recovered, err := s.runtime.ReconstructState(ctx, gameID)
	if errors.Is(err, runtimesvc.ErrActorStateNotFound) {
		http.Error(w, "game state not found", 404)
		return
	}
	if err != nil {
		http.Error(w, "game state reconstruction failed", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if projection {
		_ = json.NewEncoder(w).Encode(state.ProjectCardZones(recovered, viewer, member))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"gameId": gameID, "version": recovered.Version, "state": recovered})
}
