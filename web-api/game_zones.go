package main

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func gameZonePath(r *http.Request) bool {
	p := strings.Split(r.URL.Path, "/")
	return r.Method == http.MethodGet && len(p) == 6 && p[1] == "games" && p[2] != "" && p[3] == "zones" && p[4] != "" && p[5] != "" && os.Getenv("GAMEPLAY_ZONE_READS_ENABLED") != "0"
}

func (s service) gameZone(w http.ResponseWriter, r *http.Request) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	if c.Impersonated {
		writeJSON(w, 403, map[string]string{"error": "Impersonated sessions cannot enter rooms or games."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	eligible, err := s.recordActivity(ctx, r, c.ID)
	if err != nil || !eligible {
		s.nativeRouteFailure(w, r)
		return
	}
	p := strings.Split(r.URL.Path, "/")
	gameID, playerID, zone := p[2], p[4], p[5]
	snapshot, status, err := s.authorizedGameProjection(ctx, gameID, c.ID)
	if status == 403 || status == 404 {
		message := "Game access denied."
		if status == 404 {
			message = "Game not found."
		}
		writeJSON(w, status, map[string]string{"error": message})
		return
	}
	if err != nil {
		s.nativeRouteFailure(w, r)
		return
	}
	zones := analysisMap(analysisPath(snapshot, "players", playerID, "zones"))
	raw, exists := zones[zone]
	if !exists {
		writeJSON(w, 404, map[string]string{"error": "Zone not found."})
		return
	}
	cards := analysisList(raw)
	// A directed top reveal has a public marker even for viewers outside its audience.
	if zone == "library" && playerID != c.ID && len(cards) == 0 && snapshot["gamePhase"] != "MULLIGAN" && analysisPath(snapshot, "players", playerID, "topLibraryRevealMarker") == true {
		cards = append(cards, map[string]any{"instanceId": playerID + "-hidden-library-top", "ownerId": playerID, "controllerId": playerID, "name": "Hidden card", "hidden": true, "tapped": false, "faceDown": true, "zone": zone})
	}
	payload, err := s.buildZonePage(ctx, gameID, playerID, zone, c.ID, bracketInt(snapshot["version"]), cards, r)
	if err != nil || payload == nil {
		s.nativeRouteFailure(w, r)
		return
	}
	// Recheck access after catalogue reads, before sending private information.
	access, err := gameAccess(ctx, s.db, gameID, c.ID)
	if err != nil || access["room_status"] == "archived" || access["member"] != snapshot["viewerMember"] || access["member"] != true && access["owner_id"] != c.ID {
		writeJSON(w, 403, map[string]string{"error": "Game access denied."})
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, 200, payload)
}

func zonePageNumber(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}

func filterZoneCards(cards []map[string]any, r *http.Request) ([]map[string]any, int) {
	query := r.URL.Query()
	typ := strings.ToLower(strings.TrimSpace(query.Get("type")))
	search := strings.ToLower(strings.TrimSpace(query.Get("search")))
	matching := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		if strings.Contains(strings.ToLower(deckString(card["typeLine"])), typ) && strings.Contains(strings.ToLower(deckString(card["name"])), search) {
			matching = append(matching, card)
		}
	}
	total := len(matching)
	offset := min(total, max(0, zonePageNumber(query.Get("offset"), 0)))
	limit := min(200, max(1, zonePageNumber(query.Get("limit"), 100)))
	return matching[offset:min(total, offset+limit)], total
}

func zoneCardView(card, bundle map[string]any, zone, viewer, player string) map[string]any {
	if card["hidden"] == true {
		return project(card, "instanceId ownerId controllerId name hidden tapped faceDown position rotation counters zone")
	}
	out := project(card, "instanceId ownerId controllerId zone isCommander isToken tokenMeta tapped rotation counters faceRuntimeStats position faceDown activeFaceIndex dungeonMarker revealedTo revealMarker")
	for _, key := range strings.Fields("scryfallId name imageUris cardFaces typeLine manaCost colorIdentity oracleText") {
		out[key] = bundle[key]
	}
	for _, key := range []string{"power", "toughness", "loyalty", "defense", "saga"} {
		out[key] = analysisMap(card["mutableStats"])[key]
	}
	for _, key := range []string{"power", "toughness", "loyalty", "defense"} {
		out["default"+strings.ToUpper(key[:1])+key[1:]] = analysisMap(bundle["baseStats"])[key]
	}
	out["hasRulings"] = analysisPath(bundle, "layoutMetadata", "hasRulings") == true
	out["isTokenCopy"] = analysisPath(card, "tokenMeta", "isCopy") == true
	if zone == "library" && viewer != player {
		out["faceDown"] = false
	}
	out["dungeonMarker"] = analysisPath(card, "mutableStats", "dungeonMarker")
	return out
}

func (s service) buildZonePage(ctx context.Context, gameID, playerID, zone, viewer string, version int, raw []any, r *http.Request) (map[string]any, error) {
	refs := []string{}
	seen := map[string]bool{}
	for _, item := range raw {
		card := analysisMap(item)
		if card["hidden"] == true {
			continue
		}
		ref := bootstrapCardReference(card)
		if ref == "" {
			return nil, nil
		}
		if !seen[ref] {
			refs = append(refs, ref)
			seen[ref] = true
		}
	}
	catalog, _, err := s.loadGameCatalog(ctx, gameID, refs, version)
	if err != nil || catalog == nil {
		return nil, err
	}
	cards := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		card := analysisMap(item)
		cards = append(cards, zoneCardView(card, catalog[bootstrapCardReference(card)], zone, viewer, playerID))
	}
	page, total := filterZoneCards(cards, r)
	ids := []string{}
	for _, card := range page {
		if id := deckString(card["scryfallId"]); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		var lang string
		if err := s.db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, viewer).Scan(&lang); err != nil {
			return nil, err
		}
		localized, err := loadCardViewsFrom(ctx, s.db, ids, lang, true)
		if err != nil {
			return nil, err
		}
		for _, card := range page {
			if local := localized[deckString(card["scryfallId"])]; local != nil {
				card["imageUris"] = local["imageUris"]
				card["cardFaces"] = local["cardFaces"]
				card["hasRulings"] = local["hasRulings"] == true
			}
		}
	}
	return map[string]any{"gameId": gameID, "playerId": playerID, "zone": zone, "total": total, "data": page}, nil
}
