package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func deckCardRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(p) < 3 || p[0] != "decks" || p[1] == "" {
		return false
	}
	if p[2] == "commanders" {
		return len(p) == 3 && method == http.MethodPut
	}
	if p[2] != "cards" {
		return false
	}
	switch len(p) {
	case 3:
		return method == http.MethodPost || method == http.MethodPatch
	case 4:
		return method == http.MethodPatch || method == http.MethodDelete
	case 5:
		return p[4] == "printings" && method == http.MethodGet || p[4] == "printing" && method == http.MethodPatch || p[4] == "move" && method == http.MethodPost
	}
	return false
}

func (e *deckCardEditor) move(id string, payload map[string]any) error {
	i := e.find(id)
	if i < 0 {
		return cardFailure(404, "Deck card not found.")
	}
	section, err := deckCardSection(payload["section"])
	if err != nil {
		return err
	}
	line := e.lines[i]
	quantity := deckQuantity(payload["quantity"])
	if quantity < 1 || quantity > line.Quantity {
		return cardFailure(400, "Invalid quantity to move.")
	}
	if section == line.Section {
		return nil
	}
	if section == "commander" {
		count := 0
		for _, candidate := range e.lines {
			if candidate.Section == "commander" {
				count += candidate.Quantity
			}
		}
		if quantity != 1 || count >= 2 {
			return cardFailure(400, "Commander decks can use at most two commanders.")
		}
	}
	if quantity == line.Quantity {
		return e.edit(id, map[string]any{"section": section}, false)
	}
	line.Quantity -= quantity
	if err = e.save(i, line); err != nil {
		return err
	}
	return e.add(line.CardID, section, quantity)
}

type deckCardError struct {
	status  int
	message string
	matches []any
	code    string
}

func (e *deckCardError) Error() string { return e.message }
func cardFailure(status int, message string) error {
	return &deckCardError{status: status, message: message}
}

type deckLine struct {
	ID, CardID, Section string
	Quantity            int
}
type deckCardEditor struct {
	ctx   context.Context
	tx    pgx.Tx
	id    string
	lines []deckLine
}

func (e *deckCardEditor) find(id string) int {
	for i, l := range e.lines {
		if l.ID == id {
			return i
		}
	}
	return -1
}
func (e *deckCardEditor) match(card, section string) int {
	for i, l := range e.lines {
		if l.CardID == card && l.Section == section {
			return i
		}
	}
	return -1
}
func (e *deckCardEditor) save(i int, line deckLine) error {
	_, err := e.tx.Exec(e.ctx, `UPDATE deck_card SET card_id=$2,quantity=$3,section=$4,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, line.ID, line.CardID, max(1, line.Quantity), line.Section)
	if err == nil {
		line.Quantity = max(1, line.Quantity)
		e.lines[i] = line
	}
	return err
}
func (e *deckCardEditor) remove(i int) error {
	_, err := e.tx.Exec(e.ctx, `DELETE FROM deck_card WHERE id=$1`, e.lines[i].ID)
	if err == nil {
		e.lines = append(e.lines[:i], e.lines[i+1:]...)
	}
	return err
}
func (e *deckCardEditor) add(card, section string, quantity int) error {
	if i := e.match(card, section); i >= 0 {
		line := e.lines[i]
		line.Quantity += quantity
		return e.save(i, line)
	}
	id, err := deckUUID()
	if err != nil {
		return err
	}
	line := deckLine{id, card, section, max(1, quantity)}
	_, err = e.tx.Exec(e.ctx, `INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,$4,$5,now() AT TIME ZONE 'UTC')`, id, e.id, card, line.Quantity, section)
	if err == nil {
		e.lines = append(e.lines, line)
	}
	return err
}
func deckQuantity(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case bool:
		if x {
			return 1
		}
	case string:
		n, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return int(n)
	case []any:
		return min(1, len(x))
	case map[string]any:
		return min(1, len(x))
	}
	return 0
}
func deckCardSection(v any) (string, error) {
	section := deckString(v)
	switch section {
	case "commander", "main", "sideboard", "maybeboard":
		return section, nil
	}
	return "", cardFailure(400, "section must be commander, main, sideboard, or maybeboard.")
}
func (e *deckCardEditor) edit(id string, p map[string]any, bulk bool) error {
	i := e.find(id)
	if i < 0 {
		return cardFailure(404, "Deck card not found.")
	}
	line := e.lines[i]
	if q, ok := p["quantity"]; ok && bulk && deckQuantity(q) <= 0 {
		return e.remove(i)
	}
	if p["quantity"] != nil {
		line.Quantity = max(1, deckQuantity(p["quantity"]))
	}
	if p["section"] != nil {
		section, err := deckCardSection(p["section"])
		if err != nil {
			return err
		}
		if section != line.Section {
			if j := e.match(line.CardID, section); j >= 0 {
				target := e.lines[j]
				target.Quantity += line.Quantity
				if err = e.save(j, target); err != nil {
					return err
				}
				return e.remove(i)
			}
			line.Section = section
		}
	}
	if p["quantity"] != nil || line.Section != e.lines[i].Section {
		return e.save(i, line)
	}
	return nil
}
func resolveDeckCard(ctx context.Context, q queryer, p map[string]any) (string, error) {
	id := strings.TrimSpace(deckString(p["scryfallId"]))
	set := strings.ToLower(strings.TrimSpace(deckString(p["setCode"])))
	collector := strings.TrimSpace(deckString(p["collectorNumber"]))
	name := strings.ToLower(strings.TrimSpace(deckHandleSpace.ReplaceAllString(deckString(p["name"]), " ")))
	var rows []map[string]any
	var err error
	switch {
	case id != "":
		rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE scryfall_id=$1`, id)
	case set != "" && collector != "":
		rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE set_code=$1 AND collector_number=$2`, set, collector)
	case name != "":
		rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE normalized_name=$1`, name)
		if err == nil && len(rows) == 0 {
			rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE lower(printed_name)=$1 ORDER BY commander_legal DESC,normalized_name,set_code,collector_number`, name)
		}
		if err == nil && len(rows) == 0 {
			rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE normalized_name LIKE $1 OR normalized_name LIKE $2 ORDER BY commander_legal DESC,normalized_name LIMIT 1`, name+" // %", "% // "+name)
		}
		if err == nil && len(rows) == 0 {
			rows, err = readObjects(ctx, q, `SELECT to_jsonb(c) FROM card c WHERE lower(flavor_name)=$1 ORDER BY commander_legal DESC,normalized_name LIMIT 1`, name)
		}
	}
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", cardFailure(404, "Card not found.")
	}
	if len(rows) > 1 {
		matches := []any{}
		for _, r := range rows {
			matches = append(matches, cardView(r))
		}
		return "", &deckCardError{status: 409, message: "Card resolution is ambiguous.", matches: matches}
	}
	return rows[0]["id"].(string), nil
}
func deckCardEntries(v any) ([]any, error) {
	switch x := v.(type) {
	case []any:
		return x, nil
	case map[string]any:
		result := []any{}
		keys := []string{}
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			result = append(result, x[k])
		}
		return result, nil
	}
	return nil, cardFailure(400, "cards must be an array.")
}
func (e *deckCardEditor) commanders(entries []any) error {
	if len(entries) > 2 {
		return cardFailure(400, "Commander decks can use at most two commanders.")
	}
	desired := []string{}
	seen := map[string]bool{}
	for _, v := range entries {
		p, ok := v.(map[string]any)
		if !ok {
			continue
		}
		var card string
		var err error
		if i := e.find(deckString(p["deckCardId"])); i >= 0 {
			card = e.lines[i].CardID
		} else {
			card, err = resolveDeckCard(e.ctx, e.tx, p)
			if err != nil {
				return err
			}
		}
		if !seen[card] {
			seen[card] = true
			desired = append(desired, card)
		}
	}
	existing := append([]deckLine(nil), e.lines...)
	for _, line := range existing {
		if line.Section != "commander" {
			continue
		}
		i := e.find(line.ID)
		if seen[line.CardID] {
			line.Quantity = 1
			if err := e.save(i, line); err != nil {
				return err
			}
			continue
		}
		if err := e.add(line.CardID, "main", line.Quantity); err != nil {
			return err
		}
		if err := e.remove(e.find(line.ID)); err != nil {
			return err
		}
	}
	for _, card := range desired {
		if e.match(card, "commander") >= 0 {
			continue
		}
		i := e.match(card, "main")
		if i >= 0 {
			line := e.lines[i]
			if line.Quantity == 1 {
				line.Section = "commander"
				if err := e.save(i, line); err != nil {
					return err
				}
				continue
			}
			line.Quantity--
			if err := e.save(i, line); err != nil {
				return err
			}
		}
		if err := e.add(card, "commander", 1); err != nil {
			return err
		}
	}
	return nil
}
func (e *deckCardEditor) printing(id string, p map[string]any) error {
	i := e.find(id)
	if i < 0 {
		return cardFailure(404, "Deck card not found.")
	}
	line := e.lines[i]
	target := strings.TrimSpace(deckString(p["scryfallId"]))
	if target == "" {
		return cardFailure(400, "scryfallId is required.")
	}
	var card string
	var equivalent bool
	err := e.tx.QueryRow(e.ctx, `SELECT t.id,t.normalized_name=s.normalized_name FROM card t CROSS JOIN card s WHERE t.scryfall_id=$1 AND s.id=$2`, target, line.CardID).Scan(&card, &equivalent)
	if err == pgx.ErrNoRows {
		return cardFailure(404, "Print version not found.")
	}
	if err != nil {
		return err
	}
	if !equivalent {
		return cardFailure(422, "Selected print version does not match this card.")
	}
	if j := e.match(card, line.Section); j >= 0 && j != i {
		merged := e.lines[j]
		merged.Quantity += line.Quantity
		if err = e.save(j, merged); err != nil {
			return err
		}
		return e.remove(i)
	}
	line.CardID = card
	return e.save(i, line)
}
func (e *deckCardEditor) printings(id, lang string) ([]any, error) {
	i := e.find(id)
	if i < 0 {
		return nil, cardFailure(404, "Deck card not found.")
	}
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		lang = "en"
	}
	rows, err := readObjects(e.ctx, e.tx, `SELECT to_jsonb(c) FROM card c WHERE normalized_name=(SELECT normalized_name FROM card WHERE id=$1) AND lower(btrim(coalesce(image_status,''))) NOT IN ('missing','placeholder') AND coalesce(nullif(lower(btrim(lang)),''),'en') IN ($2,'en','ph','la','qya','grc','he','sa','ar') ORDER BY set_code,collector_number`, e.lines[i].CardID, lang)
	if err != nil {
		return nil, err
	}
	preferred := false
	for _, r := range rows {
		if strings.ToLower(strings.TrimSpace(deckString(r["lang"]))) == lang {
			preferred = true
		}
	}
	if !preferred {
		lang = "en"
	}
	selected := []map[string]any{}
	for _, r := range rows {
		l := strings.ToLower(strings.TrimSpace(deckString(r["lang"])))
		if l == "" {
			l = "en"
		}
		if l == lang || member(l, "ph|la|qya|grc|he|sa|ar") {
			selected = append(selected, r)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		for _, k := range []string{"name", "set_code", "collector_number"} {
			if c := phpStringCompare(deckString(selected[i][k]), deckString(selected[j][k])); c != 0 {
				return c < 0
			}
		}
		return false
	})
	data := []any{}
	for _, r := range selected {
		data = append(data, cardView(r))
	}
	return data, nil
}
func (s service) mutateDeckCards(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	fail := func(err error) {
		var e *deckCardError
		if errors.As(err, &e) {
			body := map[string]any{"error": e.message}
			if e.matches != nil {
				body["matches"] = e.matches
			}
			if e.code != "" {
				body["code"] = e.code
			}
			writeJSON(w, e.status, body)
			return
		}
		log.Printf("deck cards: %v", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	p := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	id := p[1]
	tx, err := s.db.Begin(ctx)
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
	rows, err := tx.Query(ctx, `SELECT id,card_id,section,quantity FROM deck_card WHERE deck_id=$1 ORDER BY id`, id)
	if err != nil {
		fail(err)
		return
	}
	editor := deckCardEditor{ctx: ctx, tx: tx, id: id}
	for rows.Next() {
		var line deckLine
		if err = rows.Scan(&line.ID, &line.CardID, &line.Section, &line.Quantity); err != nil {
			rows.Close()
			fail(err)
			return
		}
		editor.lines = append(editor.lines, line)
	}
	rows.Close()
	if rows.Err() != nil {
		fail(rows.Err())
		return
	}
	var lang string
	if err = tx.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, owner).Scan(&lang); err != nil {
		fail(err)
		return
	}
	if r.Method == http.MethodGet {
		data, err := editor.printings(p[3], lang)
		if err != nil {
			fail(err)
			return
		}
		writeJSON(w, 200, map[string]any{"deckCardId": p[3], "data": data})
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
	if json.NewDecoder(r.Body).Decode(&payload) != nil || payload == nil {
		payload = map[string]any{}
	}
	status := 200
	printing := len(p) == 5 && p[4] == "printing"
	switch {
	case len(p) == 5 && p[4] == "move":
		err = editor.move(p[3], payload)
	case printing:
		err = editor.printing(p[3], payload)
	case p[2] == "commanders":
		var entries []any
		entries, err = deckCardEntries(payload["cards"])
		if err == nil {
			err = editor.commanders(entries)
		}
	case r.Method == http.MethodPost:
		section := "main"
		if payload["section"] != nil {
			section, err = deckCardSection(payload["section"])
		}
		if err == nil {
			var card string
			card, err = resolveDeckCard(ctx, tx, payload)
			if err == nil {
				quantity := 1
				if payload["quantity"] != nil {
					quantity = deckQuantity(payload["quantity"])
				}
				err = editor.add(card, section, quantity)
			}
		}
		status = 201
	case r.Method == http.MethodDelete:
		i := editor.find(p[3])
		if i < 0 {
			err = cardFailure(404, "Deck card not found.")
		} else {
			err = editor.remove(i)
		}
	case len(p) == 4:
		err = editor.edit(p[3], payload, false)
	default:
		var entries []any
		entries, err = deckCardEntries(payload["cards"])
		if err == nil {
			for _, v := range entries {
				entry, ok := v.(map[string]any)
				if !ok {
					continue
				}
				if err = editor.edit(deckString(entry["deckCardId"]), entry, true); err != nil {
					break
				}
			}
		}
	}
	if err != nil {
		fail(err)
		return
	}
	after, err := readVersionCards(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	if err = recordActiveVersionChange(ctx, tx, id, versionID, "edit", before, after); err != nil {
		fail(err)
		return
	}
	publicSlug := deck["public_slug"]
	if deck["visibility"] == "public" {
		var names string
		err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, id).Scan(&names)
		if err != nil {
			fail(err)
			return
		}
		suffix := id[len(id)-8:]
		if old, ok := publicSlug.(string); ok && old != "" {
			parts := strings.Split(old, "-")
			if parts[len(parts)-1] != "" {
				suffix = parts[len(parts)-1]
			}
		}
		publicSlug = deckSlug(names, deckString(deck["name"]), deckString(deck["format"]), suffix)
	}
	deck, err = readObject(ctx, tx, `UPDATE deck SET is_valid=CASE WHEN $2 THEN is_valid ELSE false END,public_slug=$3,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 RETURNING to_jsonb(deck)`, id, printing, publicSlug)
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
	writeJSON(w, status, map[string]any{"deck": out})
}
