package main

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

func communityIndexableCards(ctx context.Context, q queryer, commanders bool) ([]map[string]any, error) {
	section := ""
	prefix := "/community/cards/"
	if commanders {
		section = " AND dc.section='commander'"
		prefix = "/community/commanders/"
	}
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(p) FROM (SELECT c.scryfall_id,c.name,c.printed_name,count(DISTINCT d.id) AS public_deck_count,max(d.updated_at) AS latest_deck_updated_at FROM deck d JOIN deck_card dc ON dc.deck_id=d.id JOIN card c ON c.id=dc.card_id WHERE d.visibility='public' AND d.is_valid AND `+communityCardPredicate(commanders)+section+` GROUP BY c.id ORDER BY public_deck_count DESC,c.name ASC LIMIT 5000) p`)
	if err != nil {
		return nil, err
	}
	name := func(row map[string]any) string {
		if printed := strings.TrimSpace(deckString(row["printed_name"])); printed != "" {
			return printed
		}
		return strings.TrimSpace(deckString(row["name"]))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a["public_deck_count"] != b["public_deck_count"] {
			return bracketInt(a["public_deck_count"]) > bracketInt(b["public_deck_count"])
		}
		if name(a) != name(b) {
			return name(a) < name(b)
		}
		return deckString(a["scryfall_id"]) < deckString(b["scryfall_id"])
	})
	result := []map[string]any{}
	for _, row := range rows {
		slug := communityCardSlug(name(row), deckString(row["scryfall_id"]))
		if slug != "" {
			result = append(result, map[string]any{"slug": slug, "canonicalPath": prefix + slug + "/", "updatedAt": date(row["latest_deck_updated_at"])})
		}
	}
	return result, nil
}

func (s service) communityIndexable(ctx context.Context, w http.ResponseWriter) {
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	rows, err := readObjects(ctx, tx, "SELECT to_jsonb(d) FROM (SELECT id,public_slug,updated_at FROM deck WHERE visibility='public' AND is_valid AND public_slug IS NOT NULL ORDER BY updated_at DESC) d")
	if err != nil {
		fail()
		return
	}
	decks := []map[string]any{}
	for _, row := range rows {
		slug := deckString(row["public_slug"])
		identifier := slug
		if identifier == "" {
			identifier = deckString(row["id"])
		}
		decks = append(decks, map[string]any{"id": row["id"], "slug": slug, "canonicalPath": "/community/decks/" + identifier + "/", "updatedAt": date(row["updated_at"])})
	}
	rows, err = readObjects(ctx, tx, "SELECT to_jsonb(p) FROM (SELECT u.display_name,max(d.updated_at) AS updated_at FROM app_user u JOIN deck d ON d.owner_id=u.id WHERE d.visibility='public' AND d.is_valid GROUP BY u.id,u.display_name ORDER BY updated_at DESC LIMIT 5000) p")
	if err != nil {
		fail()
		return
	}
	users := []map[string]any{}
	for _, row := range rows {
		handle := username(deckString(row["display_name"]))
		users = append(users, map[string]any{"username": handle, "canonicalPath": "/community/users/" + escapePath(handle), "updatedAt": date(row["updated_at"])})
	}
	commanders, err := communityIndexableCards(ctx, tx, true)
	if err != nil {
		fail()
		return
	}
	cards, err := communityIndexableCards(ctx, tx, false)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"decks": decks, "users": users, "commanders": commanders, "cards": cards})
}
