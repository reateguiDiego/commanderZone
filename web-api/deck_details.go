package main

import (
	"context"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
)

func deckDetailPath(path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return len(p) >= 2 && p[0] == "decks" && (len(p) == 2 && cursorID.MatchString(p[1]) || len(p) == 3 && (p[1] == "by-slug" || cursorID.MatchString(p[1]) && member(p[2], "sections|tokens")) || len(p) == 4 && cursorID.MatchString(p[1]) && p[2] == "tokens" && p[3] == "editor")
}

func (s service) localizedDeckCards(ctx context.Context, rows []map[string]any, lang string) (map[string]map[string]any, error) {
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, row["scryfall_id"].(string))
	}
	localized, err := s.loadCardViews(ctx, ids, lang, true)
	if err != nil {
		return nil, err
	}
	canonical := localized
	if lang != "en" {
		canonical, err = s.loadCardViews(ctx, ids, "en", true)
		if err != nil {
			return nil, err
		}
	}
	for _, row := range rows {
		id := row["scryfall_id"].(string)
		card := localized[id]
		if card == nil {
			card = cardView(row)
			localized[id] = card
		}

		card["commanderLegal"] = row["commander_legal"]
		card["legalities"] = phpArray(row["legalities"])
		if english := canonical[id]; english != nil {
			card["typeLine"] = english["typeLine"]
			faces, _ := card["cardFaces"].([]any)
			ef, _ := english["cardFaces"].([]any)
			for i, face := range faces {
				if i < len(ef) {
					face.(map[string]any)["typeLine"] = ef[i].(map[string]any)["typeLine"]
				}
			}
		}
	}
	return localized, nil
}

func (s service) deckDetail(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) bool {
	p := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	field, value := "id", p[1]
	if p[1] == "by-slug" {
		field, value = "slug", p[2]
	}
	deck, err := readObject(ctx, s.db, `SELECT to_jsonb(d) FROM deck d WHERE owner_id=$1 AND `+field+`=$2`, owner, value)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Deck not found."})
		return true
	}
	if err != nil {
		return false
	}
	id := deck["id"].(string)
	var lang string
	if err = s.db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, owner).Scan(&lang); err != nil {
		return false
	}
	if len(p) == 4 {
		return s.deckEditorTokens(ctx, w, id, lang)
	}
	if len(p) == 3 && p[2] == "tokens" && field == "id" {
		data, unresolved, err := s.deckTokens(ctx, id, lang)
		if err != nil {
			return false
		}
		writeJSON(w, 200, map[string]any{"deckId": id, "data": data, "unresolved": unresolved})
		return true
	}
	out, err := s.buildDeckPayload(ctx, s.db, deck, lang)
	if err != nil {
		return false
	}
	if len(p) == 3 && field == "id" {
		data, _, err := s.deckTokens(ctx, id, lang)
		if err != nil {
			return false
		}
		sections, counts := deckSections(out["cards"].([]any))
		sections["tokens"] = data
		counts["tokens"] = len(data)
		writeJSON(w, 200, map[string]any{"deckId": id, "sections": sections, "counts": counts})
		return true
	}
	writeJSON(w, 200, map[string]any{"deck": out})
	return true
}
func (s service) buildDeckPayload(ctx context.Context, q queryer, deck map[string]any, lang string) (map[string]any, error) {
	id := deck["id"].(string)
	// Read the active revision and composition in the same statement so an
	// activation cannot pair an old composition with a new revision.
	current, err := readObject(ctx, q, `SELECT to_jsonb(d) || jsonb_build_object(
		'_version_revision',v.revision, '_lines',coalesce((
			SELECT jsonb_agg(jsonb_build_object('id',dc.id,'quantity',dc.quantity,'section',dc.section,'card',to_jsonb(c)) ORDER BY dc.id)
			FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id
		),'[]'::jsonb))
		FROM deck d LEFT JOIN deck_versions v ON v.id=d.active_version_id WHERE d.id=$1`, id)
	if err != nil {
		return nil, err
	}
	deck = current
	lines := make([]map[string]any, 0)
	for _, line := range current["_lines"].([]any) {
		lines = append(lines, line.(map[string]any))
	}
	rows := []map[string]any{}
	for _, line := range lines {
		rows = append(rows, line["card"].(map[string]any))
	}
	cards, err := s.localizedDeckCards(ctx, rows, lang)
	if err != nil {
		return nil, err
	}
	all := []any{}
	for _, line := range lines {
		card := line["card"].(map[string]any)
		line["card"] = cards[card["scryfall_id"].(string)]
		all = append(all, line)
	}
	sections, _ := deckSections(all)
	out := project(deck, "id name format is_valid:valid visibility slug public_slug:publicSlug creator_user_id:creatorUserId likes copies background_name:backgroundName sleeves_name:sleevesName folder_id:folderId active_version_id:activeVersionId")
	out["activeVersionRevision"] = current["_version_revision"]
	out["canonicalPath"] = nil
	if slug, ok := deck["public_slug"].(string); ok {
		out["canonicalPath"] = "/community/decks/" + slug + "/"
	}
	out["cards"] = all
	commanders := []any{}
	sortDeckLines(sections["commander"])
	for _, line := range sections["commander"] {
		commanders = append(commanders, line.(map[string]any)["card"])
	}
	out["commanders"] = commanders
	return out, nil
}

func deckSections(all []any) (map[string][]any, map[string]int) {
	sections := map[string][]any{"commander": {}, "main": {}, "sideboard": {}, "maybeboard": {}, "tokens": {}}
	counts := map[string]int{"commander": 0, "main": 0, "sideboard": 0, "maybeboard": 0, "tokens": 0, "playableTotal": 0}
	for _, v := range all {
		line := v.(map[string]any)
		section := line["section"].(string)
		sections[section] = append(sections[section], line)
		n := int(line["quantity"].(float64))
		counts[section] += n
		if section == "main" || section == "commander" {
			counts["playableTotal"] += n
		}
	}
	return sections, counts
}
