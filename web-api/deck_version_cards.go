package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func activeVersionForWrite(ctx context.Context, tx pgx.Tx, deckID string, r *http.Request) (string, error) {
	id, err := ensureDeckVersion(ctx, tx, deckID)
	if err != nil {
		return "", err
	}
	if expected := r.Header.Get("X-Deck-Version"); expected != "" && expected != id {
		return "", &deckCardError{status: 409, message: "The active version has changed. Reload the deck before editing.", code: "deck.version_conflict"}
	}
	if expected := r.Header.Get("X-Deck-Revision"); expected != "" {
		revision, parseErr := strconv.ParseInt(expected, 10, 64)
		var current int64
		if parseErr != nil {
			return "", cardFailure(400, "Invalid deck revision.")
		}
		if err = tx.QueryRow(ctx, `SELECT revision FROM deck_versions WHERE id=$1`, id).Scan(&current); err != nil {
			return "", err
		}
		if current != revision {
			return "", &deckCardError{status: 409, message: "This version has changed. Reload the deck before editing.", code: "deck.version_conflict"}
		}
	}
	return id, nil
}

// Printing identifiers survive catalog rebuilds; internal card IDs do not.
type versionCard struct {
	ID       string `json:"i"`
	Section  string `json:"s"`
	Quantity int    `json:"q"`
}

type versionDelta struct {
	ID      string `json:"i"`
	Section string `json:"s"`
	Before  int    `json:"b"`
	After   int    `json:"a"`
}

type versionChange struct {
	ID    string         `json:"id"`
	At    time.Time      `json:"at"`
	Kind  string         `json:"kind"`
	Cards []versionDelta `json:"cards"`
}

type versionCardKey struct{ ID, Section string }

func versionCardMap(cards []versionCard) map[versionCardKey]int {
	result := make(map[versionCardKey]int, len(cards))
	for _, c := range cards {
		result[versionCardKey{c.ID, c.Section}] += c.Quantity
	}
	return result
}

func sortedVersionCards(cards map[versionCardKey]int) []versionCard {
	result := make([]versionCard, 0, len(cards))
	for k, q := range cards {
		if q > 0 {
			result = append(result, versionCard{k.ID, k.Section, q})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].ID == result[j].ID {
			return result[i].Section < result[j].Section
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func versionDiff(before, after []versionCard) []versionDelta {
	old, current := versionCardMap(before), versionCardMap(after)
	result := make([]versionDelta, 0)
	for k, q := range old {
		if q != current[k] {
			result = append(result, versionDelta{k.ID, k.Section, q, current[k]})
		}
	}
	for k, q := range current {
		if old[k] == 0 && q != 0 {
			result = append(result, versionDelta{k.ID, k.Section, 0, q})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].ID == result[j].ID {
			return result[i].Section < result[j].Section
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func readVersionCards(ctx context.Context, tx pgx.Tx, deckID string) ([]versionCard, error) {
	rows, err := tx.Query(ctx, `SELECT c.scryfall_id, dc.section, sum(dc.quantity)::int
		FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1
		GROUP BY c.scryfall_id, dc.section ORDER BY c.scryfall_id, dc.section`, deckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []versionCard{}
	for rows.Next() {
		var c versionCard
		if err = rows.Scan(&c.ID, &c.Section, &c.Quantity); err != nil {
			return nil, err
		}
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

// The caller holds the deck row lock for all version and card writes.
func ensureDeckVersion(ctx context.Context, tx pgx.Tx, deckID string) (string, error) {
	var id *string
	if err := tx.QueryRow(ctx, `SELECT active_version_id FROM deck WHERE id=$1`, deckID).Scan(&id); err != nil {
		return "", err
	}
	if id != nil {
		return *id, nil
	}
	newID, err := deckUUID()
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO deck_versions(id,deck_id,name,is_draft) VALUES($1,$2,'',true)`, newID, deckID); err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `UPDATE deck SET active_version_id=$2 WHERE id=$1`, deckID, newID)
	return newID, err
}

func recordVersionChange(ctx context.Context, tx pgx.Tx, versionID, kind string, before, after []versionCard) error {
	diff := versionDiff(before, after)
	if len(diff) == 0 {
		return nil
	}
	id, err := deckUUID()
	if err != nil {
		return err
	}
	change := versionChange{id, time.Now().UTC(), kind, diff}
	data, err := json.Marshal(change)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE deck_versions SET
		changes=(SELECT coalesce(jsonb_agg(value ORDER BY ord), '[]'::jsonb)
			FROM (SELECT value, ord FROM jsonb_array_elements($2::jsonb || changes)
			WITH ORDINALITY AS x(value,ord) ORDER BY ord LIMIT 20) recent),
		revision=revision+1, updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1`, versionID, data)
	return err
}

// Bracket list readers use cached snapshots, so discard them when the active
// composition changes even if the deck timestamp falls in the same second.
func invalidateActiveVersionAnalysis(ctx context.Context, tx pgx.Tx, deckID string) error {
	_, err := tx.Exec(ctx, `DELETE FROM deck_analysis_snapshot WHERE deck_id=$1`, deckID)
	return err
}

func recordActiveVersionChange(ctx context.Context, tx pgx.Tx, deckID, versionID, kind string, before, after []versionCard) error {
	if len(versionDiff(before, after)) == 0 {
		return nil
	}
	if err := recordVersionChange(ctx, tx, versionID, kind, before, after); err != nil {
		return err
	}
	return invalidateActiveVersionAnalysis(ctx, tx, deckID)
}

func undoVersionChanges(cards []versionCard, changes []versionChange, target string) ([]versionCard, error) {
	current := versionCardMap(cards)
	for _, change := range changes {
		for _, delta := range change.Cards {
			key := versionCardKey{delta.ID, delta.Section}
			if current[key] != delta.After {
				return nil, cardFailure(409, "History no longer matches this version. Reload and try again.")
			}
			if delta.Before == 0 {
				delete(current, key)
			} else {
				current[key] = delta.Before
			}
		}
		if change.ID == target {
			return sortedVersionCards(current), nil
		}
	}
	return nil, cardFailure(404, "Change not found.")
}

func replaceVersionCards(ctx context.Context, tx pgx.Tx, deckID string, cards []versionCard) error {
	ids := make([]string, 0, len(cards))
	for _, c := range cards {
		if c.Quantity < 1 || !member(c.Section, "main|commander|sideboard|maybeboard") {
			return cardFailure(409, "The saved version contains an invalid card entry.")
		}
		ids = append(ids, c.ID)
	}
	rows, err := tx.Query(ctx, `SELECT scryfall_id,id FROM card WHERE scryfall_id=ANY($1)`, ids)
	if err != nil {
		return err
	}
	resolved := make(map[string]string, len(ids))
	for rows.Next() {
		var scryfallID, id string
		if err = rows.Scan(&scryfallID, &id); err != nil {
			rows.Close()
			return err
		}
		resolved[scryfallID] = id
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, c := range cards {
		if resolved[c.ID] == "" {
			return cardFailure(409, "A printing in this version is no longer available in the catalog.")
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM deck_card WHERE deck_id=$1`, deckID); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, c := range cards {
		id, e := deckUUID()
		if e != nil {
			return e
		}
		batch.Queue(`INSERT INTO deck_card(id,deck_id,card_id,section,quantity,updated_at)
			VALUES($1,$2,$3,$4,$5,now() AT TIME ZONE 'UTC')`, id, deckID, resolved[c.ID], c.Section, c.Quantity)
	}
	return tx.SendBatch(ctx, batch).Close()
}
