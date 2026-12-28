package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCommunityPageRetriesSerializationOnce(t *testing.T) {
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
	s := service{db: db}
	for _, code := range []string{"40001", "23505"} {
		for _, recoverable := range []bool{true, false} {
			attempts := 0
			result, err := s.communityPage(ctx, func(tx pgx.Tx) (map[string]any, error) {
				attempts++
				if attempts == 1 || !recoverable {
					_, err := tx.Exec(ctx, "DO $$ BEGIN RAISE EXCEPTION 'fixture' USING ERRCODE = '"+code+"'; END $$")
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			})
			if code == "23505" {
				if attempts != 1 || err == nil {
					t.Fatal("unexpected retry for unrelated error")
				}
			} else if attempts != 2 || (err == nil) != recoverable || (recoverable && result["ok"] != true) {
				t.Fatalf("unexpected result after %d attempts: %v, %v", attempts, result, err)
			}
			if db.Stat().AcquiredConns() != 0 {
				t.Fatal("leaked connection")
			}
		}
	}
}

func TestCommunityBracketRefreshAndSnapshotCopy(t *testing.T) {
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
	owner, viewer, deck := id(), id(), id()
	defer func() {
		db.Exec(ctx, `DELETE FROM deck WHERE owner_id=ANY($1)`, []string{owner, viewer})
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, []string{owner, viewer})
	}()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	for _, u := range []string{owner, viewer} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, u, u+"@example.test", u[len(u)-20:], now)
	}
	name := "CZ" + deck[len(deck)-12:]
	exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,public_slug,created_at,updated_at) VALUES($1,$2,$2,$3,'commander','public',true,$1,$1,$4,$4)`, deck, owner, name, now)
	versions, err := analysisVersions(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	options := map[string]any{"view": "bracket"}
	hash, err := analysisDeckHash(ctx, db, deck, options)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO deck_analysis_snapshot(id,deck_id,deck_hash,options_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,$3,$4,'basic_deck_analysis_v2',$5,$6,$7,$8,'{"bracket":{"bracket":4}}',$9,$9,$9)`, id(), deck, hash, hashJSON(options), versions["semantic"], versions["mana"], versions["combo"], versions["rules"], now.Add(-time.Minute))
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, visitSecret: secret, communityCache: &communityReadCache{}, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	read := func() map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/community/decks?q="+name, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	data := read()
	rows := analysisList(data["decks"])
	if len(rows) != 1 || analysisPath(analysisMap(rows[0]), "bracket", "bracket") != float64(4) {
		t.Fatal(data)
	}
	var expected time.Time
	if err = db.QueryRow(ctx, `SELECT updated_at FROM deck_analysis_snapshot WHERE deck_id=$1`, deck).Scan(&expected); err != nil || !expected.Equal(now.Add(-time.Minute)) {
		t.Fatal(expected, err)
	}
	r := httptest.NewRequest("POST", "/community/decks/"+deck+"/copy", nil)
	r.Header.Set("Authorization", "Bearer "+loginJWT(secret, viewer, []string{"ROLE_USER"}, now, time.Hour))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var copied map[string]any
	json.Unmarshal(w.Body.Bytes(), &copied)
	target := deckString(analysisPath(copied, "deck", "id"))
	var count int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM deck_analysis_snapshot WHERE deck_id=$1 AND deck_hash=$2`, target, hash).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	rows = analysisList(read()["decks"])
	if len(rows) != 1 || analysisMap(rows[0])["copies"] != float64(1) {
		t.Fatal(rows)
	}
	r = httptest.NewRequest("POST", "/community/decks/"+deck+"/like", nil)
	r.Header.Set("Authorization", "Bearer "+loginJWT(secret, viewer, []string{"ROLE_USER"}, now, time.Hour))
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || analysisPath(analysisList(read()["decks"])[0].(map[string]any), "likes") != float64(1) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, authenticated := range []bool{true, false} {
		r = httptest.NewRequest("GET", "/community/decks/"+deck, nil)
		if authenticated {
			r.Header.Set("Authorization", "Bearer "+loginJWT(secret, viewer, []string{"ROLE_USER"}, now, time.Hour))
		}
		w = httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var detail map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil || w.Code != 200 || analysisPath(detail, "deck", "likedByViewer") != authenticated || w.Header().Get("X-CZ-Cache") != "" {
			t.Fatal(w.Code, w.Body.String(), err)
		}
	}
	profile := func() string {
		r := httptest.NewRequest("GET", "/community/users/"+owner[len(owner)-20:], nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Header().Get("X-CZ-Cache")
	}
	profile()
	if profile() != "hit" {
		t.Fatal("profile not cached")
	}
	exec("UPDATE app_user SET display_name=$2 WHERE id=$1", owner, "new"+owner[len(owner)-12:])
	if profile() != "miss" {
		t.Fatal("external profile update was not detected")
	}
	// A committed visibility change must invalidate even a warm revision.
	r = httptest.NewRequest("PATCH", "/decks/"+deck, strings.NewReader(`{"visibility":"private"}`))
	r.Header.Set("Authorization", "Bearer "+loginJWT(secret, owner, []string{"ROLE_USER"}, now, time.Hour))
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || len(analysisList(read()["decks"])) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}
