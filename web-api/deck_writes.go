package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func deckMutation(method, path string) bool {
	if method == http.MethodPost {
		return path == "/decks" || path == "/deck-folders" || path == "/decks/quick-build" || ownedDeckDuplicatePath(method, path)
	}
	if method != http.MethodPatch && method != http.MethodDelete {
		return false
	}
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return len(p) == 2 && (p[0] == "decks" || p[0] == "deck-folders") && p[1] != ""
}

func deckUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	var timestamp [8]byte
	binary.BigEndian.PutUint64(timestamp[:], uint64(time.Now().UnixMilli()))
	copy(b[:6], timestamp[2:])
	b[6] = b[6]&15 | 0x70
	b[8] = b[8]&63 | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func deckString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "1"
		}
		return ""
	case []any, map[string]any:
		return "Array"
	default:
		return fmt.Sprint(x)
	}
}
func deckVisibility(v any) string {
	if v == "public" {
		return "public"
	}
	return "private"
}

var deckSlugSeparators = regexp.MustCompile(`[^a-z0-9]+`)

func deckSlugPart(value string, limit int) string {
	value = strings.NewReplacer("ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "ł", "l", "ð", "d", "þ", "th", "đ", "d").Replace(foldSearch(value))
	value = strings.Trim(deckSlugSeparators.ReplaceAllString(value, "-"), "-")
	if value == "" {
		return "deck"
	}
	if len(value) > limit {
		return value[:limit]
	}
	return value
}
func deckSlug(commanders, name, format, suffix string) string {
	return deckSlugPart(commanders, 96) + "-" + deckSlugPart(name, 72) + "-" + deckSlugPart(format, 32) + "-" + suffix
}

var deckBackground = regexp.MustCompile(`^(free_[0-5]|free_[wubrgn]_[1-3]|[wubrg]_([1-9]|10)|[no]_([1-9]|1[01]))$`)
var deckSleeves = regexp.MustCompile(`^(facedown_card|[wubrg]_([0-9]|1[01])|n_([0-9]|1[0-2])|o_([0-9]|1[01]))$`)
var deckCombination = regexp.MustCompile(`^((abzan|azorius|bant|boros|dimir|dune|esper|glint|golgari|grixis|gruul|ink|izzet|jeskai|jund|mardu|naya|orzhov|rakdos|selesnya|simic|sultai|temur|witch)_1|(penta|yore)_[12])$`)
var deckHandleSpace = regexp.MustCompile(`[\t\n\r\f\v ]+`)

func (s service) mutateDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	if ownedDeckDuplicatePath(r.Method, r.URL.Path) {
		s.duplicateOwnedDeck(ctx, w, r, owner)
		return
	}
	fail := func(status int, reason string) { writeJSON(w, status, map[string]string{"error": reason}) }
	internal := func(err error) {
		if err != nil {
			log.Printf("deck mutation: %v", err)
		}
		fail(500, "Internal server error.")
	}
	payload := map[string]any{}
	if json.NewDecoder(r.Body).Decode(&payload) != nil || payload == nil {
		payload = map[string]any{}
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	folder := parts[0] == "deck-folders"
	create := r.Method == http.MethodPost
	table, label := "deck", "Deck"
	if folder {
		table, label = "deck_folder", "Folder"
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal(err)
		return
	}
	defer tx.Rollback(context.Background())
	id := ""
	row := map[string]any{}
	if create {
		id, err = deckUUID()
		if err != nil {
			internal(err)
			return
		}
	} else {
		id = parts[1]
		row, err = readObject(ctx, tx, `SELECT to_jsonb(d) FROM `+table+` d WHERE owner_id=$1 AND id=$2 FOR UPDATE`, owner, id)
		if err == pgx.ErrNoRows {
			fail(404, label+" not found.")
			return
		}
		if err != nil {
			internal(err)
			return
		}
	}
	if r.Method == http.MethodDelete {
		if folder {
			_, err = tx.Exec(ctx, `UPDATE deck SET folder_id=NULL,updated_at=now() AT TIME ZONE 'UTC' WHERE owner_id=$1 AND folder_id=$2`, owner, id)
			if err != nil {
				internal(err)
				return
			}
		} else {
			var used bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE deck_id=$1)`, id).Scan(&used)
			if err != nil {
				internal(err)
				return
			}
			if used {
				deckInUse(w)
				return
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM `+table+` WHERE id=$1`, id)
		if err != nil {
			if e, ok := err.(*pgconn.PgError); ok && e.ConstraintName == "fk_8e68dad3e2636c3b" {
				deckInUse(w)
				return
			}
			internal(err)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			internal(err)
			return
		}
		s.communityCache.invalidateRevision()
		w.Header().Set("X-CZ-Backend", "go")
		w.WriteHeader(204)
		return
	}
	name := strings.TrimSpace(deckString(payload["name"]))
	visibility := deckVisibility(payload["visibility"])
	if folder {
		if name == "" && (create || payload["visibility"] == nil) {
			fail(400, "Folder name is required.")
			return
		}
		if name == "" {
			name = deckString(row["name"])
		}
		if !create && payload["visibility"] == nil {
			visibility = deckString(row["visibility"])
		}
		if create {
			row, err = readObject(ctx, tx, `INSERT INTO deck_folder(id,owner_id,name,visibility,created_at,updated_at) VALUES($1,$2,$3,$4,now() AT TIME ZONE 'UTC',now() AT TIME ZONE 'UTC') RETURNING to_jsonb(deck_folder)`, id, owner, name, visibility)
		} else {
			row, err = readObject(ctx, tx, `UPDATE deck_folder SET name=$2,visibility=$3,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 RETURNING to_jsonb(deck_folder)`, id, name, visibility)
		}
		if err != nil {
			internal(err)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			internal(err)
			return
		}
		s.communityCache.invalidateRevision()
		status := 200
		if create {
			status = 201
		}
		writeJSON(w, status, map[string]any{"folder": project(row, "id name visibility")})
		return
	}
	if create || payload["name"] != nil {
		if name == "" {
			fail(400, "Deck name is required.")
			return
		}
		if utf8.RuneCountInString(name) > 20 {
			fail(400, "Deck name must be 20 characters or fewer.")
			return
		}
	} else {
		name = deckString(row["name"])
	}
	format := "commander"
	if v, ok := payload["format"]; ok {
		format = strings.ToLower(strings.TrimSpace(deckString(v)))
		if format != "commander" {
			fail(400, "Deck format is invalid.")
			return
		}
	} else if !create {
		format = deckString(row["format"])
	}
	folderID := row["folder_id"]
	if v, ok := payload["folderId"]; ok {
		folderID = nil
		if v != nil && v != "" {
			var existing string
			err = tx.QueryRow(ctx, `SELECT id FROM deck_folder WHERE id=$1 AND owner_id=$2 FOR KEY SHARE`, deckString(v), owner).Scan(&existing)
			if err == pgx.ErrNoRows {
				fail(404, "Folder not found.")
				return
			}
			if err != nil {
				internal(err)
				return
			}
			folderID = existing
		}
	}
	if !create && payload["visibility"] == nil {
		visibility = deckString(row["visibility"])
	}
	background, sleeves := "free_0", "facedown_card"
	if !create {
		background = deckString(row["background_name"])
		sleeves = deckString(row["sleeves_name"])
	}
	if v, ok := payload["backgroundName"]; ok {
		background = strings.TrimSpace(deckString(v))
		if !deckBackground.MatchString(background) && !deckCombination.MatchString(background) {
			fail(400, "Deck background is invalid.")
			return
		}
	}
	if v, ok := payload["sleevesName"]; ok {
		sleeves = strings.TrimSpace(deckString(v))
		if !deckSleeves.MatchString(sleeves) && !deckCombination.MatchString(sleeves) {
			fail(400, "Deck sleeves are invalid.")
			return
		}
	}
	valid := false
	if !create {
		valid, _ = row["is_valid"].(bool)
		if _, ok := payload["format"]; ok {
			valid = false
		}
	}
	slug, publicSlug := row["slug"], row["public_slug"]
	refreshPublicSlug := visibility == "public" && (create || payload["visibility"] != nil) || !create && row["visibility"] == "public" && (payload["name"] != nil || hasDeckField(payload, "format"))
	if refreshPublicSlug {
		var commanders string
		err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, id).Scan(&commanders)
		if err != nil {
			internal(err)
			return
		}
		suffix := id[len(id)-8:]
		if old, ok := publicSlug.(string); ok && old != "" {
			p := strings.Split(old, "-")
			if p[len(p)-1] != "" {
				suffix = p[len(p)-1]
			}
		}
		publicSlug = deckSlug(commanders, name, format, suffix)
		if visibility == "public" && (create || payload["visibility"] != nil) {
			var display string
			err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, owner).Scan(&display)
			if err != nil {
				internal(err)
				return
			}
			handle := deckHandleSpace.ReplaceAllString(strings.TrimSpace(display), "-")
			if handle == "" {
				handle = "Player"
			}
			_, err = tx.Exec(ctx, `UPDATE app_user SET public_handle=$2 WHERE id=$1 AND public_handle IS DISTINCT FROM $2`, owner, handle)
			if err != nil {
				internal(err)
				return
			}
		}
	}
	if create {
		for attempt := 0; attempt < 5; attempt++ {
			randomID, e := deckUUID()
			if e != nil {
				internal(e)
				return
			}
			slug = deckSlug("deck", name, format, randomID[len(randomID)-8:])
			row, err = readObject(ctx, tx, `INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,folder_id,background_name,sleeves_name,is_valid,slug,public_slug,created_at,updated_at) VALUES($1,$2,$2,$3,$4,$5,$6,$7,$8,false,$9,$10,now() AT TIME ZONE 'UTC',now() AT TIME ZONE 'UTC') ON CONFLICT (slug) WHERE slug IS NOT NULL DO NOTHING RETURNING to_jsonb(deck)`, id, owner, name, format, visibility, folderID, background, sleeves, slug, publicSlug)
			if err != pgx.ErrNoRows {
				break
			}
		}
	} else {
		touched := payload["name"] != nil || payload["visibility"] != nil || hasDeckField(payload, "format") || hasDeckField(payload, "folderId") || hasDeckField(payload, "backgroundName") || hasDeckField(payload, "sleevesName")
		if touched {
			row, err = readObject(ctx, tx, `UPDATE deck SET name=$2,format=$3,visibility=$4,folder_id=$5,background_name=$6,sleeves_name=$7,is_valid=$8,public_slug=$9,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 RETURNING to_jsonb(deck)`, id, name, format, visibility, folderID, background, sleeves, valid, publicSlug)
		}
	}
	if err != nil {
		internal(err)
		return
	}
	missing := []any{}
	quick := r.URL.Path == "/decks/quick-build"
	if quick {
		editor := deckCardEditor{ctx: ctx, tx: tx, id: id}
		entries, _ := deckCardEntries(payload["cards"])
		for i, v := range entries {
			entry, ok := v.(map[string]any)
			if !ok {
				continue
			}
			section := "main"
			if entry["section"] != nil {
				if value, e := deckCardSection(entry["section"]); e == nil {
					section = value
				}
			}
			quantity := 1
			if entry["quantity"] != nil {
				quantity = deckQuantity(entry["quantity"])
			}
			card, e := resolveDeckCard(ctx, tx, entry)
			if e != nil {
				failure, ok := e.(*deckCardError)
				if !ok {
					internal(e)
					return
				}
				name := entry["name"]
				if name == nil {
					name = entry["scryfallId"]
				}
				if name == nil {
					name = "Unknown card"
				}
				reason := "not_found"
				matches := failure.matches
				if matches == nil {
					matches = []any{}
				}
				if failure.status == 409 {
					reason = "ambiguous"
				}
				missing = append(missing, map[string]any{"name": deckString(name), "quantity": max(1, quantity), "section": section, "setCode": entry["setCode"], "collectorNumber": entry["collectorNumber"], "line": i + 1, "rawLine": "", "reason": reason, "matches": matches})
				continue
			}
			if e = editor.add(card, section, quantity); e != nil {
				internal(e)
				return
			}
		}
		row, err = refreshImportedDeck(ctx, tx, row, false)
		if err != nil {
			internal(err)
			return
		}
		var commanders string
		if err = tx.QueryRow(ctx, `SELECT coalesce(string_agg(c.name,'-' ORDER BY dc.id),'deck') FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander'`, id).Scan(&commanders); err != nil {
			internal(err)
			return
		}
		for attempt := 0; attempt < 5; attempt++ {
			randomID, e := deckUUID()
			if e != nil {
				internal(e)
				return
			}
			newSlug := deckSlug(commanders, name, format, randomID[len(randomID)-8:])
			var exists bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck WHERE slug=$1 AND id<>$2)`, newSlug, id).Scan(&exists); e != nil {
				internal(e)
				return
			}
			if exists {
				continue
			}
			row, err = readObject(ctx, tx, `UPDATE deck SET slug=$2 WHERE id=$1 RETURNING to_jsonb(deck)`, id, newSlug)
			break
		}
		if err != nil {
			internal(err)
			return
		}
	}
	if create {
		if _, err = ensureDeckVersion(ctx, tx, id); err != nil {
			internal(err)
			return
		}
		row, err = readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE id=$1`, id)
		if err != nil {
			internal(err)
			return
		}
	}
	var lang string
	if err = tx.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, owner).Scan(&lang); err != nil {
		internal(err)
		return
	}
	out, err := s.buildDeckPayload(ctx, tx, row, lang)
	if err != nil {
		internal(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(err)
		return
	}
	s.communityCache.invalidateRevision()
	status := 200
	if create {
		status = 201
	}
	if quick {
		writeJSON(w, status, map[string]any{"deck": out, "missing": missingDeckNames(missing), "missingCards": missing})
		return
	}
	writeJSON(w, status, map[string]any{"deck": out})
}
func hasDeckField(p map[string]any, key string) bool { _, ok := p[key]; return ok }
func deckInUse(w http.ResponseWriter) {
	writeJSON(w, 409, map[string]string{"error": "This deck cannot be deleted because it is being used in a game.", "code": "deck.in_use"})
}
