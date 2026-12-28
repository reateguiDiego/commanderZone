package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type deckVersion struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Draft     bool            `json:"isDraft"`
	Revision  int64           `json:"revision"`
	Cards     []versionCard   `json:"-"`
	Changes   []versionChange `json:"-"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
	Count     int             `json:"changeCount"`
}

func deckVersionRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(p) < 3 || p[0] != "decks" || p[1] == "" || p[2] != "versions" {
		return false
	}
	switch len(p) {
	case 3:
		return method == "GET" || method == "POST"
	case 4:
		return p[3] != "" && (method == "GET" || method == "PATCH" || method == "DELETE")
	case 5:
		return p[3] != "" && p[4] == "activate" && method == "POST"
	case 7:
		return p[3] != "" && p[4] == "changes" && p[5] != "" && p[6] == "restore" && method == "POST"
	}
	return false
}

func readDeckVersion(ctx context.Context, tx pgx.Tx, deckID, versionID string) (deckVersion, error) {
	var v deckVersion
	var cards, changes []byte
	err := tx.QueryRow(ctx, `SELECT id,name,is_draft,revision,cards,changes,
		to_char(created_at,'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		to_char(updated_at,'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM deck_versions WHERE deck_id=$1 AND id=$2`, deckID, versionID).
		Scan(&v.ID, &v.Name, &v.Draft, &v.Revision, &cards, &changes, &v.CreatedAt, &v.UpdatedAt)
	if err == pgx.ErrNoRows {
		return v, cardFailure(404, "Version not found.")
	}
	if err != nil {
		return v, err
	}
	if cards != nil {
		if err = json.Unmarshal(cards, &v.Cards); err != nil {
			return v, err
		}
	}
	if err = json.Unmarshal(changes, &v.Changes); err != nil {
		return v, err
	}
	v.Count = len(v.Changes)
	return v, nil
}

func listDeckVersions(ctx context.Context, tx pgx.Tx, deckID, activeID string) (map[string]any, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,revision,jsonb_array_length(changes),
		to_char(created_at,'YYYY-MM-DD"T"HH24:MI:SS"Z"'),to_char(updated_at,'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM deck_versions WHERE deck_id=$1 AND NOT is_draft ORDER BY created_at,id`, deckID)
	if err != nil {
		return nil, err
	}
	versions := []deckVersion{}
	for rows.Next() {
		var v deckVersion
		if err = rows.Scan(&v.ID, &v.Name, &v.Revision, &v.Count, &v.CreatedAt, &v.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		versions = append(versions, v)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"activeVersionId": activeID, "versions": versions}, nil
}

const maxDeckVersionNameLength = 36

func versionName(value any) (string, error) {
	name, _ := value.(string)
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxDeckVersionNameLength {
		return "", cardFailure(400, "Version name must contain 1 to 36 characters.")
	}
	return name, nil
}

func checkVersionName(ctx context.Context, tx pgx.Tx, deckID, name, exceptID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck_versions WHERE deck_id=$1 AND lower(name)=lower($2) AND id<>$3)`, deckID, name, exceptID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return cardFailure(422, "A version with this name already exists.")
	}
	return nil
}

func checkVersionRevision(v deckVersion, value any) error {
	n, ok := value.(float64)
	if !ok || n != float64(v.Revision) {
		return cardFailure(409, "This version has changed. Reload and try again.")
	}
	return nil
}

func (s service) deckVersions(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	fail := func(err error) {
		var e *deckCardError
		if errors.As(err, &e) {
			writeJSON(w, e.status, map[string]string{"error": e.message})
			return
		}
		log.Printf("deck versions: %v", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	p := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	deckID := p[1]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	deck, err := readObject(ctx, tx, `SELECT to_jsonb(d) FROM deck d WHERE id=$1 AND owner_id=$2 FOR UPDATE`, deckID, owner)
	if err == pgx.ErrNoRows {
		fail(cardFailure(404, "Deck not found."))
		return
	}
	if err != nil {
		fail(err)
		return
	}
	active, err := ensureDeckVersion(ctx, tx, deckID)
	if err != nil {
		fail(err)
		return
	}
	payload := map[string]any{}
	if r.Method != "GET" && r.Method != "DELETE" {
		if err = json.NewDecoder(r.Body).Decode(&payload); err != nil {
			fail(cardFailure(400, "Invalid request body."))
			return
		}
	}
	changedDeck := false
	status := http.StatusOK
	var result map[string]any
	switch {
	case len(p) == 3 && r.Method == "POST":
		name, e := versionName(payload["name"])
		if e != nil {
			fail(e)
			return
		}
		if e = checkVersionName(ctx, tx, deckID, name, ""); e != nil {
			fail(e)
			return
		}
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM deck_versions WHERE deck_id=$1 AND NOT is_draft`, deckID).Scan(&count); err != nil {
			fail(err)
			return
		}
		if count >= 3 {
			fail(cardFailure(409, "A deck can have at most three versions."))
			return
		}
		source := deckString(payload["sourceVersionId"])
		if source == "" {
			source = active
		}
		v, e := readDeckVersion(ctx, tx, deckID, source)
		if e != nil {
			fail(e)
			return
		}
		if payload["sourceRevision"] != nil {
			if e = checkVersionRevision(v, payload["sourceRevision"]); e != nil {
				fail(e)
				return
			}
		}
		if v.Draft {
			// The working deck becomes its first named version without copying its cards.
			_, err = tx.Exec(ctx, `UPDATE deck_versions SET name=$2,is_draft=false,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, v.ID, name)
			status = http.StatusCreated
			break
		}
		cards := v.Cards
		if source == active {
			cards, err = readVersionCards(ctx, tx, deckID)
			if err != nil {
				fail(err)
				return
			}
		} else if cards == nil {
			fail(cardFailure(409, "The saved version has no composition."))
			return
		}
		data, e := json.Marshal(cards)
		if e != nil {
			fail(e)
			return
		}
		id, e := deckUUID()
		if e != nil {
			fail(e)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO deck_versions(id,deck_id,name,cards) VALUES($1,$2,$3,$4::jsonb)`, id, deckID, name, data)
		status = http.StatusCreated
	case len(p) >= 4:
		v, e := readDeckVersion(ctx, tx, deckID, p[3])
		if e != nil {
			fail(e)
			return
		}
		if v.Draft && r.Method != "GET" && !(len(p) == 7 && p[4] == "changes" && p[6] == "restore") {
			fail(cardFailure(409, "Save the working deck before changing its version."))
			return
		}
		switch {
		case len(p) == 4 && r.Method == "GET":
			names, e := deckVersionCardNames(ctx, tx, owner, v.Changes)
			if e != nil {
				fail(e)
				return
			}
			if v.Changes == nil {
				v.Changes = []versionChange{}
			}
			result = map[string]any{"version": v, "changes": v.Changes, "cardNames": names}
		case len(p) == 4 && r.Method == "PATCH":
			name, e := versionName(payload["name"])
			if e != nil {
				fail(e)
				return
			}
			if e = checkVersionName(ctx, tx, deckID, name, v.ID); e != nil {
				fail(e)
				return
			}
			_, err = tx.Exec(ctx, `UPDATE deck_versions SET name=$2,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, v.ID, name)
		case len(p) == 4 && r.Method == "DELETE":
			if v.ID == active {
				fail(cardFailure(409, "Activate another version before deleting this one."))
				return
			}
			revision, parseErr := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
			if parseErr != nil || revision != v.Revision {
				fail(cardFailure(409, "This version has changed. Reload and try again."))
				return
			}
			_, err = tx.Exec(ctx, `DELETE FROM deck_versions WHERE deck_id=$1 AND id=$2`, deckID, v.ID)
		case len(p) == 5 && p[4] == "activate":
			if deckString(payload["activeVersionId"]) != active {
				fail(cardFailure(409, "The active version has changed. Reload and try again."))
				return
			}
			if e = checkVersionRevision(v, payload["revision"]); e != nil {
				fail(e)
				return
			}
			if v.ID != active {
				if v.Cards == nil {
					fail(cardFailure(409, "The saved version has no composition."))
					return
				}
				oldCards, e := readVersionCards(ctx, tx, deckID)
				if e != nil {
					fail(e)
					return
				}
				data, e := json.Marshal(oldCards)
				if e != nil {
					fail(e)
					return
				}
				if e = replaceVersionCards(ctx, tx, deckID, v.Cards); e != nil {
					fail(e)
					return
				}
				if _, e = tx.Exec(ctx, `UPDATE deck_versions SET cards=$2::jsonb,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, active, data); e != nil {
					fail(e)
					return
				}
				if _, e = tx.Exec(ctx, `UPDATE deck_versions SET cards=NULL,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, v.ID); e != nil {
					fail(e)
					return
				}
				if _, e = tx.Exec(ctx, `UPDATE deck SET active_version_id=$2 WHERE id=$1`, deckID, v.ID); e != nil {
					fail(e)
					return
				}
				active, changedDeck = v.ID, true
			}
		case len(p) == 7 && p[4] == "changes" && p[6] == "restore":
			if e = checkVersionRevision(v, payload["revision"]); e != nil {
				fail(e)
				return
			}
			before := v.Cards
			if v.ID == active {
				before, e = readVersionCards(ctx, tx, deckID)
				if e != nil {
					fail(e)
					return
				}
			}
			after, e := undoVersionChanges(before, v.Changes, p[5])
			if e != nil {
				fail(e)
				return
			}
			if len(versionDiff(before, after)) > 0 {
				if v.ID == active {
					if e = replaceVersionCards(ctx, tx, deckID, after); e != nil {
						fail(e)
						return
					}
					changedDeck = true
				} else {
					data, marshalErr := json.Marshal(after)
					if marshalErr != nil {
						fail(marshalErr)
						return
					}
					_, err = tx.Exec(ctx, `UPDATE deck_versions SET cards=$2::jsonb WHERE id=$1`, v.ID, data)
					if err != nil {
						fail(err)
						return
					}
				}
				err = recordVersionChange(ctx, tx, v.ID, "restore", before, after)
			}
		}
	}
	if err != nil {
		fail(err)
		return
	}
	if changedDeck {
		if err = invalidateActiveVersionAnalysis(ctx, tx, deckID); err != nil {
			fail(err)
			return
		}
		valid, e := importDeckValid(ctx, tx, deckID)
		if e != nil {
			fail(e)
			return
		}
		if _, e = refreshImportedDeck(ctx, tx, deck, valid); e != nil {
			fail(e)
			return
		}
	}
	if result == nil {
		result, err = listDeckVersions(ctx, tx, deckID, active)
		if err != nil {
			fail(err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	if changedDeck {
		s.communityCache.invalidateRevision()
	}
	writeJSON(w, status, result)
}
