package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func deckReadPath(path string) bool {
	return deckDetailPath(path) || member(path, "/deck-formats|/deck-folders|/decks|/decks/summary")
}
func (s service) deckReads(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) bool {
	if deckDetailPath(r.URL.Path) {
		return s.deckDetail(ctx, w, r, id)
	}
	switch r.URL.Path {
	case "/deck-formats":
		writeJSON(w, 200, map[string]any{"data": []any{map[string]any{"id": "commander", "name": "Commander", "minCards": 100, "maxCards": 100, "hasCommander": true}}})
		return true
	case "/deck-folders":
		rows, err := readObjects(ctx, s.db, `SELECT to_jsonb(f) FROM (SELECT id,name,visibility FROM deck_folder WHERE owner_id=$1 ORDER BY id DESC) f`, id)
		if err != nil {
			return false
		}
		writeJSON(w, 200, map[string]any{"data": rows})
		return true
	case "/decks/summary":
		return s.deckSummary(ctx, w, id)
	default:
		return s.deckList(ctx, w, r, id)
	}
}
func (s service) deckSummary(ctx context.Context, w http.ResponseWriter, id string) bool {
	rows, err := s.db.Query(ctx, `WITH owned AS (SELECT id,folder_id,visibility FROM deck WHERE owner_id=$1),identities AS (SELECT DISTINCT dc.deck_id,color.value AS color FROM owned d JOIN deck_card dc ON dc.deck_id=d.id AND dc.section='commander' JOIN card c ON c.id=dc.card_id CROSS JOIN LATERAL jsonb_array_elements_text(c.color_identity::jsonb) color(value) WHERE color.value IN ('W','U','B','R','G','C')) SELECT 'totals' AS kind,'' AS key,count(*)::int,count(*) FILTER(WHERE visibility='public')::int FROM owned UNION ALL SELECT 'folder',coalesce(folder_id::text,''),count(*)::int,0 FROM owned GROUP BY folder_id UNION ALL SELECT 'color',color,count(*)::int,0 FROM identities GROUP BY color UNION ALL SELECT 'colored_decks','',count(DISTINCT deck_id)::int,0 FROM identities`, id)
	if err != nil {
		return false
	}
	defer rows.Close()
	total, public, colored, sum := 0, 0, 0, 0
	folders, stats := []any{}, []any{}
	colors := map[string]int{}
	for rows.Next() {
		var kind, key string
		var n, p int
		if err = rows.Scan(&kind, &key, &n, &p); err != nil {
			return false
		}
		switch kind {
		case "totals":
			total, public = n, p
		case "folder":
			var folder any
			if key != "" {
				folder = key
			}
			folders = append(folders, map[string]any{"folderId": folder, "count": n})
		case "color":
			colors[key] = n
			sum += n
		case "colored_decks":
			colored = n
		}
	}
	if rows.Err() != nil {
		return false
	}
	if colored > 1 && sum > 0 {
		for _, c := range []string{"W", "U", "B", "R", "G", "C"} {
			stats = append(stats, map[string]any{"color": c, "percentage": int(math.Round(100 * float64(colors[c]) / float64(sum)))})
		}
	}
	writeJSON(w, 200, map[string]any{"total": total, "public": public, "private": total - public, "folders": folders, "manaColorStats": stats})
	return true
}

var cursorID = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
var cursorDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(\.\d{1,6})?$`)

func deckScope(q, color, sort string, bracket ...string) string {
	values := []string{q, color, sort}
	if len(bracket) > 0 && bracket[0] != "all" {
		values = append(values, bracket[0])
	}
	raw, _ := json.Marshal(values)
	v := strings.ReplaceAll(string(raw), "/", `\/`)
	hash := sha256.Sum256([]byte(v))
	return hex.EncodeToString(hash[:])
}
func (s service) deckList(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) bool {
	fail := func(status int, msg string) bool { writeJSON(w, status, map[string]string{"error": msg}); return true }
	q := r.URL.Query()
	folder := q.Get("folderId")
	filterFolder := q.Has("folderId")
	var scopeFolder any = "*"
	f := searchFilter{}
	f.add("d.owner_id=" + f.bind(id))
	if filterFolder {
		if folder == "" || folder == "null" {
			scopeFolder = nil
			f.add("d.folder_id IS NULL")
		} else {
			scopeFolder = folder
			var exists bool
			if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck_folder WHERE id=$1 AND owner_id=$2)`, folder, id).Scan(&exists); err != nil {
				return false
			}
			if !exists {
				return fail(404, "Folder not found.")
			}
			f.add("d.folder_id=" + f.bind(folder))
		}
	}
	limitString := "50"
	if q.Has("limit") {
		limitString = q.Get("limit")
	}
	limit, err := strconv.Atoi(limitString)
	if err != nil || limit < 1 || limit > 100 || strings.Trim(limitString, "0123456789") != "" {
		return fail(400, "Limit must be between 1 and 100.")
	}
	term := strings.TrimSpace(q.Get("q"))
	color, sort, bracket := "all", "updated-desc", "all"
	if q.Has("bracket") {
		bracket = q.Get("bracket")
	}
	if q.Has("color") {
		color = q.Get("color")
	}
	if q.Has("sort") {
		sort = q.Get("sort")
	}
	if utf8.RuneCountInString(term) > 100 || !member(color, "all|W|U|B|R|G|C") || !member(sort, "updated-desc|name-asc|name-desc") || !member(bracket, "all|1|2|3|4|5") {
		return fail(400, "Invalid deck list filters.")
	}
	scope := deckScope(term, color, sort, bracket)
	if term != "" {
		f.add("position(lower(" + f.bind(term) + ") in lower(d.name))>0")
	}
	if color != "all" {
		exists := `EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander' AND jsonb_exists(c.color_identity::jsonb,` + f.bind(color) + "))"
		if color == "C" {
			exists = `(NOT EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=d.id AND dc.section='commander' AND jsonb_array_length(c.color_identity::jsonb)>0) OR ` + exists + ")"
		}
		f.add(exists)
	}
	column, direction, comparison := "d.updated_at", "DESC", "<"
	if sort != "updated-desc" {
		column = `lower(d.name) COLLATE "C"`
	}
	if sort == "name-asc" {
		direction, comparison = "ASC", ">"
	}
	if q.Has("cursor") {
		cursor := q.Get("cursor")
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		var v map[string]any
		if len(cursor) > 1024 || err != nil || json.Unmarshal(raw, &v) != nil {
			return fail(400, "Invalid deck list cursor.")
		}
		cid, _ := v["id"].(string)
		updated, _ := v["updated"].(string)
		owner, _ := v["owner"].(string)
		_, hasFolder := v["folder"]
		if owner == "" || !hasFolder || !cursorID.MatchString(cid) || !cursorDate.MatchString(updated) || strings.HasPrefix(updated, "0000") {
			return fail(400, "Invalid deck list cursor.")
		}
		if _, err = time.Parse("2006-01-02 15:04:05.999999", updated); err != nil {
			return fail(400, "Invalid deck list cursor.")
		}
		cursorScope, _ := v["scope"].(string)
		if cursorScope == "" {
			cursorScope = deckScope("", "all", "updated-desc")
		}
		if cursorScope != scope || owner != id || v["folder"] != scopeFolder {
			return fail(400, "Cursor does not match this deck list.")
		}
		position := updated
		cast := "::timestamp"
		if sort != "updated-desc" {
			var ok bool
			position, ok = v["name"].(string)
			if !ok {
				return fail(400, "Invalid name cursor.")
			}
			cast = "::text"
		}
		f.add("(" + column + ",d.id) " + comparison + " (" + f.bind(position) + cast + "," + f.bind(cid) + ")")
	}
	var brackets map[string]any
	if bracket != "all" {
		candidates, err := s.db.Query(ctx, "SELECT d.id FROM deck d WHERE "+strings.Join(f.conditions, " AND ")+" AND d.is_valid", f.args...)
		if err != nil {
			return false
		}
		ids := []string{}
		for candidates.Next() {
			var candidate string
			if err = candidates.Scan(&candidate); err != nil {
				candidates.Close()
				return false
			}
			ids = append(ids, candidate)
		}
		candidates.Close()
		if candidates.Err() != nil {
			return false
		}
		brackets, err = s.ownedBracketLabels(ctx, ids)
		if err != nil {
			return false
		}
		matches := []string{}
		for candidate, label := range brackets {
			if strconv.Itoa(bracketInt(analysisMap(label)["bracket"])) == bracket {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 0 {
			writeJSON(w, 200, map[string]any{"data": []any{}, "nextCursor": nil})
			return true
		}
		f.add("d.id=ANY(" + f.bind(matches) + "::varchar[]) AND d.is_valid")
	}
	rows, err := readObjects(ctx, s.db, `SELECT to_jsonb(dq) FROM (SELECT d.id,d.name,d.format,d.is_valid,d.visibility,d.slug,d.public_slug,d.creator_user_id,d.likes,d.copies,d.background_name,d.sleeves_name,d.folder_id,lower(d.name) cursor_name,d.updated_at::text cursor_updated,u.card_language FROM deck d JOIN app_user u ON u.id=d.owner_id WHERE `+strings.Join(f.conditions, " AND ")+" ORDER BY "+column+" "+direction+",d.id "+direction+" LIMIT "+f.bind(limit+1)+") dq", f.args...)
	if err != nil {
		return false
	}
	if len(rows) == 0 {
		writeJSON(w, 200, map[string]any{"data": []any{}, "nextCursor": nil})
		return true
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, row["id"].(string))
	}
	commanders, err := readObjects(ctx, s.db, `SELECT jsonb_build_object('deck',dc.deck_id,'card',to_jsonb(c)) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=ANY($1::varchar[]) AND dc.section='commander' ORDER BY dc.id`, ids)
	if err != nil {
		return false
	}
	cardIDs := []string{}
	for _, v := range commanders {
		cardIDs = append(cardIDs, v["card"].(map[string]any)["scryfall_id"].(string))
	}
	lang := deckString(rows[0]["card_language"])
	localized, err := s.loadCardViews(ctx, cardIDs, lang, true)
	if err != nil {
		return false
	}
	canonical := localized
	if lang != "en" {
		canonical, err = s.loadCardViews(ctx, cardIDs, "en", true)
		if err != nil {
			return false
		}
	}
	byDeck := map[string][]any{}
	for _, v := range commanders {
		row := v["card"].(map[string]any)
		cid := row["scryfall_id"].(string)
		card := localized[cid]
		if card == nil {
			card = cardView(row)
		}
		delete(card, "faceStats")
		card["commanderLegal"] = row["commander_legal"]
		card["legalities"] = phpArray(row["legalities"])
		if english := canonical[cid]; english != nil {
			card["typeLine"] = english["typeLine"]
			faces, _ := card["cardFaces"].([]any)
			ef, _ := english["cardFaces"].([]any)
			for i, face := range faces {
				if i < len(ef) {
					face.(map[string]any)["typeLine"] = ef[i].(map[string]any)["typeLine"]
				}
			}
		}
		did := v["deck"].(string)
		byDeck[did] = append(byDeck[did], card)
	}
	if brackets == nil {
		validIDs := []string{}
		for _, row := range rows {
			if row["is_valid"] == true {
				validIDs = append(validIDs, deckString(row["id"]))
			}
		}
		brackets, err = s.ownedBracketLabels(ctx, validIDs)
		if err != nil {
			return false
		}
	}
	data := []any{}
	for _, row := range rows {
		v := project(row, "id name format is_valid:valid visibility slug public_slug:publicSlug creator_user_id:creatorUserId likes copies background_name:backgroundName sleeves_name:sleevesName folder_id:folderId")
		v["canonicalPath"] = nil
		if slug, ok := row["public_slug"].(string); ok {
			v["canonicalPath"] = "/community/decks/" + slug + "/"
		}
		did := row["id"].(string)
		v["commanders"] = []any{}
		if list, ok := byDeck[did]; ok {
			v["commanders"] = list
		}
		v["bracket"] = nil
		if row["is_valid"] == true {
			v["bracket"] = brackets[did]
		}
		data = append(data, v)
	}
	var next any
	if more && len(rows) > 0 {
		last := rows[len(rows)-1]
		raw, _ := json.Marshal(map[string]any{"owner": id, "folder": scopeFolder, "updated": last["cursor_updated"], "id": last["id"], "name": last["cursor_name"], "scope": scope})
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	writeJSON(w, 200, map[string]any{"data": data, "nextCursor": next})
	return true
}
