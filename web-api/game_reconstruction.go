package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Runtime reconstruction is server-only. Public handlers must project the
// returned canonical state using the viewer's permissions before serialization.
func reconstructGameState(ctx context.Context, gameID string) (map[string]any, error) {
	var response struct {
		GameID  string         `json:"gameId"`
		Version int64          `json:"version"`
		State   map[string]any `json:"state"`
	}
	if err := fetchRuntimeProjection(ctx, "/internal/state/"+url.PathEscape(gameID), &response); err != nil {
		return nil, err
	}
	if response.GameID != gameID || response.Version < 1 || response.State["gameId"] != gameID || response.State["version"] != float64(response.Version) {
		return nil, fmt.Errorf("runtime reconstruction identity mismatch")
	}
	return response.State, nil
}

// authorizedGameProjection is the entry point for snapshot and zone handlers.
// Resolve membership from PostgreSQL; never accept caller-supplied viewer roles.
func (s service) authorizedGameProjection(ctx context.Context, gameID, viewer string) (map[string]any, int, error) {
	access, err := gameAccess(ctx, s.db, gameID, viewer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 404, nil
	}
	if err != nil {
		return nil, 500, err
	}
	member := access["member"] == true
	if access["room_status"] == "archived" || (!member && access["owner_id"] != viewer) {
		return nil, 403, nil
	}
	projected, err := projectGameState(ctx, gameID, viewer, member)
	if err != nil {
		return nil, 503, err
	}
	// Membership may change during reconstruction.
	current, err := gameAccess(ctx, s.db, gameID, viewer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 404, nil
	}
	if err != nil {
		return nil, 500, err
	}
	if current["room_status"] == "archived" || current["member"] != member || (!member && current["owner_id"] != viewer) {
		return nil, 403, nil
	}
	projected["viewerMember"] = member
	return projected, 200, nil
}

// The membership flag must come from the server-side game access query.
func projectGameState(ctx context.Context, gameID, viewer string, member bool) (map[string]any, error) {
	role := "viewer"
	if member {
		role = "member"
	}
	var response map[string]any
	if err := fetchRuntimeProjection(ctx, "/internal/projection/"+url.PathEscape(gameID)+"/"+url.PathEscape(viewer)+"/"+role, &response); err != nil {
		return nil, err
	}
	version, ok := response["version"].(float64)
	if response["gameId"] != gameID || !ok || version < 1 {
		return nil, fmt.Errorf("runtime projection identity mismatch")
	}
	return response, nil
}

func fetchRuntimeProjection(ctx context.Context, path string, response any) error {
	base := strings.TrimRight(os.Getenv("GAME_RUNTIME_INTERNAL_URL"), "/")
	if base == "" {
		base = "http://game-runtime:8091"
	}
	secret := os.Getenv("GAME_RUNTIME_TICKET_SECRET")
	if secret == "" {
		return fmt.Errorf("runtime state secret is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(req.Method + "\n" + req.URL.EscapedPath()))
	req.Header.Set("X-CommanderZone-Signature", hex.EncodeToString(mac.Sum(nil)))
	res, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("runtime reconstruction returned HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(response)
}
