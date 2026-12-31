package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func communityDeckDetailPath(path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) >= 3 && p[0] == "community" && p[1] == "decks" && (len(p) == 3 || len(p) == 4 && p[3] == "analysis" || len(p) == 5 && p[3] == "analysis" && p[4] == "advanced")
}

func publicDeckRow(ctx context.Context, q queryer, identifier string) (map[string]any, error) {
	return readObject(ctx, q, `SELECT to_jsonb(d) FROM deck d WHERE d.visibility='public' AND d.is_valid AND (id=$1 OR public_slug=$1) ORDER BY (id=$1) DESC LIMIT 1`, strings.TrimSpace(identifier))
}

func (s service) communityDeckDetail(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	lang := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	if r.URL.Query().Has("lang") {
		if _, ok := languageLabels[lang]; !ok {
			fail(400, "lang filter is invalid.")
			return
		}
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 3 {
		deck, err := publicDeckRow(ctx, s.db, parts[2])
		if err == pgx.ErrNoRows {
			fail(404, "Deck not found.")
			return
		}
		if err != nil {
			fail(500, "Internal server error.")
			return
		}
		if !s.analysisForDeck(ctx, w, r, deckString(deck["id"]), lang, len(parts) == 5, "") {
			// The existing analysis fallback handles contention and retry semantics.
			s.nativeRouteFailure(w, r)
		}
		return
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	deck, err := publicDeckRow(ctx, tx, parts[2])
	if err == pgx.ErrNoRows {
		fail(404, "Deck not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	id := deckString(deck["id"])
	ownerID := deckString(deck["owner_id"])
	row, err := readObject(ctx, tx, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+` FROM app_user WHERE id=$1) u`, ownerID)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	owner, err := userFromRow(row)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	if deckString(deck["public_slug"]) == "" {
		var names string
		err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, id).Scan(&names)
		if err != nil {
			fail(500, "Internal server error.")
			return
		}
		slug := deckSlug(names, deckString(deck["name"]), deckString(deck["format"]), id[len(id)-8:])
		_, err = tx.Exec(ctx, `UPDATE deck SET public_slug=$2 WHERE id=$1 AND coalesce(public_slug,'')=''`, id, slug)
		if err != nil {
			fail(500, "Internal server error.")
			return
		}
		deck["public_slug"] = slug
	}
	handle := username(owner.Name)
	if valueOr(owner.Handle, "") != handle {
		if _, err = tx.Exec(ctx, "UPDATE app_user SET public_handle=$2 WHERE id=$1", ownerID, handle); err != nil {
			fail(500, "Internal server error.")
			return
		}
	}
	out, err := communityDeckPayload(ctx, tx, deck, lang)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	liked := false
	if viewer != "" {
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deck_like WHERE deck_id=$1 AND user_id=$2)", id, viewer).Scan(&liked); err != nil {
			fail(500, "Internal server error.")
			return
		}
	}
	out["owner"] = communityPublicUser(owner)
	out["likedByViewer"] = liked
	if err = tx.Commit(ctx); err != nil {
		fail(500, "Internal server error.")
		return
	}
	writeJSON(w, 200, map[string]any{"deck": out})
}

func communityDeckPayload(ctx context.Context, q queryer, deck map[string]any, lang string) (map[string]any, error) {
	id := deckString(deck["id"])
	lines, err := readObjects(ctx, q, `SELECT jsonb_build_object('id',dc.id,'quantity',dc.quantity,'section',dc.section,'card',to_jsonb(c)) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1`, id)
	if err != nil {
		return nil, err
	}
	return communityDeckLines(ctx, q, deck, lines, lang)
}

func communityDeckLines(ctx context.Context, q queryer, deck map[string]any, lines []map[string]any, lang string) (map[string]any, error) {
	ids := []string{}
	for _, line := range lines {
		ids = append(ids, deckString(analysisMap(line["card"])["scryfall_id"]))
	}
	cards, err := loadCardViewsFrom(ctx, q, ids, lang, true)
	if err != nil {
		return nil, err
	}
	all := []any{}
	for _, line := range lines {
		raw := analysisMap(line["card"])
		line["card"] = cards[deckString(raw["scryfall_id"])]
		all = append(all, line)
	}
	sections, _ := deckSections(all)
	delete(sections, "tokens")
	commanders := []any{}
	commanderLines := append([]any{}, sections["commander"]...)
	// Commander order follows the original deck-card identifiers.
	sortDeckLines(commanderLines)
	for _, line := range commanderLines {
		commanders = append(commanders, analysisMap(line)["card"])
	}
	out := project(deck, "id name format is_valid:valid visibility slug public_slug:publicSlug creator_user_id:creatorUserId likes copies background_name:backgroundName sleeves_name:sleevesName folder_id:folderId")
	out["canonicalPath"] = nil
	if slug := deckString(deck["public_slug"]); slug != "" {
		out["canonicalPath"] = "/community/decks/" + slug + "/"
	}
	out["cards"] = all
	out["commanders"] = commanders
	out["sections"] = sections
	return out, nil
}
