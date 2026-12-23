package main

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func cardVersionPath(path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return path == "/cards/resolve" || (len(p) == 3 && p[0] == "cards" && p[2] == "printings")
}
func (s service) cardVersions(ctx context.Context, w http.ResponseWriter, r *http.Request) bool {
	lang := ""
	if r.URL.Query().Has("lang") {
		lang = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return true
		}
	}
	if r.URL.Path == "/cards/resolve" {
		return s.resolveCard(ctx, w, r, lang)
	}
	id := strings.Split(r.URL.Path, "/")[2]
	var name string
	err := s.db.QueryRow(ctx, `SELECT normalized_name FROM card WHERE scryfall_id=$1`, id).Scan(&name)
	if err != nil {
		if err.Error() == "no rows in result set" {
			writeJSON(w, 404, map[string]string{"error": "Card not found."})
			return true
		}
		return false
	}
	preferred := lang
	if preferred == "" {
		preferred = "en"
	}
	rows, err := readObjects(ctx, s.db, `SELECT to_jsonb(c) FROM (SELECT scryfall_id,lang,name,set_code,collector_number FROM card WHERE normalized_name=$1 AND lower(coalesce(image_status,'')) NOT IN ('missing','placeholder') AND (coalesce(nullif(lower(btrim(lang)),''),'en') IN ($2,'en','ph','la','qya','grc','he','sa','ar'))) c ORDER BY c.set_code,c.collector_number`, name, preferred)
	if err != nil {
		return false
	}
	hasPreferred := false
	for _, row := range rows {
		if row["lang"] == preferred {
			hasPreferred = true
		}
	}
	if !hasPreferred {
		preferred = "en"
	}
	selected := []map[string]any{}
	for _, row := range rows {
		l, _ := row["lang"].(string)
		if l == "" {
			l = "en"
		}
		if l == preferred || strings.Contains("|ph|la|qya|grc|he|sa|ar|", "|"+l+"|") {
			selected = append(selected, row)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		for _, key := range []string{"name", "set_code", "collector_number"} {
			a, _ := selected[i][key].(string)
			b, _ := selected[j][key].(string)
			if cmp := phpStringCompare(a, b); cmp != 0 {
				return cmp < 0
			}
		}
		return false
	})
	ids := []string{}
	for _, row := range selected {
		ids = append(ids, row["scryfall_id"].(string))
	}
	views, err := s.loadCardViews(ctx, ids, lang, true)
	if err != nil {
		return false
	}
	data := []any{}
	for _, id := range ids {
		if v, ok := views[id]; ok {
			data = append(data, v)
		}
	}
	writeJSON(w, 200, map[string]any{"scryfallId": id, "data": data})
	return true
}
func (s service) resolveCard(ctx context.Context, w http.ResponseWriter, r *http.Request, lang string) bool {
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("scryfallId"))
	set := strings.ToLower(strings.TrimSpace(q.Get("setCode")))
	collector := strings.TrimSpace(q.Get("collectorNumber"))
	name := strings.ToLower(strings.Join(strings.Fields(q.Get("name")), " "))
	sql := ""
	args := []any{}
	switch {
	case id != "":
		sql = `SELECT to_jsonb(c) FROM card c WHERE scryfall_id=$1`
		args = []any{id}
	case set != "" && collector != "":
		sql = `SELECT to_jsonb(c) FROM card c WHERE set_code=$1 AND collector_number=$2`
		args = []any{set, collector}
	case name != "":
		sql = `SELECT to_jsonb(c) FROM card c WHERE normalized_name=$1`
		args = []any{name}
	default:
		writeJSON(w, 404, map[string]string{"error": "Card not found."})
		return true
	}
	rows, err := readObjects(ctx, s.db, sql, args...)
	if err != nil {
		return false
	}
	if id == "" && !(set != "" && collector != "") && name != "" && len(rows) == 0 {
		rows, err = readObjects(ctx, s.db, `SELECT to_jsonb(c) FROM card c WHERE lower(printed_name)=$1 ORDER BY commander_legal DESC,normalized_name,set_code,collector_number`, name)
		if err != nil {
			return false
		}
		if len(rows) == 0 {
			rows, err = readObjects(ctx, s.db, `SELECT to_jsonb(c) FROM card c WHERE normalized_name LIKE $1 OR normalized_name LIKE $2 ORDER BY commander_legal DESC,normalized_name LIMIT 1`, name+" // %", "% // "+name)
			if err != nil {
				return false
			}
		}
		if len(rows) == 0 {
			rows, err = readObjects(ctx, s.db, `SELECT to_jsonb(c) FROM card c WHERE lower(flavor_name)=$1 ORDER BY commander_legal DESC,normalized_name LIMIT 1`, name)
			if err != nil {
				return false
			}
		}
	}
	if len(rows) == 0 {
		writeJSON(w, 404, map[string]string{"error": "Card not found."})
		return true
	}
	if id == "" && set != "" && collector != "" && lang != "" {
		selected := rows[0]
		for _, row := range rows {
			if row["lang"] == "en" {
				selected = row
				break
			}
		}
		for _, row := range rows {
			if row["lang"] == lang {
				selected = row
				break
			}
		}
		rows = []map[string]any{selected}
	}
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, row["scryfall_id"].(string))
	}
	views, err := s.loadCardViews(ctx, ids, lang, false)
	if err != nil {
		return false
	}
	data := []any{}
	for _, id := range ids {
		if v, ok := views[id]; ok {
			data = append(data, v)
		}
	}
	if len(data) == 1 {
		writeJSON(w, 200, map[string]any{"card": data[0]})
	} else if len(data) > 1 {
		writeJSON(w, 409, map[string]any{"error": "Card resolution is ambiguous.", "matches": data})
	} else {
		writeJSON(w, 404, map[string]string{"error": "Card not found."})
	}
	return true
}

func phpStringCompare(a, b string) int {
	x, ex := strconv.ParseFloat(a, 64)
	y, ey := strconv.ParseFloat(b, 64)
	if ex == nil && ey == nil {
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return 0
	}
	return strings.Compare(a, b)
}
