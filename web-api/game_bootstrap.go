package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

func gameSnapshotPath(r *http.Request) bool {
	p := strings.Split(r.URL.Path, "/")
	return r.Method == http.MethodGet && len(p) == 4 && p[1] == "games" && p[2] != "" && (p[3] == "snapshot" || p[3] == "bootstrap")
}

func bootstrapV2Path(r *http.Request) bool {
	p := strings.Split(r.URL.Path, "/")
	return r.Method == "GET" && len(p) == 4 && p[1] == "games" && p[2] != "" && p[3] == "bootstrap" && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("contract")), "v2")
}

func bootstrapCardReference(card map[string]any) string {
	if card["hidden"] == true {
		return "instance:" + deckString(card["instanceId"])
	}
	return deckString(card["cardKey"])
}

func bootstrapStaticCard(card, bundle map[string]any, lang, zone string) map[string]any {
	ref := bootstrapCardReference(card)
	visibility := "public"
	if zone == "hand" || zone == "library" {
		visibility = "private"
	}
	print := deckString(bundle["scryfallId"])
	if print == "" {
		print = ref
	}
	version := deckString(bundle["cardVersion"])
	if version == "" {
		version = "legacy-snapshot-v1"
	}
	out := project(bundle, "scryfallId name imageUris cardFaces typeLine manaCost colorIdentity")
	out["cardRef"] = ref
	out["cardKey"] = ref
	out["printId"] = print
	out["cardVersion"] = version
	out["language"] = lang
	out["viewerVisibility"] = visibility
	for _, field := range []string{"power", "toughness", "loyalty", "defense"} {
		out["default"+strings.ToUpper(field[:1])+field[1:]] = analysisMap(bundle["baseStats"])[field]
	}
	out["hasRulings"] = analysisMap(bundle["layoutMetadata"])["hasRulings"] == true
	return out
}

func bootstrapCatalogKey(card map[string]any) string {
	parts := []string{}
	for _, key := range []string{"cardKey", "printId", "cardVersion", "language", "viewerVisibility"} {
		parts = append(parts, escapePath(deckString(card[key])))
	}
	return strings.Join(parts, "|")
}

func (s service) bootstrapV2(w http.ResponseWriter, r *http.Request) {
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
	id := strings.Split(r.URL.Path, "/")[2]
	eligible, err := s.recordActivity(ctx, r, c.ID)
	if err != nil || !eligible {
		s.nativeRouteFailure(w, r)
		return
	}
	snapshot, status, err := s.authorizedGameProjection(ctx, id, c.ID)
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
	var payload map[string]any
	if bootstrapV2Path(r) {
		payload, err = s.buildBootstrapV2(ctx, id, c.ID, snapshot, r)
	} else {
		var game map[string]any
		game, err = s.legacyGameView(ctx, id, c.ID, snapshot, r)
		if game != nil {
			payload = map[string]any{"game": game}
		}
	}
	if err != nil || payload == nil {
		s.nativeRouteFailure(w, r)
		return
	}
	access, err := gameAccess(ctx, s.db, id, c.ID)
	if err != nil || access["room_status"] == "archived" || access["member"] != snapshot["viewerMember"] || (access["member"] != true && access["owner_id"] != c.ID) {
		writeJSON(w, 403, map[string]string{"error": "Game access denied."})
		return
	}
	writeJSON(w, 200, payload)
}

func (s service) buildBootstrapV2(ctx context.Context, id, viewer string, snapshot map[string]any, r *http.Request) (map[string]any, error) {
	access, err := gameAccess(ctx, s.db, id, viewer)
	if err != nil {
		return nil, err
	}
	if access["room_status"] == "archived" || (access["member"] != true && access["owner_id"] != viewer) {
		return nil, nil
	}
	var lang string
	if err = s.db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, viewer).Scan(&lang); err != nil {
		return nil, err
	}
	if lang == "" {
		lang = "en"
	}
	// Catalog is selected by visible references only; never return a complete game catalog.
	refs := []string{}
	seen := map[string]bool{}
	for _, p := range analysisMap(snapshot["players"]) {
		player := analysisMap(p)
		if key := deckString(analysisPath(player, "mulligan", "scryCardKey")); key != "" && !seen[key] {
			refs = append(refs, key)
			seen[key] = true
		}
		for _, cards := range analysisMap(player["zones"]) {
			for _, raw := range analysisList(cards) {
				card := analysisMap(raw)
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
		}
	}
	catalog, ids, err := s.loadGameCatalog(ctx, id, refs, bracketInt(snapshot["version"]))
	if err != nil || catalog == nil {
		return nil, err
	}
	for _, raw := range analysisList(analysisPath(snapshot, "relations", "specialEntities")) {
		if sid := deckString(analysisPath(analysisMap(raw), "card", "scryfallId")); sid != "" {
			ids = append(ids, sid)
		}
	}
	localized, err := loadCardViewsFrom(ctx, s.db, ids, lang, true)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, raw := range append(r.URL.Query()["knownStaticCards"], r.URL.Query()["knownStaticCards[]"]...) {
		for _, key := range strings.Split(raw, ",") {
			known[strings.TrimSpace(key)] = true
		}
	}
	players, zones, instances, counts, staticCards := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	playerIDs := []string{}
	for id := range analysisMap(snapshot["players"]) {
		playerIDs = append(playerIDs, id)
	}
	sort.Strings(playerIDs)
	for _, playerID := range playerIDs {
		raw := analysisMap(snapshot["players"])[playerID]
		p := analysisMap(raw)
		player := project(p, "playerId life status isOnline handCount zoneCounts commanderDamage counters deckName colorIdentity backgroundName sleevesName mulligan revealedHandIndexes topLibraryRevealMarker topLibraryRevealedTo playTopLibraryRevealed")
		user, err := s.fullUser(ctx, s.db, playerID)
		if err != nil {
			return nil, err
		}
		player["user"] = user
		player["displayName"] = user["displayName"]
		zoneIDs := []string{}
		for _, zone := range []string{"hand", "library", "battlefield", "graveyard", "exile", "command"} {
			zid := playerID + ":" + zone
			zoneIDs = append(zoneIDs, zid)
			counts[zid] = analysisMap(p["zoneCounts"])[zone]
			ids := []string{}
			for _, raw := range analysisList(analysisMap(p["zones"])[zone]) {
				card := analysisMap(raw)
				iid := deckString(card["instanceId"])
				ref := bootstrapCardReference(card)
				if iid == "" || ref == "" {
					return nil, nil
				}
				ids = append(ids, iid)
				instance := project(card, "instanceId ownerId controllerId hidden faceDown tapped position rotation counters activeFaceIndex isToken isCommander tokenMeta faceRuntimeStats")
				instance["cardRef"] = ref
				instance["isTokenCopy"] = analysisPath(card, "tokenMeta", "isCopy") == true
				instance["zoneId"] = zid
				for _, key := range []string{"power", "toughness", "loyalty", "defense", "saga"} {
					instance[key] = analysisMap(card["mutableStats"])[key]
				}
				if card["hidden"] != true {
					b := catalog[ref]
					st := bootstrapStaticCard(card, b, lang, zone)
					if local := localized[deckString(b["scryfallId"])]; local != nil {
						st["imageUris"] = local["imageUris"]
						st["cardFaces"] = local["cardFaces"]
					}
					for _, k := range []string{"cardKey", "printId", "cardVersion", "language", "viewerVisibility"} {
						instance[k] = st[k]
					}
					if !known[bootstrapCatalogKey(st)] && staticCards[ref] == nil {
						staticCards[ref] = st
					}
				}
				instances[iid] = instance
			}
			zones[zid] = map[string]any{"zoneId": zid, "playerId": playerID, "name": zone, "instanceIds": ids}
		}
		if m := analysisMap(player["mulligan"]); m != nil {
			if key := deckString(m["scryCardKey"]); key != "" {
				b := catalog[key]
				scry := project(b, "scryfallId name imageUris cardFaces typeLine manaCost colorIdentity")
				scry["instanceId"] = m["scryCardInstanceId"]
				scry["ownerId"] = playerID
				scry["controllerId"] = playerID
				scry["zone"] = "library"
				scry["faceDown"] = false
				scry["tapped"] = false
				scry["rotation"] = 0
				scry["counters"] = map[string]int{}
				if local := localized[deckString(b["scryfallId"])]; local != nil {
					scry["imageUris"] = local["imageUris"]
					scry["cardFaces"] = local["cardFaces"]
				}
				m["scryCard"] = scry
				delete(m, "scryCardKey")
				delete(m, "scryCardInstanceId")
			}
		}
		player["zoneIds"] = zoneIDs
		players[playerID] = player
	}
	for _, raw := range analysisList(analysisPath(snapshot, "relations", "specialEntities")) {
		card := analysisMap(analysisPath(analysisMap(raw), "card"))
		if card == nil {
			continue
		}
		if local := localized[deckString(card["scryfallId"])]; local != nil {
			card["imageUris"] = local["imageUris"]
			card["cardFaces"] = local["cardFaces"]
		}
		delete(card, "lang")
		delete(card, "printedName")
	}
	control := rematchControl(access, map[string]any{"owner_id": access["owner_id"]})
	game := map[string]any{"id": id, "status": access["status"], "version": snapshot["version"], "viewerId": viewer, "ownerId": access["owner_id"], "gamePhase": snapshot["gamePhase"], "mulligan": snapshot["mulligan"], "disconnectVotes": snapshot["disconnectVotes"], "rematch": control["rematch"], "controlPlane": control}
	for _, k := range []string{"controlPlaneRevision", "winnerPlayerId", "finishedAt", "finishReason", "allDisconnectedSince", "nextLifecycleAt"} {
		game[k] = control[k]
	}
	chat, err := gameStreamPage(ctx, s.db, id, viewer, "chat", 50, "", "")
	if err != nil {
		return nil, err
	}
	logs, err := gameStreamPage(ctx, s.db, id, viewer, "log", 50, "", "")
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"game": game, "players": players, "zones": zones, "instances": instances, "zoneCounts": counts, "sharedCounters": snapshot["sharedCounters"], "relations": snapshot["relations"], "turn": snapshot["turn"], "staticCards": staticCards, "chat": chat["data"], "eventLog": logs["data"], "rulesVersion": "commanderzone-manual-v1", "cardCatalogVersion": "legacy-snapshot-v1"}
	for _, entry := range []struct {
		key  string
		rows any
	}{{"chatCursor", chat["data"]}, {"logCursor", logs["data"]}} {
		if rows, ok := entry.rows.([]map[string]any); ok && len(rows) > 0 {
			payload[entry.key] = rows[len(rows)-1]["id"]
		}
	}
	raw, _ := json.Marshal(payload)
	payload["payloadBytes"] = len(raw)
	return payload, nil
}

func (s service) loadGameCatalog(ctx context.Context, id string, refs []string, version int) (map[string]map[string]any, []string, error) {
	if len(refs) == 0 {
		return map[string]map[string]any{}, nil, nil
	}
	catalogRows, err := readObjects(ctx, s.db, `SELECT jsonb_build_object('key',k,'card',g.snapshot->'cardCatalog'->k) FROM game g CROSS JOIN unnest($2::text[]) AS refs(k) WHERE g.id=$1 AND g.snapshot->'cardCatalog'->k IS NOT NULL`, id, refs)
	if err != nil {
		return nil, nil, err
	}
	catalog := map[string]map[string]any{}
	ids := []string{}
	for _, row := range catalogRows {
		b := analysisMap(row["card"])
		catalog[deckString(row["key"])] = b
		if sid := deckString(b["scryfallId"]); sid != "" {
			ids = append(ids, sid)
		}
	}
	missing := []string{}
	for _, ref := range refs {
		if catalog[ref] == nil {
			missing = append(missing, ref)
		}
	}
	if len(missing) > 0 {
		generated, err := readObjects(ctx, s.db, `SELECT DISTINCT ON (k) jsonb_build_object('key',k,'card',e.payload->'staticCards'->k) FROM game_event e CROSS JOIN unnest($2::text[]) AS refs(k) WHERE e.game_id=$1 AND e.version<=$3 AND e.payload->'staticCards'->k IS NOT NULL ORDER BY k,e.version DESC`, id, missing, version)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range generated {
			st := analysisMap(row["card"])
			bundle := project(st, "scryfallId cardVersion name imageUris cardFaces typeLine manaCost colorIdentity")
			bundle["baseStats"] = map[string]any{"power": st["defaultPower"], "toughness": st["defaultToughness"], "loyalty": st["defaultLoyalty"], "defense": st["defaultDefense"]}
			bundle["layoutMetadata"] = map[string]any{"hasRulings": st["hasRulings"]}
			catalog[deckString(row["key"])] = bundle
			if sid := deckString(bundle["scryfallId"]); sid != "" {
				ids = append(ids, sid)
			}
		}
		for _, ref := range missing {
			if catalog[ref] == nil && strings.HasPrefix(ref, "token-copy:") {
				catalog[ref] = map[string]any{"name": "Token Copy", "cardVersion": "runtime-identity-v1", "cardFaces": []any{}, "colorIdentity": []any{}}
			}
		}
	}
	if len(catalog) != len(refs) {
		return nil, nil, nil
	}

	return catalog, ids, nil
}

func (s service) legacyGameView(ctx context.Context, id, viewer string, projection map[string]any, r *http.Request) (map[string]any, error) {
	snapshot, err := s.legacyCommandSnapshot(ctx, id, viewer, projection, r)
	if err != nil || snapshot == nil {
		return nil, err
	}
	game := project(snapshot, "status controlPlaneRevision winnerPlayerId finishedAt finishReason allDisconnectedSince nextLifecycleAt createdAt updatedAt")
	access, err := gameAccess(ctx, s.db, id, viewer)
	if err != nil {
		return nil, err
	}
	if access["room_status"] == "archived" || access["member"] != projection["viewerMember"] || (access["member"] != true && access["owner_id"] != viewer) {
		return nil, nil
	}
	game["id"] = id
	game["snapshot"] = snapshot
	game["controlPlane"] = rematchControl(access, map[string]any{"owner_id": access["owner_id"]})
	return game, nil
}
