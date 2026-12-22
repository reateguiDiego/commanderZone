package main

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

func gameDebugPath(r *http.Request) bool {
	p := strings.Split(r.URL.Path, "/")
	return r.Method == http.MethodGet && len(p) == 5 && p[1] == "games" && p[2] != "" && p[3] == "debug" && p[4] == "health"
}
func (s service) gameDebugHealth(w http.ResponseWriter, r *http.Request) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	if c.Impersonated {
		bad(403, "Impersonated sessions cannot enter rooms or games.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	id := strings.Split(r.URL.Path, "/")[2]
	projection, status, err := s.authorizedGameProjection(ctx, id, c.ID)
	if status == 403 {
		bad(403, "Game access denied.")
		return
	}
	if status == 404 {
		bad(404, "Game not found.")
		return
	}
	if err != nil {
		bad(503, "Game state reconstruction failed.")
		return
	}
	var report map[string]any
	if err = fetchRuntimeProjection(ctx, "/internal/debug/"+url.PathEscape(id), &report); err != nil || report["gameId"] != id {
		bad(503, "Game diagnostics unavailable.")
		return
	}
	players := []map[string]any{}
	languages := map[string]bool{}
	cardKeys := map[string]bool{}
	prints := map[string]bool{}
	// Only the already authorized projection contributes to card counts.
	for playerID, raw := range analysisMap(projection["players"]) {
		p := analysisMap(raw)
		var name, lang string
		if err = s.db.QueryRow(ctx, `SELECT display_name,card_language FROM app_user WHERE id=$1`, playerID).Scan(&name, &lang); err != nil {
			bad(503, "Game diagnostics unavailable.")
			return
		}
		if lang != "" {
			languages[lang] = true
		}
		players = append(players, map[string]any{"playerId": playerID, "displayName": name, "deckName": p["deckName"], "status": p["status"]})
		for _, raw := range analysisMap(p["zones"]) {
			for _, item := range analysisList(raw) {
				card := analysisMap(item)
				if card["hidden"] == true {
					continue
				}
				key := deckString(card["cardKey"])
				if key != "" {
					cardKeys[key] = true
				}
				print := deckString(card["printId"])
				if print == "" && strings.HasPrefix(key, "scryfall:") {
					parts := strings.Split(key, ":")
					if len(parts) > 1 {
						print = parts[1]
					}
				}
				if print != "" {
					prints[print] = true
				}
			}
		}
	}
	sort.Slice(players, func(i, j int) bool { return deckString(players[i]["playerId"]) < deckString(players[j]["playerId"]) })
	access, err := gameAccess(ctx, s.db, id, c.ID)
	if err != nil || access["room_status"] == "archived" || access["member"] != projection["viewerMember"] || access["member"] != true && access["owner_id"] != c.ID {
		bad(403, "Game access denied.")
		return
	}
	report["context"] = map[string]any{"players": players, "viewerCount": len(players), "languageCount": len(languages), "uniqueCardCount": len(cardKeys), "uniqueScryfallIdCount": len(prints), "debugObserved": report["enabled"], "usingLegacyLocalizationFallback": nil}
	report["enabled"] = true
	writeJSON(w, 200, report)
}
