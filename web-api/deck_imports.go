package main

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math/rand"
	"net/http"
	"regexp"
	"strings"
)

type previewEntry struct {
	decklistEntry
	Line     int            `json:"line"`
	Resolved bool           `json:"resolved"`
	Card     map[string]any `json:"card"`
	raw      map[string]any
}

func importCandidates(ctx context.Context, q queryer, entry decklistEntry, lang string, legal bool) (map[string]any, error) {
	pick := func(rows []map[string]any) map[string]any {
		eligible := []map[string]any{}
		for _, r := range rows {
			if legal && cardView(r)["commanderLegal"] != true {
				continue
			}
			eligible = append(eligible, r)
		}
		if lang == "" {
			if len(eligible) > 0 {
				return eligible[0]
			}
			return nil
		}
		for _, l := range []string{lang, "en"} {
			matches := []map[string]any{}
			for _, r := range eligible {
				cl := strings.ToLower(strings.TrimSpace(deckString(r["lang"])))
				if cl == "" {
					cl = "en"
				}
				status := strings.ToLower(strings.TrimSpace(deckString(r["image_status"])))
				if cl == l && status != "missing" && status != "placeholder" {
					matches = append(matches, r)
				}
			}
			if len(matches) > 0 {
				return matches[rand.Intn(len(matches))]
			}
		}
		return nil
	}
	if entry.SetCode != nil && entry.CollectorNumber != nil {
		rows, err := readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE set_code=$1 AND collector_number=$2`, *entry.SetCode, *entry.CollectorNumber)
		if err != nil {
			return nil, err
		}
		if c := pick(rows); c != nil {
			return c, nil
		}
	}
	name := strings.ToLower(strings.TrimSpace(deckHandleSpace.ReplaceAllString(entry.Name, " ")))
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE normalized_name=$1`, name)
	if err != nil || len(rows) > 0 {
		return pick(rows), err
	}
	locale := func() ([]map[string]any, error) {
		return readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE c.scryfall_id IN (SELECT l.print_scryfall_id FROM card_print_locale l WHERE ($2='' OR l.lang=$2) AND (lower(coalesce(l.name,''))=$1 OR lower(coalesce(l.printed_name,''))=$1)) ORDER BY commander_legal DESC,normalized_name,set_code,collector_number`, name, lang)
	}
	if lang != "" {
		rows, err = locale()
		if err != nil || len(rows) > 0 {
			return pick(rows), err
		}
	}
	rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE normalized_name IN (SELECT normalized_name FROM card WHERE lower(printed_name)=$1) ORDER BY commander_legal DESC,normalized_name,set_code,collector_number`, name)
	if err != nil || len(rows) > 0 {
		return pick(rows), err
	}
	if lang == "" {
		rows, err = locale()
		if err != nil || len(rows) > 0 {
			return pick(rows), err
		}
	}
	rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE normalized_name LIKE $1 OR normalized_name LIKE $2 OR lower(flavor_name)=$3 ORDER BY CASE WHEN normalized_name LIKE $1 OR normalized_name LIKE $2 THEN 0 ELSE 1 END,commander_legal DESC,normalized_name,set_code,collector_number`, name+" // %", "% // "+name, name)
	return pick(rows), err
}

var legendaryWord = regexp.MustCompile(`\blegendary\b`)
var vehicleWord = regexp.MustCompile(`\bvehicle\b`)
var spacecraftWord = regexp.MustCompile(`\bspacecraft\b`)

func commanderCandidate(c map[string]any) bool {
	typ := strings.ToLower(deckString(c["type_line"]))
	oracle := strings.ToLower(deckString(c["oracle_text"]))
	if strings.Contains(typ, "legendary") && strings.Contains(typ, "creature") || strings.Contains(oracle, "can be your commander") {
		return true
	}
	front := strings.Split(typ, "//")[0]
	power, toughness := c["power"], c["toughness"]
	if faces, ok := c["card_faces"].([]any); ok && len(faces) > 0 {
		if f, ok := faces[0].(map[string]any); ok {
			if v := f["type_line"]; v != nil {
				front = strings.ToLower(deckString(v))
			} else if v = f["typeLine"]; v != nil {
				front = strings.ToLower(deckString(v))
			}
			if f["power"] != nil {
				power = f["power"]
			}
			if f["toughness"] != nil {
				toughness = f["toughness"]
			}
		}
	}
	return legendaryWord.MatchString(front) && (vehicleWord.MatchString(front) || spacecraftWord.MatchString(front) && strings.TrimSpace(deckString(power)) != "" && strings.TrimSpace(deckString(toughness)) != "")
}
func decklistSummary(format string, parsed, total, resolved int, counts map[string]int) map[string]any {
	return map[string]any{"format": format, "parsedCards": parsed, "totalCards": total, "resolvedCards": resolved, "importedCards": resolved, "missingCards": total - resolved, "commanderCount": counts["commander"], "mainCount": counts["main"], "sideboardCount": counts["sideboard"], "maybeboardCount": counts["maybeboard"], "playableTotal": counts["commander"] + counts["main"]}
}
func buildDeckPreview(ctx context.Context, q queryer, entries []decklistEntry, format, lang string, legal, infer bool) ([]previewEntry, []any, map[string]any, error) {
	result := []previewEntry{}
	missing := []any{}
	total, resolved := 0, 0
	for i, e := range entries {
		total += e.Quantity
		c, err := importCandidates(ctx, q, e, lang, legal)
		if err != nil {
			return nil, nil, nil, err
		}
		p := previewEntry{decklistEntry: e, Line: i + 1, Resolved: c != nil, raw: c}
		if c != nil {
			p.Card = cardView(c)
			resolved += e.Quantity
		} else {
			missing = append(missing, map[string]any{"name": e.Name, "quantity": e.Quantity, "section": e.Section, "setCode": e.SetCode, "collectorNumber": e.CollectorNumber, "line": i + 1, "rawLine": e.RawLine, "reason": "not_found"})
		}
		result = append(result, p)
	}
	if infer && len(result) > 0 {
		explicit := false
		for _, e := range result {
			if e.Section == "commander" {
				explicit = true
			}
		}
		if !explicit {
			indexes := []int{}
			if format == "plain" || format == "moxfield" {
				indexes = append(indexes, len(result)-1)
			}
			if format == "moxfield" && len(result) > 1 {
				indexes = append(indexes, 0)
			}
			candidates := []int{}
			for _, i := range indexes {
				e := result[i]
				if e.Resolved && e.Section == "main" && e.Quantity == 1 && commanderCandidate(e.raw) && (format != "moxfield" || e.SetCode != nil && e.CollectorNumber != nil) {
					candidates = append(candidates, i)
				}
			}
			if len(candidates) == 1 {
				result[candidates[0]].Section = "commander"
			}
		}
	}
	counts := map[string]int{}
	for _, e := range result {
		counts[e.Section] += e.Quantity
	}
	return result, missing, decklistSummary(format, len(entries), total, resolved, counts), nil
}
func (s service) previewDecklist(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	payload := map[string]any{}
	json.NewDecoder(r.Body).Decode(&payload)
	list := deckString(payload["decklist"])
	format, err := decklistFormat(payload["format"], list, true)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	entries := parseDecklist(list)
	result, missing, summary, err := buildDeckPreview(ctx, s.db, entries, format, "", false, true)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	warnings := []string{}
	if len(entries) == 0 {
		warnings = append(warnings, "Decklist is empty or invalid.")
	}
	if summary["commanderCount"] == 0 {
		warnings = append(warnings, "No commander section was detected.")
	}
	writeJSON(w, 200, map[string]any{"format": format, "entries": result, "summary": summary, "missingCards": missing, "warnings": warnings})
}
func importDeckRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return method == "POST" && len(p) == 3 && p[0] == "decks" && p[2] == "import"
}
func selectedImportCommanders(ctx context.Context, q queryer, p map[string]any) ([]map[string]any, error) {
	entries, err := deckCardEntries(p["commanders"])
	if err != nil {
		entries, err = deckCardEntries(p["commanderScryfallIds"])
		if err == nil {
			for i, v := range entries {
				entries[i] = map[string]any{"scryfallId": v}
			}
		} else {
			entries = []any{}
			if v, ok := p["commander"].(map[string]any); ok {
				entries = append(entries, v)
			} else if id := strings.TrimSpace(deckString(p["commanderScryfallId"])); id != "" {
				entries = append(entries, map[string]any{"scryfallId": id})
			}
		}
	}
	result := []map[string]any{}
	seen := map[string]bool{}
	for _, v := range entries {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		id, err := resolveDeckCard(ctx, q, m)
		if err != nil {
			return nil, cardFailure(404, "Commander card not found.")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		c, err := readObject(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE id=$1`, id)
		if err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	if len(result) > 2 {
		return nil, cardFailure(400, "Commander decks can use at most two commanders.")
	}
	return result, nil
}
func importCardNames(c map[string]any) map[string]bool {
	names := map[string]bool{}
	add := func(v any) {
		s := deckString(v)
		for _, n := range append([]string{s}, strings.Split(s, "//")...) {
			n = strings.ToLower(strings.TrimSpace(deckHandleSpace.ReplaceAllString(n, " ")))
			if n != "" {
				names[n] = true
			}
		}
	}
	for _, key := range []string{"name", "printed_name", "flavor_name"} {
		add(c[key])
	}
	if faces, ok := c["card_faces"].([]any); ok {
		for _, v := range faces {
			if f, ok := v.(map[string]any); ok {
				for _, key := range []string{"name", "printed_name", "printedName"} {
					add(f[key])
				}
			}
		}
	}
	return names
}
func matchesImportCommander(c map[string]any, selected []map[string]any) map[string]any {
	names := importCardNames(c)
	for _, v := range selected {
		if v["normalized_name"] == c["normalized_name"] {
			return v
		}
		for n := range importCardNames(v) {
			if names[n] {
				return v
			}
		}
	}
	return nil
}
func missingDeckNames(missing []any) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, v := range missing {
		n := deckString(v.(map[string]any)["name"])
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	return names
}
func (s service) importDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	fail := func(err error) {
		if e, ok := err.(*deckCardError); ok {
			body := map[string]string{"error": e.message}
			if e.code != "" {
				body["code"] = e.code
			}
			writeJSON(w, e.status, body)
			return
		}
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	deck, err := readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE id=$1 AND owner_id=$2 FOR UPDATE`, id, owner)
	if err == pgx.ErrNoRows {
		fail(cardFailure(404, "Deck not found."))
		return
	}
	if err != nil {
		fail(err)
		return
	}
	versionID, err := activeVersionForWrite(ctx, tx, id, r)
	if err != nil {
		fail(err)
		return
	}
	before, err := readVersionCards(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	payload := map[string]any{}
	json.NewDecoder(r.Body).Decode(&payload)
	list := deckString(payload["decklist"])
	format, err := decklistFormat(payload["format"], list, true)
	if err != nil {
		fail(err)
		return
	}
	entries := parseDecklist(list)
	if len(entries) == 0 {
		fail(cardFailure(400, "Decklist is empty or invalid."))
		return
	}
	selected, err := selectedImportCommanders(ctx, tx, payload)
	if err != nil {
		fail(err)
		return
	}
	var lang string
	if err = tx.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, owner).Scan(&lang); err != nil {
		fail(err)
		return
	}
	preview, missing, _, err := buildDeckPreview(ctx, tx, entries, format, lang, true, len(selected) == 0)
	if err != nil {
		fail(err)
		return
	}
	conflicts := []string{}
	seen := map[string]bool{}
	for _, e := range preview {
		if len(selected) > 0 && e.Section == "commander" && e.Resolved && matchesImportCommander(e.raw, selected) == nil {
			cid := deckString(e.raw["id"])
			if !seen[cid] {
				seen[cid] = true
				conflicts = append(conflicts, e.Name)
			}
		}
	}
	if len(conflicts) > 0 {
		fail(cardFailure(400, "Selected commanders do not match the decklist commander section: "+strings.Join(conflicts, ", ")+". Update the selection or the decklist and import again."))
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM deck_card WHERE deck_id=$1`, id); err != nil {
		fail(err)
		return
	}
	editor := deckCardEditor{ctx: ctx, tx: tx, id: id}
	imported := map[string]bool{}
	for _, e := range preview {
		if !e.Resolved {
			continue
		}
		card := deckString(e.raw["id"])
		if selectedCard := matchesImportCommander(e.raw, selected); selectedCard != nil && !imported[deckString(selectedCard["id"])] {
			cid := deckString(selectedCard["id"])
			if err = editor.add(cid, "commander", 1); err != nil {
				fail(err)
				return
			}
			imported[cid] = true
			if e.Quantity > 1 && e.Section != "commander" {
				err = editor.add(card, e.Section, e.Quantity-1)
			}
		} else if len(selected) == 0 || e.Section != "commander" {
			err = editor.add(card, e.Section, e.Quantity)
		}
		if err != nil {
			fail(err)
			return
		}
	}
	for _, c := range selected {
		cid := deckString(c["id"])
		if !imported[cid] {
			if err = editor.add(cid, "commander", 1); err != nil {
				fail(err)
				return
			}
		}
	}
	after, err := readVersionCards(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	if err = recordActiveVersionChange(ctx, tx, id, versionID, "import", before, after); err != nil {
		fail(err)
		return
	}
	valid, err := importDeckValid(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	deck, err = refreshImportedDeck(ctx, tx, deck, valid)
	if err != nil {
		fail(err)
		return
	}
	out, err := s.buildDeckPayload(ctx, tx, deck, lang)
	if err != nil {
		fail(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	s.communityCache.invalidateRevision()
	counts := map[string]int{}
	total, miss := 0, 0
	for _, l := range editor.lines {
		counts[l.Section] += l.Quantity
		total += l.Quantity
	}
	for _, v := range missing {
		miss += v.(map[string]any)["quantity"].(int)
	}
	writeJSON(w, 200, map[string]any{"format": format, "deck": out, "missing": missingDeckNames(missing), "summary": decklistSummary(format, len(entries), total+miss, total, counts), "missingCards": missing})
}
func refreshImportedDeck(ctx context.Context, tx pgx.Tx, deck map[string]any, valid bool) (map[string]any, error) {
	id := deckString(deck["id"])
	slug := deck["public_slug"]
	if deck["visibility"] == "public" {
		var names string
		if err := tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, id).Scan(&names); err != nil {
			return nil, err
		}
		suffix := id[len(id)-8:]
		if old, ok := slug.(string); ok && old != "" {
			parts := strings.Split(old, "-")
			suffix = parts[len(parts)-1]
		}
		slug = deckSlug(names, deckString(deck["name"]), deckString(deck["format"]), suffix)
	}
	return readObject(ctx, tx, `UPDATE deck SET is_valid=$2,public_slug=$3,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 RETURNING to_jsonb(deck)`, id, valid, slug)
}
