package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEditorTokenRelationsAndSnapshotInvalidation(t *testing.T) {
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
	owner, deck, source, source2, token, alternate, token2, missing := id(), id(), id(), id(), id(), id(), id(), id()
	oracle := id()
	cards := []string{source, source2, token, alternate, token2}
	defer func() {
		db.Exec(ctx, `DELETE FROM deck WHERE id=$1`, deck)
		db.Exec(ctx, `DELETE FROM card_token_relation WHERE source_scryfall_id=ANY($1)`, []string{source, source2})
		db.Exec(ctx, `DELETE FROM card WHERE id=ANY($1)`, cards)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, owner)
	}()
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, owner, owner+"@example.test", owner[len(owner)-20:], now)
	exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,'Tokens','commander','private',true,$1,$3,$3)`, deck, owner, now)
	for _, card := range cards {
		oid := card
		if card == token || card == alternate {
			oid = oracle
		}
		exec(`INSERT INTO card(id,scryfall_id,oracle_id,name,normalized_name,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,lang,updated_at) VALUES($1,$1,$2,$3,$3,'[]','[]','{}','{"normal":"https://example.test/token.png"}','normal',true,'[]','[]','{}','[]','{}','en',$4)`, card, oid, "fixture-"+card, now)
	}
	for _, card := range []string{source, source2} {
		exec(`INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,1,'main',$4)`, id(), deck, card, now)
	}
	for _, pair := range [][2]string{{source, token}, {source, alternate}, {source, token2}, {source, missing}, {source2, token}} {
		exec(`INSERT INTO card_token_relation(source_scryfall_id,source_oracle_id,token_scryfall_id,token_name,updated_at) VALUES($1,$1,$2,'Token',$3)`, pair[0], pair[1], now)
	}
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(path string) map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/decks/"+deck+"/tokens"+path, nil)
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, owner, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("got %d: %s", w.Code, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	full := request("")
	if len(analysisList(full["data"])) != 2 || len(analysisList(full["unresolved"])) != 0 {
		t.Fatal(full)
	}
	first := request("/editor")
	if len(analysisList(first["data"])) != 3 || len(analysisMap(first["tokens"])) != 2 || len(analysisList(first["unresolved"])) != 1 {
		t.Fatal(first)
	}
	if analysisPath(first, "snapshot", "payloadVersion") != "deck_editor_tokens_v5" || analysisPath(first, "snapshot", "hit") != false {
		t.Fatal(first)
	}
	second := request("/editor")
	if analysisPath(second, "snapshot", "hit") != true {
		t.Fatal(second)
	}
	exec(`UPDATE card_locale_revision SET revision=revision+1 WHERE id=1`)
	third := request("/editor")
	if analysisPath(third, "snapshot", "reason") != "token_data_changed" || analysisPath(third, "snapshot", "hit") != false {
		t.Fatal(third)
	}
	exec(`UPDATE card_token_relation SET updated_at=updated_at+interval '2 seconds' WHERE source_scryfall_id=$1 AND token_scryfall_id=$2`, source, token)
	fourth := request("/editor")
	if analysisPath(fourth, "snapshot", "reason") != "token_data_changed" {
		t.Fatal(fourth)
	}
	exec(`UPDATE deck_editor_token_snapshot SET payload_version='deck_editor_tokens_v2' WHERE deck_id=$1`, deck)
	if fifth := request("/editor"); analysisPath(fifth, "snapshot", "reason") != "payload_version_changed" {
		t.Fatal(fifth)
	}
}
