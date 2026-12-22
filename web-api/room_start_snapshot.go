package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

// orderedGamePlayers preserves turn order in the persisted JSON object.
type orderedGamePlayers struct {
	ids    []string
	values map[string]any
}

func (p orderedGamePlayers) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, id := range p.ids {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(id)
		value, err := json.Marshal(p.values[id])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}
func gamePrintedStat(v any) any {
	if v == nil || deckString(v) == "" {
		return nil
	}
	s := deckString(v)
	if n, e := strconv.ParseFloat(s, 64); e == nil {
		return int(n)
	}
	return s
}
func gameStat(v any) any {
	if s, ok := v.(string); ok && strings.ContainsAny(strings.ToLower(s), "x*") {
		return 0
	}
	return v
}
func gameColors(v any) []string {
	out := []string{}
	for _, color := range []string{"W", "U", "B", "R", "G"} {
		if analysisHas(v, color) {
			out = append(out, color)
		}
	}
	return out
}
func gameInitialStat(c map[string]any, key string) any {
	if v := gamePrintedStat(analysisPath(c, "face_stats", "root", key)); v != nil {
		return v
	}
	for _, f := range analysisList(analysisPath(c, "face_stats", "faces")) {
		if v := gamePrintedStat(analysisMap(f)[key]); v != nil {
			return v
		}
	}
	if key == "loyalty" {
		if v := gamePrintedStat(c[key]); v != nil {
			return v
		}
	}
	for _, f := range analysisList(c["card_faces"]) {
		if v := gamePrintedStat(analysisMap(f)[key]); v != nil {
			return v
		}
	}
	return nil
}
func gameCardBundle(c map[string]any) (map[string]any, map[string]any) {
	view := cardView(c)
	base := map[string]any{"power": gamePrintedStat(c["power"]), "toughness": gamePrintedStat(c["toughness"]), "loyalty": gameInitialStat(c, "loyalty"), "defense": gameInitialStat(c, "defense")}
	mutable := map[string]any{"saga": nil}
	for k, v := range base {
		mutable[k] = gameStat(v)
	}
	bundle := map[string]any{"scryfallId": c["scryfall_id"], "name": c["name"], "typeLine": c["type_line"], "manaCost": c["mana_cost"], "oracleText": c["oracle_text"], "imageUris": phpArray(c["image_uris"]), "cardFaces": view["cardFaces"], "colorIdentity": gameColors(c["color_identity"]), "baseStats": base, "layoutMetadata": map[string]any{"layout": nil, "hasRulings": c["has_rulings"] == true}}
	// PHP re-compacts the persisted initial catalog when recovering a snapshot.
	// Preserve its exact field ordering and escaping for card-version identity.
	fields := strings.Fields("scryfallId name typeLine manaCost oracleText imageUris cardFaces colorIdentity baseStats layoutMetadata")
	ordered := orderedGamePlayers{ids: fields, values: map[string]any{}}
	for _, key := range fields {
		ordered.values[key] = bundle[key]
	}
	ordered.values["baseStats"] = orderedGamePlayers{ids: strings.Fields("power toughness loyalty defense"), values: base}
	ordered.values["layoutMetadata"] = orderedGamePlayers{ids: strings.Fields("layout hasRulings"), values: analysisMap(bundle["layoutMetadata"])}
	faceValues := []any{}
	for _, v := range analysisList(bundle["cardFaces"]) {
		faceValues = append(faceValues, orderedGamePlayers{ids: strings.Fields("name manaCost typeLine oracleText power toughness loyalty defense handModifier lifeModifier colors imageUris"), values: analysisMap(v)})
	}
	ordered.values["cardFaces"] = faceValues
	encoded, _ := phpGameJSON(ordered)
	digest := sha256.Sum256([]byte(encoded))
	version := hex.EncodeToString(digest[:])[:16]
	bundle["cardVersion"] = version
	bundle["cardKey"] = "scryfall:" + deckString(c["scryfall_id"]) + ":" + version
	faces := []any{}
	if list := analysisList(view["cardFaces"]); len(list) >= 2 {
		for _, v := range list {
			f := analysisMap(v)
			stats := map[string]any{"saga": nil}
			for _, key := range []string{"power", "toughness", "loyalty", "defense"} {
				printed := gamePrintedStat(f[key])
				stats[key] = gameStat(printed)
				stats["default"+strings.ToUpper(key[:1])+key[1:]] = printed
			}
			if strings.Contains(strings.ToLower(deckString(f["typeLine"])), "saga") {
				stats["saga"] = 1
			}
			faces = append(faces, stats)
		}
	}
	return bundle, map[string]any{"mutableStats": mutable, "faceRuntimeStats": faces}
}
func initialMulligan(rule string) map[string]any {
	draw, bottom, order := 7, 0, "NONE"
	if rule == "LONDON" {
		order = "PLAYER_CHOSEN_ORDER"
	}
	if rule == "GENEROUS" {
		draw, bottom, order = 10, 3, "RANDOM_SERVER_SIDE"
	}
	return map[string]any{"rule": rule, "mulligansTaken": 0, "effectiveMulligans": 0, "drawCount": draw, "bottomSelectionCount": bottom, "finalHandSize": 7, "needsBottomSelection": bottom > 0, "bottomOrderMode": order, "needsScryAfterKeep": false, "canTakeAnotherMulligan": true, "status": "DECIDING", "ready": false, "scryCardInstanceId": nil}
}
func (s service) initialGameSnapshot(ctx context.Context, q queryer, room map[string]any, players []map[string]any, gameID string) (map[string]any, error) {
	sort.SliceStable(players, func(i, j int) bool {
		a, b := roomPlayerRolls(players[i]), roomPlayerRolls(players[j])
		for k := 0; k < min(len(a), len(b)); k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return len(a) > len(b)
	})
	data := orderedGamePlayers{ids: []string{}, values: map[string]any{}}
	catalog, instances, zones, loc := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	rule := deckString(room["mulligan_rule"])
	fallback := 0
	for _, p := range players {
		id, deckID := deckString(p["user_id"]), deckString(p["deck_id"])
		data.ids = append(data.ids, id)
		u, err := s.fullUser(ctx, q, id)
		if err != nil {
			return nil, err
		}
		deck, err := readObject(ctx, q, `SELECT to_jsonb(d) FROM deck d WHERE id=$1`, deckID)
		if err != nil {
			return nil, err
		}
		cards, err := readObjects(ctx, q, `SELECT jsonb_build_object('card',to_jsonb(c),'quantity',dc.quantity,'section',dc.section) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section IN ('main','commander') ORDER BY dc.id`, deckID)
		if err != nil {
			return nil, err
		}
		library, command := []string{}, []string{}
		identity := []string{}
		for _, row := range cards {
			c := analysisMap(row["card"])
			bundle, runtime := gameCardBundle(c)
			key := deckString(bundle["cardKey"])
			catalog[key] = bundle
			commander := row["section"] == "commander"
			quantity := bracketInt(row["quantity"])
			if commander {
				quantity = 1
				identity = append(identity, analysisStrings(c["color_identity"])...)
			}
			for i := 0; i < quantity; i++ {
				instance, err := deckUUID()
				if err != nil {
					return nil, err
				}
				v := map[string]any{"instanceId": instance, "cardKey": key, "ownerId": id, "controllerId": id, "zone": "library", "isCommander": commander, "isToken": false, "tokenMeta": nil, "tapped": false, "rotation": 0, "counters": []any{}, "mutableStats": runtime["mutableStats"], "faceRuntimeStats": runtime["faceRuntimeStats"], "faceDown": false, "activeFace": 0, "visibleTo": []any{}, "visibleToMask": 0, "position": map[string]int{"x": 0, "y": 0}}
				instances[instance] = v
				if commander {
					command = append(command, instance)
				} else {
					library = append(library, instance)
				}
			}
		}
		for i := len(library) - 1; i > 0; i-- {
			j, e := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
			if e != nil {
				return nil, e
			}
			k := int(j.Int64())
			library[i], library[k] = library[k], library[i]
		}
		mulligan := initialMulligan(rule)
		draw := min(len(library), bracketInt(mulligan["drawCount"]))
		hand := append([]string{}, library[:draw]...)
		library = append([]string{}, library[draw:]...)
		pz := map[string][]string{"library": library, "hand": hand, "command": command, "battlefield": {}, "graveyard": {}, "exile": {}}
		zones[id] = pz
		for zone, ids := range pz {
			for index, instance := range ids {
				analysisMap(instances[instance])["zone"] = zone
				loc[instance] = map[string]any{"playerId": id, "zone": zone, "index": index}
			}
		}
		background := deckString(deck["background_name"])
		if !deckBackground.MatchString(background) && !deckCombination.MatchString(background) {
			background = []string{"free_1", "free_2", "free_3", "free_4", "free_5", "free_0"}[fallback%6]
			fallback++
		}
		sleeves := deckString(deck["sleeves_name"])
		if sleeves == "" {
			sleeves = "facedown_card"
		}
		data.values[id] = map[string]any{"user": u, "status": "active", "concededAt": nil, "deckName": deck["name"], "colorIdentity": gameColors(identity), "backgroundName": background, "sleevesName": sleeves, "life": room["starting_life"], "libraryOrientation": "top_first", "libraryVisibilityEpoch": 1, "commanderDamage": map[string]any{}, "counters": []any{}, "mulligan": mulligan}
	}
	for _, target := range data.ids {
		damage := map[string]any{}
		for _, source := range data.ids {
			if source == target {
				continue
			}
			for _, id := range zones[source].(map[string][]string)["command"] {
				damage[id] = 0
			}
		}
		analysisMap(data.values[target])["commanderDamage"] = damage
	}
	var duration any
	if room["timer_mode"] != "none" {
		duration = room["timer_duration_seconds"]
	}
	now := atom(time.Now())
	empty := []any{}
	indexes := map[string]any{}
	for _, key := range strings.Fields("attachmentsByEquipment attachmentsByTarget battlefieldStacksByTop battlefieldStacksByCard arrowsBySource arrowsByTarget") {
		indexes[key] = empty
	}
	if len(data.ids) == 0 {
		return nil, fmt.Errorf("no game players")
	}
	return map[string]any{"runtimeFormat": "compact-v2", "gameId": gameID, "version": 1, "status": "active", "players": data, "turn": map[string]any{"activePlayerId": data.ids[0], "phase": "untap", "number": 1}, "instances": instances, "zones": zones, "loc": loc, "visibility": map[string]any{"strategy": "legacy_revealed_to", "ready": false, "byViewer": empty}, "relations": map[string]any{"attachments": empty, "battlefieldStacks": empty, "arrows": empty, "helpers": empty, "indexes": indexes}, "stack": empty, "cardCatalog": catalog, "ownerId": room["owner_id"], "gamePhase": "MULLIGAN", "mulligan": map[string]any{"rule": rule, "firstMulliganFree": room["first_mulligan_free"]}, "disconnectVotes": empty, "timer": map[string]any{"mode": room["timer_mode"], "durationSeconds": duration, "remainingSeconds": duration, "status": "idle"}, "createdAt": now, "updatedAt": now}, nil
}
