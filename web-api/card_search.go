package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type searchFilter struct {
	conditions []string
	args       []any
}

func (f *searchFilter) bind(v any) string {
	f.args = append(f.args, v)
	return fmt.Sprintf("$%d", len(f.args))
}
func (f *searchFilter) add(v string) { f.conditions = append(f.conditions, v) }
func csv(v string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}
func enabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}
func member(v, allowed string) bool { return strings.Contains("|"+allowed+"|", "|"+v+"|") }
func lowerCSV(v string) []string    { return csv(strings.ToLower(v)) }
func foldSearch(v string) string {
	// PostgreSQL unaccent folds ё to е but keeps й and kana voicing marks.
	v = strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(v), " ")), "ё", "е")
	latin := false
	folded := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			if latin {
				return -1
			}
			return r
		}
		latin = unicode.Is(unicode.Latin, r)
		return r
	}, norm.NFD.String(v))
	return norm.NFC.String(folded)
}

const playableSQL = `c.type_line IS NOT NULL AND c.type_line<>'' AND lower(coalesce(c.name,'')) NOT LIKE 'a-%' AND lower(c.type_line) NOT IN ('other','otros') AND lower(c.type_line) !~ '(^|[[:space:]])card([[:space:]]|$)' AND lower(c.type_line) NOT LIKE '%token%' AND lower(c.type_line) NOT LIKE '%emblem%' AND lower(c.type_line) NOT LIKE '%dungeon%' AND lower(coalesce(c.layout,'')) NOT IN ('art_series','double_faced_token','dungeon','emblem','phenomenon','planar','scheme','token','vanguard')`
const commanderLegalSQL = `(c.commander_legal=true OR (c.legalities::jsonb->>'future'='legal' AND EXISTS(SELECT 1 FROM jsonb_each_text(coalesce(c.legalities::jsonb,'{}'::jsonb)) l WHERE l.key IN ('duel','gladiator','penny','tlr','paupercommander','predh','premodern','oldschool') AND l.value='legal') AND NOT EXISTS(SELECT 1 FROM jsonb_each_text(coalesce(c.legalities::jsonb,'{}'::jsonb)) l WHERE l.key NOT IN ('future','duel','gladiator','penny','tlr','paupercommander','predh','premodern','oldschool') AND l.value='legal')))`
const commanderCandidateSQL = `c.commander_legal=true AND ((lower(coalesce(c.type_line,'')) LIKE '%legendary%' AND lower(coalesce(c.type_line,'')) LIKE '%creature%') OR lower(coalesce(c.oracle_text,'')) LIKE '%can be your commander%' OR (lower(coalesce(c.card_faces->0->>'type_line',c.card_faces->0->>'typeLine',split_part(c.type_line,'//',1),'')) ~ '\mlegendary\M' AND (lower(coalesce(c.card_faces->0->>'type_line',c.card_faces->0->>'typeLine',split_part(c.type_line,'//',1),'')) ~ '\mvehicle\M' OR (lower(coalesce(c.card_faces->0->>'type_line',c.card_faces->0->>'typeLine',split_part(c.type_line,'//',1),'')) ~ '\mspacecraft\M' AND nullif(btrim(coalesce(c.card_faces->0->>'power',c.power)),'') IS NOT NULL AND nullif(btrim(coalesce(c.card_faces->0->>'toughness',c.toughness)),'') IS NOT NULL))))`

func buildSearchFilters(q url.Values, entry bool, glossary rulesGlossary) (searchFilter, error) {
	f := searchFilter{}
	invalid := func(key string) (searchFilter, error) { return f, fmt.Errorf("%s filter is invalid.", key) }
	formats := lowerCSV(q.Get("formats"))
	for _, v := range formats {
		if !member(v, "standard|pioneer|modern|legacy|vintage|commander|brawl|pauper") {
			return invalid("formats")
		}
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("gameplayKind")))
	token := enabled(q.Get("tokenOnly"))
	if kind != "" && !member(kind, "token|emblem|dungeon") {
		return invalid("gameplayKind")
	}
	if !entry && kind == "" && !token {
		f.add(playableSQL)
		if len(formats) == 0 {
			f.add(`EXISTS(SELECT 1 FROM jsonb_each_text(coalesce(c.legalities::jsonb,'{}'::jsonb)) l WHERE l.key<>'alchemy' AND l.value='legal')`)
		}
	}
	if q.Get("commanderLegal") != "" {
		v := commanderLegalSQL
		if !enabled(q.Get("commanderLegal")) {
			v = "NOT " + v
		}
		f.add(v)
	}
	if enabled(q.Get("commanderCandidate")) {
		f.add(commanderCandidateSQL)
	}
	if token || kind == "token" {
		f.add(`(c.layout IN ('token','double_faced_token') OR lower(c.type_line) LIKE '%token%')`)
	}
	if kind == "emblem" || kind == "dungeon" {
		pattern := "%emblem%"
		if kind == "dungeon" {
			pattern = "dungeon%"
		}
		f.add("(c.layout=" + f.bind(kind) + " OR lower(c.type_line) LIKE " + f.bind(pattern) + ")")
	}
	for _, key := range []string{"artifact", "land", "basic", "legendary"} {
		if enabled(q.Get(key)) {
			f.add("lower(c.type_line) LIKE " + f.bind("%"+key+"%"))
		}
	}
	if enabled(q.Get("multicolor")) {
		f.add("jsonb_array_length(c.colors::jsonb)>1")
	}
	types := lowerCSV(q.Get("types") + "," + q.Get("type"))
	for _, v := range types {
		if !member(v, "creature|instant|sorcery|artifact|enchantment|planeswalker|battle|land") {
			return invalid("type")
		}
	}
	for _, values := range [][]string{types, lowerCSV(q.Get("subtypes"))} {
		if len(values) > 0 {
			parts := []string{}
			for _, v := range values {
				parts = append(parts, "lower(c.type_line) LIKE "+f.bind("%"+v+"%"))
			}
			f.add("(" + strings.Join(parts, " OR ") + ")")
		}
	}
	if sets := lowerCSV(q.Get("sets")); len(sets) > 0 {
		f.add("lower(c.set_code)=ANY(" + f.bind(sets) + "::text[])")
	}
	if rarities := lowerCSV(q.Get("rarities")); len(rarities) > 0 {
		for _, v := range rarities {
			if !member(v, "mythic|rare|uncommon|common") {
				return invalid("rarities")
			}
		}
		f.add("lower(c.rarity)=ANY(" + f.bind(rarities) + "::text[])")
	}
	for _, key := range []string{"colorIdentity", "colors"} {
		values := csv(strings.ToUpper(q.Get(key)))
		if len(values) == 0 {
			continue
		}
		for _, v := range values {
			if !member(v, "W|U|B|R|G") {
				return invalid(key)
			}
		}
		p := f.bind(values) + "::text[]"
		if key == "colorIdentity" {
			f.add("NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(c.color_identity::jsonb) x WHERE NOT(x=ANY(" + p + ")))")
		} else {
			mode := strings.ToLower(q.Get("colorMatchMode"))
			if mode == "" {
				mode = "any"
			}
			switch mode {
			case "any":
				f.add("EXISTS(SELECT 1 FROM jsonb_array_elements_text(c.colors::jsonb) x WHERE x=ANY(" + p + "))")
			case "all", "exact":
				f.add("c.colors::jsonb @> to_jsonb(" + p + ")")
				if mode == "exact" {
					f.add("jsonb_array_length(c.colors::jsonb)=" + f.bind(len(values)))
				}
			default:
				return invalid("colorMatchMode")
			}
		}
	}
	terms := []string{}
	lang := strings.ToLower(strings.TrimSpace(q.Get("lang")))
	for _, key := range []string{"oracleTextA", "oracleTextB"} {
		if v := foldSearch(q.Get(key)); v != "" {
			terms = append(terms, rulesTextCandidates(&f, v, lang, enabled(q.Get("oracleTextExact")), glossary))
		}
	}
	if len(terms) > 0 {
		mode := strings.ToLower(q.Get("oracleTextMode"))
		if mode == "" {
			mode = "and"
		}
		if !member(mode, "and|or") {
			return invalid("oracleTextMode")
		}
		join := " INTERSECT "
		if mode == "or" {
			join = " UNION "
		}
		f.add("c.normalized_name IN (" + strings.Join(terms, join) + ")")
	}
	if mana := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '{' || r == '}' {
			return -1
		}
		return unicode.ToLower(r)
	}, q.Get("manaCost")); mana != "" {
		f.add(`regexp_replace(lower(coalesce(c.mana_cost,'')),'[{}[:space:]]','','g')=` + f.bind(mana))
	}
	for _, stat := range []string{"manaValue", "power", "toughness"} {
		parts := []string{}
		column := "c." + stat
		if stat == "manaValue" {
			column = "c.mana_value"
		} else {
			column = "CASE WHEN c." + stat + ` ~ '^-?[0-9]+(\.[0-9]+)?$' THEN c.` + stat + "::numeric END"
		}
		for _, bound := range []string{"Min", "Max"} {
			if v := strings.TrimSpace(q.Get(stat + bound)); v != "" {
				number, _ := strconv.ParseFloat(v, 64)
				op := ">="
				if bound == "Max" {
					op = "<="
				}
				parts = append(parts, column+" "+op+" "+f.bind(number))
			}
		}
		if len(parts) > 0 {
			condition := "(" + strings.Join(parts, " AND ") + ")"
			if stat != "manaValue" && enabled(q.Get("includeVariable"+strings.ToUpper(stat[:1])+stat[1:])) {
				condition = "(" + condition + " OR (c." + stat + ` IS NOT NULL AND c.` + stat + ` !~ '^-?[0-9]+(\.[0-9]+)?$'))`
			}
			f.add(condition)
		}
	}
	for _, format := range formats {
		if entry {
			f.add("e.legal_" + format + "=true")
		} else if format == "commander" {
			f.add(commanderLegalSQL)
		} else {
			f.add("c.legalities::jsonb->>" + f.bind(format) + "='legal'")
		}
	}
	return f, nil
}
func searchOrder(sort string) string {
	switch sort {
	case "name_asc":
		return "name ASC"
	case "name_desc":
		return "name DESC"
	case "mana_value_asc":
		return "mana_value ASC NULLS LAST,name ASC"
	case "mana_value_desc":
		return "mana_value DESC NULLS LAST,name ASC"
	case "colors":
		return "color_count ASC,has_white DESC,has_blue DESC,has_black DESC,has_red DESC,has_green DESC,name ASC"
	}
	return "search_rank ASC,language_rank ASC,name ASC"
}
func intDefault(s string, d int) int {
	if s == "" {
		return d
	}
	v, _ := strconv.Atoi(s)
	return v
}
func (s service) searchCards(ctx context.Context, w http.ResponseWriter, r *http.Request) bool {
	q := r.URL.Query()
	lang := ""
	if q.Has("lang") {
		lang = strings.ToLower(strings.TrimSpace(q.Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return true
		}
	}
	sort := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if !q.Has("sort") {
		sort = "relevance"
	}
	if !member(sort, "relevance|colors|name_asc|name_desc|mana_value_asc|mana_value_desc") {
		writeJSON(w, 400, map[string]string{"error": "sort filter is invalid."})
		return true
	}
	var revision int64
	load := func(work context.Context) ([]byte, error) {
		return s.searchCardPage(work, q, lang, sort, revision)
	}
	var body []byte
	var err error
	if s.catalog == nil {
		body, err = load(ctx)
	} else {
		if err = s.db.QueryRow(ctx, "SELECT revision FROM card_view_revision WHERE id=1").Scan(&revision); err != nil {
			return false
		}
		key := fmt.Sprintf("%d:%x", revision, sha256.Sum256([]byte(q.Encode())))
		body, err = s.catalog.searches.loadSearch(ctx, key, load)
	}
	if err != nil {
		if ctx.Err() != nil {
			return true
		}
		if invalid, ok := err.(invalidSearchFilter); ok {
			writeJSON(w, 400, map[string]string{"error": string(invalid)})
			return true
		}
		log.Printf("card search query: %v", err)
		return false
	}
	writeJSON(w, 200, json.RawMessage(body))
	return true
}

type invalidSearchFilter string

func (e invalidSearchFilter) Error() string { return string(e) }

// The cache owns immutable JSON. A disconnected caller must not cancel work
// shared with other users, and an unsuccessful load must remain retryable.
func (c *responseCache) loadSearch(ctx context.Context, key string, load func(context.Context) ([]byte, error)) ([]byte, error) {
	if body, ok := c.get(key, time.Now()); ok {
		return body, nil
	}
	result := c.flights.DoChan(key, func() (any, error) {
		if body, ok := c.get(key, time.Now()); ok {
			return body, nil
		}
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		body, err := load(work)
		if err == nil {
			c.put(key, body, time.Now(), 5*time.Minute)
		}
		return body, err
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-result:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.([]byte), nil
	}
}

func nameMatchesSQL(f *searchFilter, query string) string {
	exact := f.bind(query)
	pre := f.bind(query + "%")
	pattern := pre
	if utf8.RuneCountInString(query) >= 4 {
		pattern = f.bind("%" + query + "%")
	}
	branches := []string{}
	for _, field := range []string{"x.normalized_name", "coalesce(x.printed_name,'')", "coalesce(x.flavor_name,'')"} {
		expr := "lower(immutable_unaccent(" + field + "))"
		branches = append(branches, "SELECT x.scryfall_id,CASE WHEN "+expr+"="+exact+" THEN 0 WHEN "+expr+" LIKE "+pre+" THEN 1 ELSE 2 END AS rank FROM card x WHERE "+expr+" LIKE "+pattern)
	}
	for _, field := range []string{"coalesce(l.name,'')", "coalesce(l.printed_name,'')"} {
		expr := "lower(immutable_unaccent(" + field + "))"
		branches = append(branches, "SELECT l.print_scryfall_id,CASE WHEN "+expr+"="+exact+" THEN 0 WHEN "+expr+" LIKE "+pre+" THEN 1 ELSE 2 END AS rank FROM card_print_locale l WHERE "+expr+" LIKE "+pattern)
	}
	return "SELECT scryfall_id,min(rank) AS rank FROM (" + strings.Join(branches, " UNION ALL ") + ") candidates GROUP BY scryfall_id"
}

type cardNameMatches struct {
	IDs   []string
	Ranks []int32
}

// Matching names is independent of page, language, ordering and filters.
// Keep only compact identifiers and ranks, never complete card records.
func (s service) searchNameMatches(ctx context.Context, query string, revision int64) (*cardNameMatches, error) {
	key := fmt.Sprintf("%d:%x", revision, sha256.Sum256([]byte(query)))
	body, err := s.catalog.searchMatches.loadSearch(ctx, key, func(work context.Context) ([]byte, error) {
		var f searchFilter
		rows, err := s.db.Query(work, nameMatchesSQL(&f, query), f.args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var matches cardNameMatches
		for rows.Next() {
			var id string
			var rank int32
			if err = rows.Scan(&id, &rank); err != nil {
				return nil, err
			}
			matches.IDs = append(matches.IDs, id)
			matches.Ranks = append(matches.Ranks, rank)
			if len(matches.IDs) > 20000 {
				// Avoid sending large arrays back to PostgreSQL for broad searches.
				return []byte("null"), nil
			}
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
		return json.Marshal(matches)
	})
	if err != nil {
		return nil, err
	}
	var matches *cardNameMatches
	if err = json.Unmarshal(body, &matches); err != nil {
		return nil, err
	}
	return matches, nil
}

type orderedCardIDs struct {
	IDs   []string
	Total int64
}

func (s service) searchCardPage(ctx context.Context, q url.Values, lang, sort string, revision int64) ([]byte, error) {
	page := max(1, intDefault(q.Get("page"), 1))
	limit := min(500, max(1, intDefault(q.Get("limit"), 25)))
	query := foldSearch(q.Get("q"))
	sets := strings.TrimSpace(q.Get("sets")) != ""
	gameplay := strings.TrimSpace(q.Get("gameplayKind")) != "" || enabled(q.Get("tokenOnly"))
	entry := false
	if query == "" && lang != "" && !sets && !gameplay && sort != "colors" {
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card_search_entry WHERE lang=$1)`, lang).Scan(&entry); err != nil {
			return nil, err
		}
	}
	var glossary rulesGlossary
	if q.Get("oracleTextA") != "" || q.Get("oracleTextB") != "" {
		var err error
		glossary, err = s.rulesGlossary(ctx, revision)
		if err != nil {
			return nil, err
		}
	}
	base, err := buildSearchFilters(q, entry, glossary)
	if err != nil {
		return nil, invalidSearchFilter(err.Error())
	}
	var matches *cardNameMatches
	// Broad patterns can match most of the catalogue. Keep those in PostgreSQL.
	if s.catalog != nil && utf8.RuneCountInString(query) >= 3 && !strings.ContainsAny(query, "%_") {
		matches, err = s.searchNameMatches(ctx, query, revision)
		if err != nil {
			return nil, err
		}
	}
	offset := int64(page-1) * int64(limit)
	var result orderedCardIDs
	if matches != nil && offset >= 0 {
		// The ordered result depends on the filters and sort, but spans all pages.
		params := make(url.Values, len(q))
		for name, values := range q {
			if name != "page" && name != "limit" {
				params[name] = values
			}
		}
		key := fmt.Sprintf("%d:%x", revision, sha256.Sum256([]byte(params.Encode())))
		body, err := s.catalog.searchResults.loadSearch(ctx, key, func(work context.Context) ([]byte, error) {
			all, err := s.searchOrderedCards(work, base, matches, query, lang, sort, sets, gameplay, entry, 0, len(matches.IDs))
			if err != nil {
				return nil, err
			}
			return json.Marshal(all)
		})
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(body, &result); err != nil {
			return nil, err
		}
		start := int(min(offset, int64(len(result.IDs))))
		result.IDs = result.IDs[start:min(start+limit+1, len(result.IDs))]
	} else {
		result, err = s.searchOrderedCards(ctx, base, matches, query, lang, sort, sets, gameplay, entry, offset, limit+1)
		if err != nil {
			return nil, err
		}
	}
	ids := result.IDs
	hasMore := len(ids) > limit
	if hasMore {
		ids = ids[:limit]
	}
	views, err := s.loadCardViews(ctx, ids, lang, true)
	if err != nil {
		return nil, err
	}
	data := []any{}
	for _, id := range ids {
		if v, ok := views[id]; ok {
			delete(v, "oracleId")
			data = append(data, v)
		}
	}
	return json.Marshal(map[string]any{"data": data, "page": page, "limit": limit, "hasMore": hasMore, "total": result.Total})
}

func (s service) searchOrderedCards(ctx context.Context, base searchFilter, matches *cardNameMatches, query, lang, sort string, sets, gameplay, entry bool, offset int64, limit int) (orderedCardIDs, error) {
	buckets := []string{"all"}
	if !entry && !sets && lang != "" {
		if query == "" {
			buckets = []string{"preferred"}
		} else if !gameplay {
			buckets = []string{"preferred", "common", "all"}
		}
	}
	ids := []string{}
	var total int64
	for _, bucket := range buckets {
		if matches != nil && len(matches.IDs) == 0 {
			break
		}
		f := searchFilter{conditions: append([]string{}, base.conditions...), args: append([]any{}, base.args...)}
		rank := "0::integer"
		languageRank := "0::integer"
		from := "card c"
		prefix := ""
		partition := `c.normalized_name,coalesce(lower(c.type_line),''),coalesce(lower(c.mana_cost),'')`
		if lang != "" && bucket != "common" {
			p := f.bind(lang)
			languageRank = "CASE WHEN c.lang=" + p + " THEN 0 WHEN c.lang='en' THEN 1 WHEN c.lang IS NULL THEN 2 ELSE 3 END"
			if bucket == "preferred" {
				f.add("(c.lang=" + p + " OR c.lang='en' OR c.lang IS NULL)")
			}
		}
		if bucket == "common" {
			f.add("c.lang IN ('ph','la','qya','grc','he','sa','ar')")
			languageRank = "CASE c.lang WHEN 'ph' THEN 0 WHEN 'la' THEN 1 WHEN 'qya' THEN 2 WHEN 'grc' THEN 3 WHEN 'he' THEN 4 WHEN 'sa' THEN 5 WHEN 'ar' THEN 6 ELSE 7 END"
		}
		if sets {
			partition = `lower(c.set_code),coalesce(c.collector_number,c.scryfall_id)`
		}
		if matches != nil {
			from += " JOIN unnest(" + f.bind(matches.IDs) + "::varchar[], " + f.bind(matches.Ranks) + "::int[]) AS matched(scryfall_id,rank) ON matched.scryfall_id=c.scryfall_id"
			rank = "matched.rank"
		} else if query != "" {
			prefix = "matched AS MATERIALIZED(" + nameMatchesSQL(&f, query) + "),"
			from += " JOIN matched ON matched.scryfall_id=c.scryfall_id"
			rank = "matched.rank"
		}
		order := searchOrder(sort)
		sql := ""
		if entry {
			f = searchFilter{conditions: append([]string{}, base.conditions...), args: append([]any{}, base.args...)}
			f.add("e.lang=" + f.bind(lang))
			entryOrder := "e.sort_name,e.name"
			switch sort {
			case "name_asc":
				entryOrder = "e.sort_name ASC,e.name ASC"
			case "name_desc":
				entryOrder = "e.sort_name DESC,e.name DESC"
			case "mana_value_asc":
				entryOrder = "e.mana_value ASC NULLS LAST,e.sort_name,e.name"
			case "mana_value_desc":
				entryOrder = "e.mana_value DESC NULLS LAST,e.sort_name,e.name"
			}
			sql = "SELECT c.scryfall_id,count(*) OVER() FROM card_search_entry e JOIN card c ON c.id=e.card_id WHERE " + strings.Join(f.conditions, " AND ") + " ORDER BY " + entryOrder + " LIMIT " + f.bind(limit) + " OFFSET " + f.bind(offset)
		} else {
			where := ""
			if len(f.conditions) > 0 {
				where = " WHERE " + strings.Join(f.conditions, " AND ")
			}
			colors := ""
			if sort == "colors" {
				colors = `,jsonb_array_length(coalesce(c.colors::jsonb,'[]')) AS color_count, (coalesce(c.colors::jsonb,'[]') @> '["W"]') AS has_white,(coalesce(c.colors::jsonb,'[]') @> '["U"]') AS has_blue,(coalesce(c.colors::jsonb,'[]') @> '["B"]') AS has_black,(coalesce(c.colors::jsonb,'[]') @> '["R"]') AS has_red,(coalesce(c.colors::jsonb,'[]') @> '["G"]') AS has_green`
			}
			columns := "c.scryfall_id,c.name,c.mana_value," + rank + " AS search_rank," + languageRank + " AS language_rank" + colors
			sql = "WITH " + prefix + " distinct_cards AS (SELECT DISTINCT ON (" + partition + ") " + columns + " FROM " + from + where + " ORDER BY " + partition + ",search_rank,language_rank,c.scryfall_id,c.name) "
			if matches != nil && offset == 0 && limit == len(matches.IDs) {
				sql += "SELECT scryfall_id,count(*) OVER() FROM distinct_cards ORDER BY " + order
			} else {
				sql += "SELECT p.scryfall_id,t.total FROM (SELECT count(*) AS total FROM distinct_cards) t LEFT JOIN LATERAL(SELECT * FROM distinct_cards ORDER BY " + order + " LIMIT " + f.bind(limit) + " OFFSET " + f.bind(offset) + ") p ON true ORDER BY " + order
			}
		}
		rows, err := s.db.Query(ctx, sql, f.args...)
		if err != nil {
			return orderedCardIDs{}, err
		}
		ids = []string{}
		total = 0
		for rows.Next() {
			var id *string
			if err = rows.Scan(&id, &total); err != nil {
				rows.Close()
				return orderedCardIDs{}, err
			}
			if id != nil {
				ids = append(ids, *id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return orderedCardIDs{}, err
		}
		if total > 0 {
			break
		}
	}
	return orderedCardIDs{IDs: ids, Total: total}, nil
}
