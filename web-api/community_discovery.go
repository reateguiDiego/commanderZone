package main

import (
	"context"
	"hash/crc32"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const communityPreviewMessage = "Próximamente: estadísticas basadas en partidas reales de CommanderZone."

func communityDiscoveryPath(path string) bool {
	if path == "/community/top-commanders" || path == "/community/top-cards" {
		return true
	}
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) == 3 && p[0] == "community" && (p[1] == "cards" || p[1] == "commanders")
}

func communityCardPredicate(commanders bool) string {
	if commanders {
		return commanderCandidateSQL
	}
	return "c.commander_legal=true"
}

func communityPreviewFilter(q url.Values, commanders bool) (searchFilter, bool) {
	f := searchFilter{}
	f.add(communityCardPredicate(commanders))
	if kind := strings.ToLower(strings.TrimSpace(q.Get("type"))); kind != "" {
		if !member(kind, "artifact|battle|creature|enchantment|instant|land|planeswalker|sorcery") {
			return f, false
		}
		p := f.bind("%" + kind + "%")
		f.add("(lower(coalesce(c.type_line,'')) LIKE " + p + " OR lower(coalesce(c.card_faces::text,'')) LIKE " + p + ")")
	}
	colors, valid := communityColors(q.Get("colors"))
	if !valid {
		return f, false
	}
	for _, color := range colors {
		if color == "C" {
			f.add("jsonb_array_length(coalesce(c.colors::jsonb,'[]'))=0")
		} else {
			f.add("jsonb_exists(coalesce(c.colors::jsonb,'[]')," + f.bind(color) + ")")
		}
	}
	return f, true
}

func communityType(card map[string]any) string {
	if kind := strings.TrimSpace(deckString(card["typeLine"])); kind != "" {
		return kind
	}
	for _, face := range analysisList(card["cardFaces"]) {
		f := analysisMap(face)
		if kind := strings.TrimSpace(deckString(f["typeLine"])); kind != "" {
			return kind
		}
		if kind := strings.TrimSpace(deckString(f["type_line"])); kind != "" {
			return kind
		}
	}
	return ""
}

func communityTypeIcon(card map[string]any) any {
	kind := strings.ToLower(communityType(card))
	if kind == "" {
		return nil
	}
	for _, icon := range []string{"battle", "creature", "artifact", "enchantment", "instant", "land", "planeswalker", "sorcery"} {
		if strings.Contains(kind, icon) {
			return icon
		}
	}
	return "multiple"
}

var communitySlugCharacters = regexp.MustCompile("[^a-z0-9]")

func communityCardSlug(name, id string) string {
	suffix := communitySlugCharacters.ReplaceAllString(strings.ToLower(id), "")
	if suffix == "" {
		return ""
	}
	if len(suffix) > 8 {
		suffix = suffix[len(suffix)-8:]
	}
	part := deckSlugPart(name, 140)
	if part == "deck" && deckSlugSeparators.ReplaceAllString(foldSearch(name), "") == "" {
		part = "card"
	}
	return part + "-" + suffix
}

func communityPreviewSource(row map[string]any) map[string]any {
	return map[string]any{"id": row["id"], "scryfallId": row["scryfall_id"], "name": row["name"], "printedName": row["printed_name"], "typeLine": row["type_line"], "layout": row["layout"], "colors": phpArray(row["colors"]), "imageUris": phpArray(row["image_uris"]), "cardFaces": phpArray(row["card_faces"])}
}

// PHP uses raw face payloads when localization is omitted, and the localized
// face projection when language is specified. Preserve both shapes.
func communityPreviewItems(ctx context.Context, q queryer, rows []map[string]any, lang string) ([]map[string]any, error) {
	items := []map[string]any{}
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, deckString(row["scryfall_id"]))
	}
	localized := map[string]map[string]any{}
	if lang != "" && len(ids) > 0 {
		matches, err := readObjects(ctx, q, localizedCardsSQL, ids, lang)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			source := analysisMap(match["source"])
			localized[deckString(source["scryfall_id"])] = localizationView(analysisMap(match["localized"]))
		}
	}
	for _, row := range rows {
		source := communityPreviewSource(row)
		card := communityPreviewSource(row)
		id := deckString(card["scryfallId"])
		if view := localized[id]; view != nil {
			for _, key := range []string{"imageUris", "cardFaces", "typeLine", "name"} {
				card[key] = view[key]
			}
			if view["printedName"] != nil {
				card["printedName"] = view["printedName"]
			}
		}
		name := strings.TrimSpace(deckString(card["printedName"]))
		if name == "" {
			name = strings.TrimSpace(deckString(card["name"]))
		}
		slug := communityCardSlug(name, id)
		played := 500 + int(crc32.ChecksumIEEE([]byte(id))%2501)
		if row["public_deck_count"] != nil {
			played = max(0, bracketInt(row["public_deck_count"]))
		}
		updated := date(row["latest_deck_updated_at"])
		if updated == nil {
			updated = ""
		}
		kind := any(communityType(card))
		if kind == "" {
			kind = nil
		}
		items = append(items, map[string]any{"id": card["id"], "scryfallId": id, "name": name, "cropImage": communityCrop(card), "imageUris": card["imageUris"], "cardFaces": card["cardFaces"], "colors": source["colors"], "cardType": kind, "layout": source["layout"], "cardTypeIcon": communityTypeIcon(source), "timesPlayed": played, "updatedAt": updated, "slug": slug, "canonicalPath": "/community/cards/" + slug + "/"})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a["timesPlayed"] != b["timesPlayed"] {
			return bracketInt(a["timesPlayed"]) > bracketInt(b["timesPlayed"])
		}
		if a["name"] != b["name"] {
			return deckString(a["name"]) < deckString(b["name"])
		}
		return deckString(a["scryfallId"]) < deckString(b["scryfallId"])
	})
	return items, nil
}

const communityPreviewColumns = "c.id,c.scryfall_id,c.name,c.printed_name,c.colors,c.image_uris,c.card_faces,c.type_line,c.layout"

func communityRandomPreviewSQL(where string, limitParameter int) string {
	return "WITH selected AS MATERIALIZED(SELECT c.id,random() AS position FROM card c WHERE " + where + " ORDER BY position LIMIT $" + strconv.Itoa(limitParameter) + ") SELECT to_jsonb(p) FROM (SELECT " + communityPreviewColumns + " FROM selected JOIN card c ON c.id=selected.id ORDER BY selected.position) p"
}
func communityRandomPreviews(ctx context.Context, q queryer, where string, args []any, limit int, lang string) ([]map[string]any, error) {
	params := append(append([]any{}, args...), limit)
	rows, err := readObjects(ctx, q, communityRandomPreviewSQL(where, len(params)), params...)
	if err != nil {
		return nil, err
	}
	return communityPreviewItems(ctx, q, rows, lang)
}

func (s service) communityTopPreview(ctx context.Context, w http.ResponseWriter, r *http.Request, lang string, commanders bool) {
	filter, valid := communityPreviewFilter(r.URL.Query(), commanders)
	items := []map[string]any{}
	total := 0
	if valid {
		tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
		defer tx.Rollback(context.Background())
		where := strings.Join(filter.conditions, " AND ")
		err = tx.QueryRow(ctx, "SELECT count(*) FROM card c WHERE "+where, filter.args...).Scan(&total)
		if err == nil {
			items, err = communityRandomPreviews(ctx, tx, where, filter.args, 100, lang)
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "isPreview": true, "message": communityPreviewMessage})
}

func (s service) communityCardDiscovery(ctx context.Context, w http.ResponseWriter, slug, lang string, commanders bool) {
	missing := "Card not found."
	if commanders {
		missing = "Commander not found."
	}
	parts := strings.Split(strings.TrimSpace(slug), "-")
	suffix := strings.ToLower(parts[len(parts)-1])
	if suffix == "" {
		writeJSON(w, 404, map[string]string{"error": missing})
		return
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	defer tx.Rollback(context.Background())
	section := ""
	if commanders {
		section = " AND dc.section='commander'"
	}
	// Rank the same eligible public-deck cards as PHP, then hydrate only the
	// matching suffix instead of localizing as many as 5000 unrelated cards.
	rows, err := readObjects(ctx, tx, "WITH ranked AS MATERIALIZED(SELECT c.id,count(DISTINCT d.id) AS public_deck_count,max(d.updated_at) AS latest_deck_updated_at FROM deck d JOIN deck_card dc ON dc.deck_id=d.id JOIN card c ON c.id=dc.card_id WHERE d.visibility='public' AND d.is_valid AND "+communityCardPredicate(commanders)+section+" GROUP BY c.id ORDER BY public_deck_count DESC,c.name ASC LIMIT 5000) SELECT to_jsonb(p) FROM (SELECT "+communityPreviewColumns+",ranked.public_deck_count,ranked.latest_deck_updated_at FROM ranked JOIN card c ON c.id=ranked.id WHERE right(regexp_replace(lower(c.scryfall_id),'[^a-z0-9]','','g'),8)=$1) p", suffix)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	items, err := communityPreviewItems(ctx, tx, rows, lang)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if len(items) == 0 {
		writeJSON(w, 404, map[string]string{"error": missing})
		return
	}
	item := items[0]
	related, err := tx.Query(ctx, "SELECT DISTINCT d.id,d.updated_at FROM deck d JOIN deck_card dc ON dc.deck_id=d.id JOIN card c ON c.id=dc.card_id WHERE d.visibility='public' AND d.is_valid AND c.scryfall_id=$1"+section+" ORDER BY d.updated_at DESC LIMIT 100", item["scryfallId"])
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	ids := []string{}
	for related.Next() {
		var id string
		var updated any
		if err = related.Scan(&id, &updated); err != nil {
			break
		}
		ids = append(ids, id)
	}
	related.Close()
	if err == nil {
		err = related.Err()
	}
	var decks []map[string]any
	if err == nil {
		decks, err = s.communityDeckSummaries(ctx, tx, ids, lang)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, map[string]any{"item": item, "decks": decks})
}

func (s service) communityDiscovery(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	lang := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	if r.URL.Query().Has("lang") {
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return
		}
	}
	switch r.URL.Path {
	case "/community/top-commanders":
		s.communityTopPreview(ctx, w, r, lang, true)
	case "/community/top-cards":
		s.communityTopPreview(ctx, w, r, lang, false)
	default:
		p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		s.communityCardDiscovery(ctx, w, p[2], lang, p[1] == "commanders")
	}
}
