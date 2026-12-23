package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func internalCompactSnapshotPath(r *http.Request) bool {
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	return r.Method == "GET" && len(p) == 5 && p[0] == "internal" && p[1] == "runtime" && p[2] == "games" && p[3] != "" && p[4] == "compact-snapshot"
}

// Provide an independently persisted structured recovery base. Runtime replay
// validates invariants and reconstructs subsequent events from this checkpoint.
func (s service) internalCompactSnapshot(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("GAME_RUNTIME_TICKET_SECRET")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(r.Method + "\n" + r.URL.EscapedPath()))
	provided, err := hex.DecodeString(strings.TrimSpace(r.Header.Get("X-CommanderZone-Signature")))
	if secret == "" || err != nil || !hmac.Equal(provided, mac.Sum(nil)) {
		writeJSON(w, 401, map[string]string{"error": "Invalid runtime snapshot signature."})
		return
	}
	id := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[3]
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var raw []byte
	err = s.db.QueryRow(ctx, `SELECT snapshot::jsonb-'cardCatalog' FROM game WHERE id=$1`, id).Scan(&raw)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Game not found."})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	var state map[string]any
	if json.Unmarshal(raw, &state) != nil {
		writeJSON(w, 500, map[string]string{"error": "Invalid persisted runtime snapshot."})
		return
	}
	if state["runtimeFormat"] != "compact-v2" {
		writeJSON(w, http.StatusGone, map[string]string{"error": "Legacy runtime snapshot format is no longer supported."})
		return
	}
	if state["gameId"] != id || bracketInt(state["version"]) < 1 {
		writeJSON(w, 500, map[string]string{"error": "Invalid persisted runtime snapshot."})
		return
	}
	payload, err := json.Marshal(state)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	sum := sha256.Sum256(payload)
	writeJSON(w, 200, map[string]any{"gameId": id, "version": bracketInt(state["version"]), "snapshot": json.RawMessage(payload), "checksum": hex.EncodeToString(sum[:])})
}
