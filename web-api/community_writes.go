package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func communityDeckWritePath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(p) == 4 && p[0] == "community" && p[1] == "decks" && (p[3] == "like" || p[3] == "copy")
}

func (s service) communityDeckWrite(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	action := parts[3]
	lang := ""
	if action == "copy" && r.URL.Query().Has("lang") {
		lang = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			fail(400, "lang filter is invalid.")
			return
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	// Lock the source before validating eligibility, toggling likes or copying.
	source, err := readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE d.visibility='public' AND d.is_valid AND (id=$1 OR public_slug=$1) ORDER BY (id=$1) DESC LIMIT 1 FOR UPDATE`, strings.TrimSpace(parts[2]))
	if err == pgx.ErrNoRows {
		fail(404, "Deck not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	owner := deckString(source["owner_id"])
	if owner == viewer {
		fail(409, "Deck owners cannot "+action+" their own deck.")
		return
	}
	var result map[string]any
	status := 200
	if action == "like" {
		result, err = toggleCommunityLike(ctx, tx, source, viewer)
	} else {
		status = 201
		result, err = copyCommunityDeck(ctx, tx, source, viewer, lang)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	writeJSON(w, status, result)
}

func toggleCommunityLike(ctx context.Context, tx pgx.Tx, source map[string]any, viewer string) (map[string]any, error) {
	id := deckString(source["id"])
	deleted, err := tx.Exec(ctx, "DELETE FROM deck_like WHERE deck_id=$1 AND user_id=$2", id, viewer)
	if err != nil {
		return nil, err
	}
	liked := deleted.RowsAffected() == 0
	delta := -1
	if liked {
		if _, err = tx.Exec(ctx, "INSERT INTO deck_like(deck_id,user_id,created_at) VALUES($1,$2,now())", id, viewer); err != nil {
			return nil, err
		}
		delta = 1
	}
	var likes int
	if err = tx.QueryRow(ctx, "UPDATE deck SET likes=greatest(0,likes+$2) WHERE id=$1 RETURNING likes", id, delta).Scan(&likes); err != nil {
		return nil, err
	}
	return map[string]any{"deck": map[string]any{"id": id, "likes": likes, "likedByViewer": liked}}, nil
}

func copyCommunityDeck(ctx context.Context, tx pgx.Tx, source map[string]any, viewer, lang string) (map[string]any, error) {
	sourceID := deckString(source["id"])
	id, err := deckUUID()
	if err != nil {
		return nil, err
	}
	var names string
	if err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, sourceID).Scan(&names); err != nil {
		return nil, err
	}
	var deck map[string]any
	for attempt := 0; attempt < 5; attempt++ {
		random, err := deckUUID()
		if err != nil {
			return nil, err
		}
		slug := deckSlug(names, deckString(source["name"]), deckString(source["format"]), random[len(random)-8:])
		deck, err = readObject(ctx, tx, `INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,slug,background_name,sleeves_name,is_valid,created_at,updated_at)
  VALUES($1,$2,$3,$4,$5,'private',$6,'free_0','facedown_card',true,now(),now()) ON CONFLICT(slug) WHERE slug IS NOT NULL DO NOTHING RETURNING to_jsonb(deck)`, id, viewer, source["creator_user_id"], strings.TrimSpace(deckString(source["name"])), source["format"], slug)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	if deck == nil {
		return nil, pgx.ErrNoRows
	}
	lines, err := readObjects(ctx, tx, `SELECT to_jsonb(p) FROM (SELECT dc.card_id,dc.section,sum(dc.quantity)::int AS quantity FROM deck_card dc WHERE dc.deck_id=$1 GROUP BY dc.card_id,dc.section ORDER BY min(dc.id)) p`, sourceID)
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		lineID, e := deckUUID()
		if e != nil {
			return nil, e
		}
		if _, err = tx.Exec(ctx, "INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,$4,$5,now())", lineID, id, line["card_id"], bracketInt(line["quantity"]), line["section"]); err != nil {
			return nil, err
		}
	}
	var copies int
	if err = tx.QueryRow(ctx, "UPDATE deck SET copies=copies+1 WHERE id=$1 RETURNING copies", sourceID).Scan(&copies); err != nil {
		return nil, err
	}
	payload, err := communityDeckPayload(ctx, tx, deck, lang)
	if err != nil {
		return nil, err
	}
	delete(payload, "sections")
	return map[string]any{"deck": payload, "source": map[string]any{"id": sourceID, "copies": copies}}, nil
}
