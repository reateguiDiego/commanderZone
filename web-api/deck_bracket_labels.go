package main

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Resolve fresh labels in batches. The content hash used by bracket analysis
// excludes changes to the deck name, visuals, visibility and folder.
func (s service) ownedBracketLabels(ctx context.Context, ids []string) (map[string]any, error) {
	return s.deckBracketLabels(ctx, ids, false)
}

func (s service) deckBracketLabels(ctx context.Context, ids []string, public bool) (map[string]any, error) {
	labels := map[string]any{}
	if len(ids) == 0 {
		return labels, nil
	}
	// Preserve the established fast path for current snapshots, then validate
	// older or missing snapshots using the same bracket calculation as gameplay.
	rows, err := readObjects(ctx, s.db, `SELECT DISTINCT ON (b.deck_id) jsonb_build_object('id',b.deck_id,'bracket',b.result_json->'bracket'->'bracket') FROM deck_analysis_snapshot b JOIN deck d ON d.id=b.deck_id WHERE b.deck_id=ANY($1::varchar[]) AND d.is_valid AND (NOT $2 OR d.visibility='public') AND b.updated_at>=d.updated_at AND jsonb_exists(b.result_json,'bracket') ORDER BY b.deck_id,b.updated_at DESC`, ids, public)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		n := bracketInt(row["bracket"])
		if n >= 1 && n <= 5 {
			labels[deckString(row["id"])] = map[string]any{"bracket": n, "label": bracketLabels[n]}
		}
	}
	for _, id := range ids {
		if labels[id] != nil {
			continue
		}
		tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return nil, err
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT is_valid AND (NOT $2 OR visibility='public') FROM deck WHERE id=$1 FOR SHARE`, id, public).Scan(&valid)
		if err == pgx.ErrNoRows || err == nil && !valid {
			tx.Rollback(ctx)
			continue
		}
		if err != nil {
			tx.Rollback(ctx)
			return nil, err
		}
		result, err := calculateAndSaveBracket(ctx, tx, id)
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			tx.Rollback(ctx)
		}
		if err != nil {
			return nil, err
		}
		n := bracketInt(result["bracket"])
		if n >= 1 && n <= 5 {
			labels[id] = map[string]any{"bracket": n, "label": bracketLabels[n]}
		}
	}
	return labels, nil
}

// Community summaries use the same transaction for deck data, bracket
// calculation and snapshot writes. Only eligible public decks are considered.
func (s service) communityBracketLabels(ctx context.Context, q queryer, ids []string) (map[string]any, error) {
	labels := map[string]any{}
	if len(ids) == 0 {
		return labels, nil
	}
	rows, err := readObjects(ctx, q, `SELECT DISTINCT ON(b.deck_id) jsonb_build_object('id',b.deck_id,'bracket',b.result_json->'bracket'->'bracket') FROM deck_analysis_snapshot b JOIN deck d ON d.id=b.deck_id WHERE b.deck_id=ANY($1::varchar[]) AND d.visibility='public' AND d.is_valid AND b.updated_at>=d.updated_at AND jsonb_exists(b.result_json,'bracket') ORDER BY b.deck_id,b.updated_at DESC`, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		n := bracketInt(row["bracket"])
		if n >= 1 && n <= 5 {
			labels[deckString(row["id"])] = map[string]any{"bracket": n, "label": bracketLabels[n]}
		}
	}
	tx, ok := q.(pgx.Tx)
	if !ok {
		return s.deckBracketLabels(ctx, ids, true)
	}
	for _, id := range ids {
		if labels[id] != nil {
			continue
		}
		var valid bool
		err = tx.QueryRow(ctx, `SELECT visibility='public' AND is_valid FROM deck WHERE id=$1`, id).Scan(&valid)
		if err == pgx.ErrNoRows || err == nil && !valid {
			continue
		}
		if err != nil {
			return nil, err
		}
		result, err := calculateAndSaveBracket(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		n := bracketInt(result["bracket"])
		if n >= 1 && n <= 5 {
			labels[id] = map[string]any{"bracket": n, "label": bracketLabels[n]}
		}
	}
	return labels, nil
}
