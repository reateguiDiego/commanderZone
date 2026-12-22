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

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOwnedDeckDuplicateWithSnapshots(t *testing.T) {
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
	owner, other, folder, source, card := id(), id(), id(), id(), id()
	defer func() {
		db.Exec(ctx, `DELETE FROM deck WHERE owner_id=ANY($1)`, []string{owner, other})
		db.Exec(ctx, `DELETE FROM deck_folder WHERE owner_id=$1`, owner)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, []string{owner, other})
		db.Exec(ctx, `DELETE FROM card WHERE id=$1`, card)
	}()
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, user := range []string{owner, other} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, user, user+"@example.test", user[len(user)-20:], now)
	}
	exec(`INSERT INTO deck_folder(id,owner_id,name,visibility,created_at,updated_at) VALUES($1,$2,'Folder','private',$3,$3)`, folder, owner, now)
	exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,folder_id,background_name,sleeves_name,is_valid,slug,created_at,updated_at) VALUES($1,$2,$3,'Original','commander','private',$4,'free_1','facedown_card',true,$5,$6,$6)`, source, owner, other, folder, "source-"+source, now)
	exec(`INSERT INTO card(id,scryfall_id,name,normalized_name,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,updated_at) VALUES($1,$1,'Forest','forest','[]','["G"]','{}','{}','normal',true,'[]','["G"]','{}','[]','{}',now())`, card)
	for _, section := range []string{"main", "maybeboard"} {
		exec(`INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,2,$4,$5)`, id(), source, card, section, now)
	}
	exec(`INSERT INTO deck_analysis_snapshot(id,deck_id,deck_hash,options_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,'hash','options','a','s','m','c','r','{"fixture":true}',$3,$3,$3)`, id(), source, now)
	exec(`INSERT INTO deck_advanced_analysis_snapshot(id,deck_id,deck_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,monte_carlo_version,monte_carlo_runs,monte_carlo_seed,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,'hash','a','s','m','c','r','mc',100,'seed','{"fixture":true}',$3,$3,$3)`, id(), source, now)
	exec(`INSERT INTO deck_editor_token_snapshot(id,deck_id,deck_hash,card_language,payload_version,token_data_version,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,'hash','en','v2','v','{"fixture":true}',$3,$3,$3)`, id(), source, now)
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(user, body string, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/decks/"+source+"/duplicate", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, user, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	request(other, `{"name":"Copy"}`, 404)
	request(owner, `{"name":"original"}`, 409)
	request(owner, `{"name":"Copy","visibility":"unknown"}`, 400)
	request(owner, `{"name":"Copy","folderId":"missing"}`, 404)
	result := analysisMap(request(owner, `{"name":"Copy","visibility":"public"}`, 201)["deck"])
	target := deckString(result["id"])
	if target == "" || target == source || result["creatorUserId"] != other || result["folderId"] != folder || result["valid"] != true || result["visibility"] != "public" || result["publicSlug"] == nil || result["backgroundName"] != "free_1" || len(analysisList(result["cards"])) != 2 {
		t.Fatal(result)
	}
	for _, table := range []string{"deck_analysis_snapshot", "deck_advanced_analysis_snapshot", "deck_editor_token_snapshot"} {
		var count int
		if err = db.QueryRow(ctx, "SELECT count(*) FROM "+table+" a JOIN "+table+" b ON a.deck_id=$1 AND b.deck_id=$2 AND a.id<>b.id AND a.result_json::jsonb=b.result_json::jsonb AND a.deck_hash=b.deck_hash AND a.updated_at=b.updated_at", source, target).Scan(&count); err != nil || count != 1 {
			t.Fatal(table, count, err)
		}
	}
	request(owner, `{"name":"copy"}`, 409)
	result = analysisMap(request(owner, `{"name":"Private copy","folderId":null,"backgroundName":"free_2"}`, 201)["deck"])
	if result["folderId"] != nil || result["visibility"] != "private" || result["backgroundName"] != "free_2" {
		t.Fatal(result)
	}
}
