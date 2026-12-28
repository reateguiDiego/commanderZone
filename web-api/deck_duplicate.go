package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func ownedDeckDuplicatePath(method, path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(parts) == 3 && parts[0] == "decks" && parts[1] != "" && parts[2] == "duplicate"
}

func copyDeckCards(ctx context.Context, tx pgx.Tx, sourceID, targetID string) error {
	lines, err := readObjects(ctx, tx, `SELECT to_jsonb(p) FROM (SELECT dc.card_id,dc.section,sum(dc.quantity)::int AS quantity FROM deck_card dc WHERE dc.deck_id=$1 GROUP BY dc.card_id,dc.section ORDER BY min(dc.id)) p`, sourceID)
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, line := range lines {
		id, err := deckUUID()
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,$4,$5,now())`, id, targetID, line["card_id"], bracketInt(line["quantity"]), line["section"])
	}
	return tx.SendBatch(ctx, batch).Close()
}

// Preserve cached content and version metadata. Each snapshot receives its own
// identity, while the normal snapshot readers still validate freshness.
func copyDeckSnapshots(ctx context.Context, tx pgx.Tx, sourceID, targetID string) error {
	definitions := []struct{ table, columns string }{
		{"deck_analysis_snapshot", "deck_hash,options_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,result_json,calculated_at,created_at,updated_at"},
		{"deck_advanced_analysis_snapshot", "deck_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,monte_carlo_version,monte_carlo_runs,monte_carlo_seed,result_json,calculated_at,created_at,updated_at"},
		{"deck_editor_token_snapshot", "deck_hash,card_language,payload_version,token_data_version,result_json,calculated_at,created_at,updated_at"},
	}
	for _, definition := range definitions {
		rows, err := tx.Query(ctx, "SELECT id FROM "+definition.table+" WHERE deck_id=$1 ORDER BY id", sourceID)
		if err != nil {
			return err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, sourceSnapshot := range ids {
			id, err := deckUUID()
			if err != nil {
				return err
			}
			batch.Queue("INSERT INTO "+definition.table+"(id,deck_id,"+definition.columns+") SELECT $1,$2,"+definition.columns+" FROM "+definition.table+" WHERE id=$3", id, targetID, sourceSnapshot)
		}
		if err = tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return nil
}

func (s service) duplicateOwnedDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func(err error) { log.Printf("duplicate deck: %v", err); fail(500, "Internal server error.") }
	sourceID := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[1]
	payload := map[string]any{}
	if json.NewDecoder(r.Body).Decode(&payload) != nil || payload == nil {
		payload = map[string]any{}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal(err)
		return
	}
	defer tx.Rollback(context.Background())
	// Serialize duplicate-name checks for the same owner, including different source decks.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('owned-deck-duplicate:'||$1,0))`, owner); err != nil {
		internal(err)
		return
	}
	source, err := readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE id=$1 AND owner_id=$2 FOR UPDATE`, sourceID, owner)
	if err == pgx.ErrNoRows {
		fail(404, "Deck not found.")
		return
	}
	if err != nil {
		internal(err)
		return
	}
	name := strings.TrimSpace(deckString(payload["name"]))
	if name == "" {
		fail(400, "Deck name is required.")
		return
	}
	if utf8.RuneCountInString(name) > 20 {
		fail(400, "Deck name must be 20 characters or fewer.")
		return
	}
	folder := source["folder_id"]
	if value, ok := payload["folderId"]; ok {
		folder = nil
		if value != nil && value != "" {
			var id string
			err = tx.QueryRow(ctx, `SELECT id FROM deck_folder WHERE id=$1 AND owner_id=$2 FOR KEY SHARE`, deckString(value), owner).Scan(&id)
			if err == pgx.ErrNoRows {
				fail(404, "Folder not found.")
				return
			}
			if err != nil {
				internal(err)
				return
			}
			folder = id
		}
	}
	visibility := source["visibility"]
	if payload["visibility"] != nil {
		visibility = payload["visibility"]
	}
	if visibility != "public" && visibility != "private" {
		fail(400, "Deck visibility is invalid.")
		return
	}
	background, sleeves := deckString(source["background_name"]), deckString(source["sleeves_name"])
	if payload["backgroundName"] != nil {
		background = strings.TrimSpace(deckString(payload["backgroundName"]))
	}
	if payload["sleevesName"] != nil {
		sleeves = strings.TrimSpace(deckString(payload["sleevesName"]))
	}
	if !deckBackground.MatchString(background) && !deckCombination.MatchString(background) {
		fail(400, "Deck background is invalid.")
		return
	}
	if !deckSleeves.MatchString(sleeves) && !deckCombination.MatchString(sleeves) {
		fail(400, "Deck sleeves are invalid.")
		return
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck WHERE owner_id=$1 AND lower(name)=lower($2))`, owner, name).Scan(&exists); err != nil {
		internal(err)
		return
	}
	if exists {
		writeJSON(w, 409, map[string]string{"error": "A deck with this name already exists.", "code": "deck.name_taken"})
		return
	}
	id, err := deckUUID()
	if err != nil {
		internal(err)
		return
	}
	var commanders, lang, display string
	if err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, sourceID).Scan(&commanders); err != nil {
		internal(err)
		return
	}
	if err = tx.QueryRow(ctx, `SELECT card_language,display_name FROM app_user WHERE id=$1`, owner).Scan(&lang, &display); err != nil {
		internal(err)
		return
	}
	format := deckString(source["format"])
	var publicSlug any
	if visibility == "public" {
		publicSlug = deckSlug(commanders, name, format, id[len(id)-8:])
		handle := deckHandleSpace.ReplaceAllString(strings.TrimSpace(display), "-")
		if handle == "" {
			handle = "Player"
		}
		if _, err = tx.Exec(ctx, `UPDATE app_user SET public_handle=$2 WHERE id=$1 AND public_handle IS DISTINCT FROM $2`, owner, handle); err != nil {
			internal(err)
			return
		}
	}
	var copyRow map[string]any
	for attempt := 0; attempt < 5; attempt++ {
		random, err := deckUUID()
		if err != nil {
			internal(err)
			return
		}
		slug := deckSlug(commanders, name, format, random[len(random)-8:])
		copyRow, err = readObject(ctx, tx, `INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,folder_id,background_name,sleeves_name,is_valid,slug,public_slug,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,now(),now()) ON CONFLICT(slug) WHERE slug IS NOT NULL DO NOTHING RETURNING to_jsonb(deck)`, id, owner, source["creator_user_id"], name, format, visibility, folder, background, sleeves, source["is_valid"], slug, publicSlug)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			internal(err)
			return
		}
		break
	}
	if copyRow == nil {
		internal(pgx.ErrNoRows)
		return
	}
	if err = copyDeckCards(ctx, tx, sourceID, id); err != nil {
		internal(err)
		return
	}
	if err = copyDeckSnapshots(ctx, tx, sourceID, id); err != nil {
		internal(err)
		return
	}
	if _, err = ensureDeckVersion(ctx, tx, id); err != nil {
		internal(err)
		return
	}
	copyRow, err = readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE id=$1`, id)
	if err != nil {
		internal(err)
		return
	}
	result, err := s.buildDeckPayload(ctx, tx, copyRow, lang)
	if err != nil {
		internal(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(err)
		return
	}
	s.communityCache.invalidateRevision()
	writeJSON(w, 201, map[string]any{"deck": result})
}
