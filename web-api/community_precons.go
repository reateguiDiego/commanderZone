package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func communityPreconPath(path string) bool {
	return path == "/community/precons" || strings.HasPrefix(path, "/community/precons/") &&
		preconID.MatchString(strings.TrimPrefix(path, "/community/precons/"))
}

func preconSummary(row map[string]any, commanders []map[string]any) map[string]any {
	id := deckString(row["id"])
	name, colors := communityCommanderSummary(commanders)
	out := project(row, "id name set_code:setCode released_on:releaseDate source_url:sourceUrl")
	out["canonicalPath"] = "/community/precons/" + id + "/"
	out["updatedAt"] = date(row["updated_at"])
	out["format"] = "commander"
	out["commanderName"], out["colorIdentity"] = name, colors
	out["cropImage"], out["secondaryCropImage"] = nil, nil
	if len(commanders) > 0 {
		out["cropImage"] = communityCrop(commanders[0])
	}
	if len(commanders) > 1 {
		out["secondaryCropImage"] = communityCrop(commanders[1])
	}
	return out
}

func preconPage(ctx context.Context, db queryer, lang, search, commander string, page, limit int) (map[string]any, error) {
	// Older imports may still contain Collector's Editions.
	const filter = ` FROM commander_precon p WHERE p.released_on<=CURRENT_DATE AND p.name !~ $4
		AND ($1='' OR strpos(lower(p.name),lower($1))>0 OR lower(p.set_code)=lower($1))
		AND ($2='' OR EXISTS(SELECT 1 FROM jsonb_array_elements(p.cards) c
			WHERE c->>'section'='commander' AND (strpos(lower(c->>'name'),lower($2))>0 OR EXISTS(
				SELECT 1 FROM card_print source
				JOIN card_print target ON target.normalized_name=source.normalized_name
				JOIN card_print_locale l ON l.print_scryfall_id=target.scryfall_id AND l.lang=$3
				WHERE source.scryfall_id=c->>'scryfallId' AND strpos(lower(l.printed_name),lower($2))>0))))`
	var total int
	if err := db.QueryRow(ctx, "SELECT count(*)"+filter, search, commander, lang, collectorEditionPattern).Scan(&total); err != nil {
		return nil, err
	}
	pages := max(1, (total+limit-1)/limit)
	page = min(max(1, page), pages)
	rows, err := readObjects(ctx, db, `SELECT jsonb_build_object('id',p.id,'name',p.name,'set_code',p.set_code,
		'released_on',p.released_on,'source_url',p.source_url,'updated_at',p.updated_at,
		'commanders',jsonb_path_query_array(p.cards,'$[*] ? (@.section == "commander")'))`+filter+
		" ORDER BY p.released_on DESC,p.name,p.id LIMIT $5 OFFSET $6", search, commander, lang, collectorEditionPattern, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, row := range rows {
		for _, raw := range analysisList(row["commanders"]) {
			ids = append(ids, deckString(analysisMap(raw)["scryfallId"]))
		}
	}
	views, err := loadCardViewsFrom(ctx, db, ids, lang, true)
	if err != nil {
		return nil, err
	}
	decks := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var commanders []map[string]any
		for _, raw := range analysisList(row["commanders"]) {
			card := analysisMap(raw)
			view := views[deckString(card["scryfallId"])]
			if view == nil {
				view = card
			}
			commanders = append(commanders, view)
		}
		decks = append(decks, preconSummary(row, commanders))
	}
	return map[string]any{"decks": decks, "page": page, "limit": limit, "total": total, "totalPages": pages, "hasMore": page < pages}, nil
}

var errPreconIncomplete = errors.New("precon cards unavailable")

func preconLines(ctx context.Context, db queryer, id string) (map[string]any, []map[string]any, error) {
	deck, err := readObject(ctx, db, `SELECT to_jsonb(p) FROM commander_precon p WHERE id=$1 AND released_on<=CURRENT_DATE AND name !~ $2`, id, collectorEditionPattern)
	if err != nil {
		return nil, nil, err
	}
	lines, err := readObjects(ctx, db, `SELECT jsonb_build_object('id',c.id,'entryId',c.id,
		'quantity',l.item->'quantity','section',l.item->>'section','card',to_jsonb(c))
		FROM commander_precon p CROSS JOIN LATERAL jsonb_array_elements(p.cards) WITH ORDINALITY AS l(item,pos)
		JOIN card c ON c.scryfall_id=l.item->>'scryfallId' WHERE p.id=$1 ORDER BY l.pos`, id)
	if err != nil {
		return nil, nil, err
	}
	if len(lines) != len(analysisList(deck["cards"])) {
		return nil, nil, errPreconIncomplete
	}
	return deck, lines, nil
}

func preconDetail(ctx context.Context, db queryer, id, lang string) (map[string]any, error) {
	deck, lines, err := preconLines(ctx, db, id)
	if err != nil {
		return nil, err
	}
	validation, err := validateCommanderRows(lines, "commander")
	if err != nil {
		return nil, err
	}
	deck["format"], deck["visibility"], deck["is_valid"] = "commander", "public", validation.Valid
	out, err := communityDeckLines(ctx, db, deck, lines, lang)
	if err != nil {
		return nil, err
	}
	var commanders []map[string]any
	for _, c := range analysisList(out["commanders"]) {
		commanders = append(commanders, analysisMap(c))
	}
	for key, value := range preconSummary(deck, commanders) {
		out[key] = value
	}
	out["owner"] = map[string]any{"displayName": "Wizards of the Coast"}
	delete(out, "creatorUserId")
	delete(out, "likes")
	delete(out, "copies")
	delete(out, "backgroundName")
	delete(out, "sleevesName")
	out["likedByViewer"] = false
	return map[string]any{"deck": out}, nil
}

func (s service) communityPrecons(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lang := strings.ToLower(strings.TrimSpace(q.Get("lang")))
	if _, ok := languageLabels[lang]; q.Has("lang") && !ok {
		writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
		return
	}
	result, err := s.communityPage(ctx, func(tx pgx.Tx) (map[string]any, error) {
		if r.URL.Path == "/community/precons" {
			return preconPage(ctx, tx, lang, strings.TrimSpace(q.Get("q")), strings.TrimSpace(q.Get("commander")), intDefault(q.Get("page"), 1), 20)
		}
		return preconDetail(ctx, tx, strings.TrimPrefix(r.URL.Path, "/community/precons/"), lang)
	})
	if err != nil {
		preconError(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func preconError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, 404, map[string]string{"error": "Precon not found."})
	case errors.Is(err, errPreconIncomplete):
		writeJSON(w, 409, map[string]string{"error": "Some precon cards are unavailable in the catalog."})
	default:
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
}

func copyPrecon(ctx context.Context, tx pgx.Tx, id, viewer, lang string) (map[string]any, error) {
	source, lines, err := preconLines(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	deckID, err := deckUUID()
	if err != nil {
		return nil, err
	}
	name := deckString(source["name"])
	if chars := []rune(name); len(chars) > 20 {
		name = strings.TrimSpace(string(chars[:20]))
	}
	slug := deckSlug("precon", name, "commander", deckID[len(deckID)-8:])
	deck, err := readObject(ctx, tx, `INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,slug,background_name,sleeves_name,is_valid,created_at,updated_at)
		VALUES($1,$2,$2,$3,'commander','private',$4,'free_0','facedown_card',false,now(),now()) RETURNING to_jsonb(deck)`, deckID, viewer, name, slug)
	if err != nil {
		return nil, err
	}
	editor := deckCardEditor{ctx: ctx, tx: tx, id: deckID}
	for _, line := range lines {
		if err = editor.add(deckString(analysisMap(line["card"])["id"]), deckString(line["section"]), bracketInt(line["quantity"])); err != nil {
			return nil, err
		}
	}
	valid, err := importDeckValid(ctx, tx, deckID)
	if err != nil {
		return nil, err
	}
	if deck, err = refreshImportedDeck(ctx, tx, deck, valid); err != nil {
		return nil, err
	}
	if _, err = ensureDeckVersion(ctx, tx, deckID); err != nil {
		return nil, err
	}
	payload, err := communityDeckPayload(ctx, tx, deck, lang)
	if err != nil {
		return nil, err
	}
	delete(payload, "sections")
	return map[string]any{"deck": payload}, nil
}
