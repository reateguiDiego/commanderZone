package main

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
)

func deckExportRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return method == "GET" && len(p) == 3 && p[0] == "decks" && p[2] == "export"
}
func (s service) exportDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	id := strings.Split(r.URL.Path, "/")[2]
	var name string
	err := s.db.QueryRow(ctx, `SELECT name FROM deck WHERE id=$1 AND owner_id=$2`, id, owner).Scan(&name)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Deck not found."})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	format, err := decklistFormat(r.URL.Query().Get("format"), "", false)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	rows, err := s.db.Query(ctx, `SELECT dc.quantity,dc.section,c.name,c.set_code,c.collector_number FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1`, id)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	defer rows.Close()
	sections := map[string][]string{}
	for rows.Next() {
		var quantity int
		var section, card string
		var set, collector *string
		if err = rows.Scan(&quantity, &section, &card, &set, &collector); err != nil {
			break
		}
		q := fmt.Sprint(quantity)
		if format == "moxfield" {
			q += "x"
		}
		line := q + " " + card
		if format != "plain" && set != nil && collector != nil {
			line += " (" + strings.ToUpper(*set) + ") " + *collector
		}
		sections[section] = append(sections[section], line)
	}
	if err != nil || rows.Err() != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	commander, main := "Commander", "Deck"
	if format == "archidekt" {
		commander, main = "Commanders", "Mainboard"
	}
	lines := []string{}
	if len(sections["commander"]) > 0 {
		lines = append(lines, commander)
		lines = append(lines, sections["commander"]...)
		lines = append(lines, "")
	}
	lines = append(lines, main)
	lines = append(lines, sections["main"]...)
	for _, section := range []string{"sideboard", "maybeboard"} {
		if len(sections[section]) > 0 {
			lines = append(lines, "", strings.ToUpper(section[:1])+section[1:])
			lines = append(lines, sections[section]...)
		}
	}
	filename := strings.ToLower(strings.Trim(deckSlugSeparators.ReplaceAllString(strings.ToLower(name), "-"), "-"))
	if filename == "" {
		filename = "deck"
	}
	writeJSON(w, 200, map[string]any{"format": format, "filename": filename + "-" + format + ".txt", "content": strings.TrimSpace(strings.Join(lines, "\n"))})
}
