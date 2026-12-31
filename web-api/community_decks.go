package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const communityDeckRanking = ` ORDER BY coalesce(d.likes,0)+coalesce(d.copies,0) DESC,coalesce(d.likes,0) DESC,lower(d.name),coalesce((SELECT string_agg(lower(c.name),'|' ORDER BY lower(c.name),c.id) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander'),'') ASC,d.id`

func communityColors(raw string) ([]string, bool) {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if raw == "" {
		return nil, true
	}
	tokens := strings.Split(raw, ",")
	if !strings.Contains(raw, ",") {
		tokens = strings.Split(raw, "")
	}
	seen := map[string]bool{}
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if !member(token, "W|U|B|R|G|C") {
			return nil, false
		}
		seen[token] = true
	}
	if len(seen) == 0 || seen["C"] && len(seen) > 1 {
		return nil, false
	}
	colors := []string{}
	for _, c := range []string{"W", "U", "B", "R", "G", "C"} {
		if seen[c] {
			colors = append(colors, c)
		}
	}
	return colors, true
}

func communityDeckFilter(q url.Values) (searchFilter, bool) {
	f := searchFilter{}
	f.add("d.visibility='public' AND d.is_valid=true")
	colors, valid := communityColors(q.Get("colors"))
	if !valid {
		return f, false
	}
	if term := strings.TrimSpace(q.Get("q")); term != "" {
		f.add("lower(d.name) LIKE " + f.bind("%"+strings.ToLower(term)+"%"))
	}
	if format := strings.ToLower(strings.TrimSpace(q.Get("format"))); format != "" {
		if format != "commander" {
			return f, false
		}
		f.add("d.format=" + f.bind(format))
	}
	if bracket := strings.TrimSpace(q.Get("bracket")); bracket != "" {
		if !member(bracket, "1|2|3|4|5") {
			return f, false
		}
		f.add("EXISTS(SELECT 1 FROM deck_analysis_snapshot b WHERE b.deck_id=d.id AND b.updated_at>=d.updated_at AND jsonb_exists(b.result_json,'bracket') AND b.result_json->'bracket'->>'bracket'=" + f.bind(bracket) + ")")
	}
	if commander := strings.TrimSpace(q.Get("commander")); commander != "" {
		id := f.bind(commander)
		name := f.bind("%" + strings.ToLower(strings.Join(strings.Fields(commander), " ")) + "%")
		printed := f.bind("%" + strings.ToLower(commander) + "%")
		f.add("EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander' AND (c.id=" + id + " OR c.scryfall_id=" + id + " OR c.normalized_name LIKE " + name + " OR lower(coalesce(c.printed_name,'')) LIKE " + printed + "))")
	}
	for _, color := range colors {
		if color == "C" {
			f.add("NOT EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander' AND jsonb_array_length(coalesce(c.color_identity::jsonb,'[]'))>0)")
		} else {
			f.add("EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander' AND jsonb_exists(coalesce(c.color_identity::jsonb,'[]')," + f.bind(color) + "))")
		}
	}
	return f, true
}

func communityCrop(card map[string]any) any {
	images := []map[string]any{analysisMap(card["imageUris"])}
	for _, face := range analysisList(card["cardFaces"]) {
		f := analysisMap(face)
		uris := analysisMap(f["imageUris"])
		if uris == nil {
			uris = analysisMap(f["image_uris"])
		}
		images = append(images, uris)
	}
	for _, uris := range images {
		for _, key := range []string{"art_crop", "border_crop", "large", "normal", "small", "png"} {
			if value := trimmedScalar(uris[key]); value != nil {
				return uris[key]
			}
		}
	}
	return nil
}

func communityCommanderSummary(cards []map[string]any) (any, []string) {
	names := []string{}
	seen := map[string]bool{}
	for _, card := range cards {
		name := strings.TrimSpace(deckString(card["printedName"]))
		if name == "" {
			name = strings.TrimSpace(deckString(card["name"]))
		}
		if name != "" {
			names = append(names, name)
		}
		for _, color := range analysisList(card["colorIdentity"]) {
			c := strings.ToUpper(strings.TrimSpace(deckString(color)))
			if c != "" {
				seen[c] = true
			}
		}
	}
	colors := []string{}
	for _, c := range []string{"W", "U", "B", "R", "G"} {
		if seen[c] {
			colors = append(colors, c)
			delete(seen, c)
		}
	}
	extra := []string{}
	for c := range seen {
		extra = append(extra, c)
	}
	sort.Strings(extra)
	colors = append(colors, extra...)
	if len(colors) == 0 && len(cards) > 0 {
		colors = append(colors, "C")
	}
	if len(names) == 0 {
		return nil, colors
	}
	return strings.Join(names, " / "), colors
}

func (s service) communityDeckSummaries(ctx context.Context, q queryer, ids []string, lang string) ([]map[string]any, error) {
	summaries := []map[string]any{}
	if len(ids) == 0 {
		return summaries, nil
	}
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(d) FROM (SELECT id,public_slug,name,format,is_valid,updated_at,likes,copies,creator_user_id FROM deck WHERE id=ANY($1::varchar[]) AND visibility='public' AND is_valid) d`, ids)
	if err != nil {
		return nil, err
	}
	commanders, err := readObjects(ctx, q, `SELECT jsonb_build_object('deckId',dc.deck_id,'scryfallId',c.scryfall_id) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=ANY($1::varchar[]) AND dc.section='commander' ORDER BY dc.id`, ids)
	if err != nil {
		return nil, err
	}
	cardIDs := []string{}
	for _, c := range commanders {
		cardIDs = append(cardIDs, deckString(c["scryfallId"]))
	}
	views, err := loadCardViewsFrom(ctx, q, cardIDs, lang, true)
	if err != nil {
		return nil, err
	}
	grouped := map[string][]map[string]any{}
	for _, c := range commanders {
		if card := views[deckString(c["scryfallId"])]; card != nil {
			id := deckString(c["deckId"])
			grouped[id] = append(grouped[id], card)
		}
	}
	brackets, err := s.communityBracketLabels(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	byID := map[string]map[string]any{}
	for _, row := range rows {
		id := deckString(row["id"])
		slug := trimmedScalar(row["public_slug"])
		identifier := id
		if slug != nil {
			identifier = deckString(slug)
		}
		name, identity := communityCommanderSummary(grouped[id])
		summary := project(row, "id name format is_valid:valid")
		summary["publicSlug"] = slug
		summary["canonicalPath"] = "/community/decks/" + identifier + "/"
		summary["updatedAt"] = date(row["updated_at"])
		summary["likes"] = bracketInt(row["likes"])
		summary["copies"] = bracketInt(row["copies"])
		summary["creatorUserId"] = deckString(row["creator_user_id"])
		summary["commanderName"] = name
		summary["colorIdentity"] = identity
		summary["cropImage"] = nil
		summary["secondaryCropImage"] = nil
		cards := grouped[id]
		if len(cards) > 0 {
			summary["cropImage"] = communityCrop(cards[0])
		}
		if len(cards) > 1 {
			summary["secondaryCropImage"] = communityCrop(cards[1])
		}
		summary["bracket"] = brackets[id]
		byID[id] = summary
	}
	for _, id := range ids {
		if row := byID[id]; row != nil {
			summaries = append(summaries, row)
		}
	}
	return summaries, nil
}

// A concurrent deck edit can invalidate a snapshot while a missing bracket is
// being saved. Retry the whole read on a new snapshot before writing any HTTP data.
func (s service) communityPage(ctx context.Context, load func(pgx.Tx) (map[string]any, error)) (map[string]any, error) {
	var result map[string]any
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite}
	for attempt := 0; ; attempt++ {
		err := pgx.BeginTxFunc(ctx, s.db, options, func(tx pgx.Tx) error {
			var err error
			result, err = load(tx)
			return err
		})
		var pgErr *pgconn.PgError
		if attempt == 0 && ctx.Err() == nil && errors.As(err, &pgErr) && pgErr.Code == "40001" {
			continue
		}
		return result, err
	}
}

func (s service) communityDeckList(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lang := strings.ToLower(strings.TrimSpace(q.Get("lang")))
	if q.Has("lang") {
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return
		}
	}
	result, err := s.communityPage(ctx, func(tx pgx.Tx) (map[string]any, error) {
		return s.communityDeckPage(ctx, tx, q, lang, "")
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, result)
}

func (s service) communityDeckPage(ctx context.Context, tx pgx.Tx, q url.Values, lang, owner string) (map[string]any, error) {
	const limit = 20
	page, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	page = max(1, page)
	total := 0
	decks := []map[string]any{}
	filter, valid := communityDeckFilter(q)
	if valid {
		if owner != "" {
			filter.add("d.owner_id=" + filter.bind(owner))
		}
		where := " FROM deck d WHERE " + strings.Join(filter.conditions, " AND ")
		if err := tx.QueryRow(ctx, "SELECT count(*)"+where, filter.args...).Scan(&total); err != nil {
			return nil, err
		}
		page = min(page, max(1, (total+limit-1)/limit))
		rows, err := tx.Query(ctx, "SELECT d.id"+where+communityDeckRanking+" LIMIT 20 OFFSET "+filter.bind((page-1)*limit), filter.args...)
		if err != nil {
			return nil, err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err == nil {
			err = rows.Err()
		}
		if err != nil {
			return nil, err
		}
		decks, err = s.communityDeckSummaries(ctx, tx, ids, lang)
		if err != nil {
			return nil, err
		}
	} else {
		page = 1
	}
	totalPages := max(1, (total+limit-1)/limit)
	return map[string]any{"decks": decks, "page": page, "limit": limit, "total": total, "totalPages": totalPages, "hasMore": page < totalPages}, nil
}
func (s service) communityPublicRead(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) {
	if r.URL.Path == "/landing/preview" {
		s.landingPreview(ctx, w)
		return
	}
	if r.URL.Path == "/community" {
		s.communityHome(ctx, w, r)
		return
	}
	if r.URL.Path == "/community/indexable" {
		s.communityIndexable(ctx, w)
		return
	}
	if r.URL.Path == "/community/decks" {
		s.communityDeckList(ctx, w, r)
		return
	}
	if communityPreconPath(r.URL.Path) {
		s.communityPrecons(ctx, w, r)
		return
	}
	if communityUserPath(r.URL.Path) {
		s.communityUser(ctx, w, r)
		return
	}
	if communityDeckDetailPath(r.URL.Path) {
		s.communityDeckDetail(ctx, w, r, viewer)
		return
	}
	s.communityDiscovery(ctx, w, r)
}
