package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOwnedBracketFilterAndMetadataFreshness(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	owner := id()
	defer func() {
		db.Exec(ctx, `DELETE FROM deck WHERE owner_id=$1`, owner)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, owner)
	}()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, owner, owner+"@example.test", owner[len(owner)-20:], now)
	versions, err := analysisVersions(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	options := map[string]any{"view": "bracket"}
	for i, name := range []string{"Deck A", "Deck B", "Deck C", "Deck D", "Invalid"} {
		deckID := id()
		valid := i != 4
		exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,$3,'commander','private',$4,$1,$5,$5)`, deckID, owner, name, valid, now)
		hash, err := analysisDeckHash(ctx, db, deckID, options)
		if err != nil {
			t.Fatal(err)
		}
		bracket := 3
		if i == 1 {
			bracket = 4
		}
		raw, _ := json.Marshal(map[string]any{"bracket": map[string]any{"bracket": bracket}})
		exec(`INSERT INTO deck_analysis_snapshot(id,deck_id,deck_hash,options_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,$3,$4,'basic_deck_analysis_v2',$5,$6,$7,$8,$9::jsonb,$10,$10,$10)`, id(), deckID, hash, hashJSON(options), versions["semantic"], versions["mana"], versions["combo"], versions["rules"], string(raw), now.Add(-time.Minute))
	}
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(query string, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/decks?"+query, nil)
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, owner, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	first := request("bracket=3&sort=name-asc&limit=2", 200)
	rows := analysisList(first["data"])
	if len(rows) != 2 || analysisMap(rows[0])["name"] != "Deck A" || analysisMap(rows[1])["name"] != "Deck C" {
		t.Fatal(first)
	}
	cursor := deckString(first["nextCursor"])
	if cursor == "" {
		t.Fatal(first)
	}
	second := request("bracket=3&sort=name-asc&limit=2&cursor="+url.QueryEscape(cursor), 200)
	rows = analysisList(second["data"])
	if len(rows) != 1 || analysisMap(rows[0])["name"] != "Deck D" || second["nextCursor"] != nil {
		t.Fatal(second)
	}
	request("bracket=4&sort=name-asc&cursor="+url.QueryEscape(cursor), 400)
	request("bracket=6", 400)
	if rows = analysisList(request("bracket=5", 200)["data"]); len(rows) != 0 {
		t.Fatal(rows)
	}
	rows = analysisList(request("sort=name-asc", 200)["data"])
	if len(rows) != 5 || analysisMap(rows[4])["bracket"] != nil {
		t.Fatal(rows)
	}
	var changed int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM deck_analysis_snapshot b JOIN deck d ON d.id=b.deck_id WHERE d.owner_id=$1 AND b.updated_at>=$2`, owner, now).Scan(&changed); err != nil || changed != 0 {
		t.Fatal(changed, err)
	}
}
