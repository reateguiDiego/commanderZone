package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func cardStrategyPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 3 && parts[0] == "cards" && parts[1] != "" && parts[2] == "strategy"
}

func cardDetailPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 || parts[0] != "cards" {
		return false
	}
	switch parts[1] {
	case "search", "languages", "resolve":
		return false
	}
	return true
}
func cardReadPath(path string) bool {
	return catalogMetadataPath(path) || cardDetailPath(path) || cardStrategyPath(path) || cardVersionPath(path) || path == "/cards/search" || cardImagePath(path)
}

func cardStrategySignals(value any) []string {
	roles := map[string]bool{}
	switch values := value.(type) {
	case []any:
		for _, role := range values {
			if name, ok := role.(string); ok {
				roles[name] = true
			}
		}
	case []string:
		for _, role := range values {
			roles[role] = true
		}
	}
	contains := func(names string) bool {
		for _, name := range strings.Fields(names) {
			if roles[name] {
				return true
			}
		}
		return false
	}
	signals := []string{}
	if contains("ramp fast_mana burst_mana ritual mana_fixing land_ramp") {
		signals = append(signals, "ramp")
	}
	if contains("draw card_selection tutor") {
		signals = append(signals, "draw")
	}
	if contains("spot_removal creature_removal artifact_removal enchantment_removal counterspell graveyard_hate protection board_wipe") {
		signals = append(signals, "interaction")
	}
	if contains("combo_piece payoff enabler token_maker") {
		signals = append(signals, "combos")
	}
	return signals
}

func (s service) cardStrategy(ctx context.Context, w http.ResponseWriter, id string) bool {
	row, err := readObject(ctx, s.db, `SELECT jsonb_build_object('gameChanger',c.is_game_changer,'roles',coalesce(p.roles,'[]'::jsonb)) FROM card c LEFT JOIN card_analysis_profile p ON p.oracle_id=c.oracle_id WHERE c.scryfall_id=$1`, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Card not found."})
			return true
		}
		return false
	}
	writeJSON(w, http.StatusOK, map[string]any{"strategy": map[string]any{
		"gameChanger": row["gameChanger"] == true,
		"signals":     cardStrategySignals(row["roles"]),
	}})
	return true
}

// Match the existing localization priority: exact print, legacy exact,
// normalized-name print, legacy normalized-name, then English fallback.
const localizedCardsSQL = `WITH sources AS (SELECT * FROM card WHERE scryfall_id=ANY($1::varchar[])), pairs AS (
 SELECT c.scryfall_id AS source_id, c.set_code,c.collector_number,c.normalized_name,requested.lang FROM sources c CROSS JOIN unnest(CASE WHEN $2::varchar='en' THEN ARRAY['en'::varchar] ELSE ARRAY[$2::varchar,'en'::varchar] END) AS requested(lang)
), matches AS (
 SELECT p.source_id,p.lang,COALESCE(ep.payload,el.payload,np.payload,nl.payload) AS payload FROM pairs p
 LEFT JOIN LATERAL (SELECT to_jsonb(l)||jsonb_build_object('scryfall_id',t.scryfall_id) AS payload FROM card_print source JOIN card_print t ON t.set_code=source.set_code AND t.collector_number=source.collector_number JOIN card_print_locale l ON l.print_scryfall_id=t.scryfall_id AND l.lang=p.lang WHERE source.scryfall_id=p.source_id ORDER BY (t.scryfall_id<>p.source_id),lower(coalesce(l.image_status,'')) IN ('missing','placeholder'),t.scryfall_id LIMIT 1) ep ON true
 LEFT JOIN LATERAL (SELECT to_jsonb(c) AS payload FROM card c WHERE ep.payload IS NULL AND c.set_code=p.set_code AND c.collector_number=p.collector_number AND c.lang=p.lang ORDER BY (c.scryfall_id<>p.source_id),lower(coalesce(c.image_status,'')) IN ('missing','placeholder'),c.scryfall_id LIMIT 1) el ON true
 LEFT JOIN LATERAL (SELECT to_jsonb(l)||jsonb_build_object('scryfall_id',t.scryfall_id) AS payload FROM card_print source JOIN card_print t ON t.normalized_name=source.normalized_name JOIN card_print_locale l ON l.print_scryfall_id=t.scryfall_id AND l.lang=p.lang WHERE ep.payload IS NULL AND el.payload IS NULL AND source.scryfall_id=p.source_id ORDER BY lower(coalesce(l.image_status,'')) IN ('missing','placeholder'),t.set_code,t.collector_number,t.scryfall_id LIMIT 1) np ON true
 LEFT JOIN LATERAL (SELECT to_jsonb(c) AS payload FROM card c WHERE ep.payload IS NULL AND el.payload IS NULL AND np.payload IS NULL AND c.normalized_name=p.normalized_name AND c.lang=p.lang ORDER BY lower(coalesce(c.image_status,'')) IN ('missing','placeholder'),c.set_code,c.collector_number LIMIT 1) nl ON true
), selected AS (SELECT DISTINCT ON (source_id) source_id,payload FROM matches WHERE payload IS NOT NULL AND lower(coalesce(payload->>'image_status','')) NOT IN ('missing','placeholder') ORDER BY source_id,(lang<>$2::varchar))
 SELECT jsonb_build_object('source',to_jsonb(c),'localized',COALESCE(s.payload,CASE WHEN p.scryfall_id IS NOT NULL THEN jsonb_build_object('scryfall_id',p.scryfall_id,'name',p.default_name,'printed_name',NULL,'lang',coalesce(p.default_lang,'en'),'image_uris',p.default_image_uris,'card_faces',p.default_card_faces,'type_line',p.default_type_line,'mana_cost',p.default_mana_cost,'oracle_text',p.default_oracle_text) ELSE to_jsonb(c) END)) FROM sources c LEFT JOIN selected s ON s.source_id=c.scryfall_id LEFT JOIN card_print p ON p.scryfall_id=c.scryfall_id`

func trimmedScalar(v any) any {
	if x, ok := scalar(v).(string); ok {
		if x = strings.TrimSpace(x); x != "" {
			return x
		}
	}
	return nil
}
func localizationView(row map[string]any) map[string]any { return localizationPayload(row, true) }

func localizationPayload(row map[string]any, preferPrintedName bool) map[string]any {
	v := project(row, "scryfall_id:scryfallId name printed_name:printedName lang image_uris:imageUris type_line:typeLine mana_cost:manaCost oracle_text:oracleText")
	for _, k := range strings.Fields("scryfallId name printedName lang typeLine manaCost oracleText") {
		v[k] = trimmedScalar(v[k])
	}
	v["imageUris"] = phpArray(v["imageUris"])
	faces := []any{}
	if list, ok := row["card_faces"].([]any); ok {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			f := map[string]any{}
			for _, p := range strings.Fields("name mana_cost:manaCost type_line:typeLine oracle_text:oracleText power toughness loyalty defense hand_modifier:handModifier life_modifier:lifeModifier") {
				k := strings.SplitN(p, ":", 2)
				dst := k[0]
				if len(k) == 2 {
					dst = k[1]
				}
				x := m[dst]
				if x == nil {
					x = m[k[0]]
				}
				f[dst] = trimmedScalar(x)
			}
			if preferPrintedName {
				if name := localizedFaceName(m); name != "" {
					f["name"] = name
				}
			}
			f["colors"] = phpArray(m["colors"])
			images := m["imageUris"]
			if images == nil {
				images = m["image_uris"]
			}
			f["imageUris"] = phpArray(images)
			faces = append(faces, f)
		}
	}
	v["cardFaces"] = faces
	if preferPrintedName {
		if name := localizedPrintedName(row); name != "" {
			v["printedName"], v["name"] = name, name
		}
	}
	return v
}
func (s service) cardDetails(ctx context.Context, w http.ResponseWriter, r *http.Request) bool {
	lang := ""
	if r.URL.Query().Has("lang") {
		lang = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return true
		}
	}
	bulk := r.URL.Path == "/cards/bulk"
	ids := []string{strings.TrimPrefix(r.URL.Path, "/cards/")}
	if bulk {
		ids = []string{}
		seen := map[string]bool{}
		for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
			id = strings.TrimSpace(id)
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 || len(ids) > 100 {
			writeJSON(w, 400, map[string]string{"error": "ids must contain between 1 and 100 card ids."})
			return true
		}
	}
	out, err := s.loadCardViews(ctx, ids, lang, bulk)
	if err != nil {
		return false
	}
	if !bulk {
		if card, ok := out[ids[0]]; ok {
			writeJSON(w, 200, map[string]any{"card": card})
		} else {
			writeJSON(w, 404, map[string]string{"error": "Card not found."})
		}
		return true
	}
	cards := []any{}
	for _, id := range ids {
		if v, ok := out[id]; ok {
			cards = append(cards, v)
		}
	}
	writeJSON(w, 200, map[string]any{"cards": cards})
	return true
}
func (s service) catalogRead(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) bool {
	if cardStrategyPath(r.URL.Path) {
		cardID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/cards/"), "/")
		cardID = strings.TrimSuffix(cardID, "/strategy")
		return s.cardStrategy(ctx, w, cardID)
	}
	if cardImagePath(r.URL.Path) {
		return s.cardImage(ctx, w, r)
	}
	if r.URL.Path == "/cards/search" {
		return s.searchCards(ctx, w, r)
	}
	if catalogMetadataPath(r.URL.Path) {
		return s.catalogMetadata(ctx, w, r, id)
	}
	if cardVersionPath(r.URL.Path) {
		return s.cardVersions(ctx, w, r)
	}
	return s.cardDetails(ctx, w, r)
}

func (s service) loadCardViews(ctx context.Context, ids []string, lang string, preserveIdentity bool) (map[string]map[string]any, error) {
	if len(ids) == 0 || s.cardViews == nil {
		return loadCardViewsFrom(ctx, s.db, ids, lang, preserveIdentity)
	}
	var revision int64
	if err := s.db.QueryRow(ctx, "SELECT revision FROM card_view_revision WHERE id=1").Scan(&revision); err != nil {
		return nil, err
	}
	return s.cardViews.load(ctx, revision, ids, lang, preserveIdentity, func(work context.Context, missing []string, language string, preserve bool) (map[string]map[string]any, error) {
		return loadCardViewsFrom(work, s.db, missing, language, preserve)
	})
}

func loadCardViewsFrom(ctx context.Context, q queryer, ids []string, lang string, preserveIdentity bool) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	ids = uniqueCardViewIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	if lang == "" {
		rows, err := readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE scryfall_id=ANY($1::varchar[])`, ids)
		if err != nil {
			log.Printf("card details query: %v", err)
			return nil, err
		}
		for _, row := range rows {
			out[row["scryfall_id"].(string)] = cardView(row)
		}
	} else {
		rows, err := readObjects(ctx, q, localizedCardsSQL, ids, lang)
		if err != nil {
			log.Printf("card details query: %v", err)
			return nil, err
		}
		for _, row := range rows {
			source := row["source"].(map[string]any)
			localized := row["localized"].(map[string]any)
			id := source["scryfall_id"].(string)
			card := cardView(source)
			view := localizationView(localized)
			if !preserveIdentity {
				if target, ok := view["scryfallId"].(string); ok {
					if target != id {
						targetRow, err := readObject(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE scryfall_id=$1`, target)
						if err == nil {
							card = cardView(targetRow)
						}
						card["scryfallId"] = target
					}
				}
			}
			if name, ok := view["printedName"].(string); ok {
				card["name"] = name
			} else if name, ok := view["name"].(string); ok {
				card["name"] = name
			}
			for _, k := range strings.Fields("imageUris cardFaces typeLine manaCost oracleText") {
				card[k] = view[k]
			}
			card["printedName"] = view["printedName"]
			for _, k := range []string{"lang"} {
				if view[k] != nil {
					card[k] = view[k]
				}
			}
			out[id] = card
		}
	}
	return out, nil
}
