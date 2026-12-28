package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func randomLandingValue(ctx context.Context, q queryer, countSQL, valueSQL, fallback string) (string, error) {
	var count int64
	if err := q.QueryRow(ctx, countSQL).Scan(&count); err != nil {
		return "", err
	}
	if count == 0 {
		return fallback, nil
	}
	offset, err := rand.Int(rand.Reader, big.NewInt(count))
	if err != nil {
		return "", err
	}
	var value string
	err = q.QueryRow(ctx, valueSQL, offset.Int64()).Scan(&value)
	if err == pgx.ErrNoRows {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	if value == "" {
		return fallback, nil
	}
	return value, nil
}

func (s service) landingPreview(ctx context.Context, w http.ResponseWriter) {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	defer tx.Rollback(context.Background())
	card, err := randomLandingValue(ctx, tx, "SELECT count(*) FROM card WHERE coalesce(name,'')<>''", "SELECT name FROM card WHERE coalesce(name,'')<>'' ORDER BY id LIMIT 1 OFFSET $1", "Sol Ring")
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	player, err := randomLandingValue(ctx, tx, "SELECT count(*) FROM app_user WHERE coalesce(display_name,'')<>''", "SELECT display_name FROM app_user WHERE coalesce(display_name,'')<>'' ORDER BY id LIMIT 1 OFFSET $1", "Guest player")
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, map[string]string{"cardName": card, "displayName": player})
}

type homePreviews struct {
	Commanders []map[string]any `json:"commanders"`
	Cards      []map[string]any `json:"cards"`
}

func (s service) communityHomePreviews(ctx context.Context, q queryer, lang string) (homePreviews, error) {
	var previews homePreviews
	var key string
	cache := s.communityCache
	if cache != nil {
		var revision int64
		if err := q.QueryRow(ctx, "SELECT revision FROM card_view_revision WHERE id=1").Scan(&revision); err != nil {
			return previews, err
		}
		key = fmt.Sprintf("home-previews:%s:%d", lang, revision)
		if body, ok := cache.get(key, time.Now()); ok {
			cache.previews.hits.Add(1)
			err := json.Unmarshal(body, &previews)
			return previews, err
		}
		cache.previews.misses.Add(1)
		defer cache.previews.built(time.Now())
	}
	var err error
	previews.Commanders, err = communityRandomPreviews(ctx, q, communityCardPredicate(true), nil, 3, lang)
	if err != nil {
		return previews, err
	}
	previews.Cards, err = communityRandomPreviews(ctx, q, communityCardPredicate(false), nil, 3, lang)
	if err == nil && cache != nil {
		body, err := json.Marshal(previews)
		if err != nil {
			return previews, err
		}
		cache.put(key, body, time.Now(), time.Minute)
	}
	return previews, err
}

func (s service) communityHome(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	lang := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	if r.URL.Query().Has("lang") {
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return
		}
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	defer tx.Rollback(context.Background())
	result, err := s.communityHomePayload(ctx, tx, lang)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, result)
}

func (s service) communityHomePayload(ctx context.Context, q queryer, lang string) (map[string]any, error) {
	previews, err := s.communityHomePreviews(ctx, q, lang)
	if err != nil {
		return nil, err
	}
	var count int
	if err = q.QueryRow(ctx, "SELECT count(*) FROM deck WHERE visibility='public' AND is_valid").Scan(&count); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, "SELECT d.id FROM deck d WHERE d.visibility='public' AND d.is_valid"+communityDeckRanking+" LIMIT 6")
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		return nil, err
	}
	decks, err := s.communityDeckSummaries(ctx, q, ids, lang)
	if err != nil {
		return nil, err
	}
	return map[string]any{"commanders": previews.Commanders, "cards": previews.Cards, "decks": decks, "publicDeckCount": count}, nil
}
