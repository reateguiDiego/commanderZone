package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestVersionNameLength(t *testing.T) {
	for _, test := range []struct {
		name  string
		valid bool
	}{
		{strings.Repeat("á", 36), true},
		{strings.Repeat("a", 37), false},
		{"  ", false},
	} {
		_, err := versionName(test.name)
		if (err == nil) != test.valid {
			t.Errorf("name %q: valid=%t, error=%v", test.name, test.valid, err)
		}
	}
}

func TestDeckVersionsIntegration(t *testing.T) {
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
	newID := func() string {
		id, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	owner, other, deck, card, line := newID(), newID(), newID(), newID(), newID()
	defer func() {
		db.Exec(ctx, `DELETE FROM deck WHERE id=$1`, deck)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, []string{owner, other})
		db.Exec(ctx, `DELETE FROM card WHERE id=$1`, card)
	}()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, user := range []string{owner, other} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, user, user+"@example.test", user[len(user)-20:], now)
	}
	exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,'Versions','commander','private',false,$1,now(),now())`, deck, owner)
	exec(`INSERT INTO card(id,scryfall_id,name,normalized_name,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,updated_at) VALUES($1,$1,'Forest','forest','[]','["G"]','{}','{}','normal',true,'[]','["G"]','{}','[]','{}',now())`, card)
	exec(`INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,1,'main',now())`, line, deck, card)
	secret := []byte("version-test-secret")
	s := service{db: db, secret: secret, visitSecret: secret}
	request := func(user, method, path, body, expectedVersion string, status int, revisions ...string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "/decks/"+deck+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, user, []string{"ROLE_USER"}, now, time.Hour))
		if expectedVersion != "" {
			r.Header.Set("X-Deck-Version", expectedVersion)
		}
		if len(revisions) > 0 {
			r.Header.Set("X-Deck-Revision", revisions[0])
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var result map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
		return result
	}
	state := request(owner, "GET", "/versions", "", "", 200)
	active := deckString(state["activeVersionId"])
	if active == "" {
		t.Fatal("missing working deck")
	}
	if len(analysisList(state["versions"])) != 0 {
		t.Fatal("a new deck should have no saved versions")
	}
	request(other, "GET", "/versions", "", "", 404)
	state = request(owner, "POST", "/versions", `{"name":"Version 1"}`, "", 201)
	if deckString(state["activeVersionId"]) != active || len(analysisList(state["versions"])) != 1 {
		t.Fatal("saving the working deck should create the first named version")
	}
	request(owner, "POST", "/versions", `{"name":"Version 1"}`, "", 422)
	state = request(owner, "POST", "/versions", `{"name":"Alternative"}`, "", 201)
	var alternative string
	for _, raw := range analysisList(state["versions"]) {
		v := analysisMap(raw)
		if v["name"] == "Alternative" {
			alternative = deckString(v["id"])
		}
	}
	if alternative == "" {
		t.Fatal("missing alternative")
	}
	request(owner, "POST", "/versions", `{"name":"Third"}`, "", 201)
	request(owner, "POST", "/versions", `{"name":"Fourth"}`, "", 409)
	request(owner, "PATCH", "/cards/"+line, `{"quantity":2}`, active, 200)
	request(owner, "POST", "/versions", fmt.Sprintf(`{"name":"Stale copy","sourceVersionId":%q,"sourceRevision":0}`, active), "", 409)
	conflict := request(owner, "PATCH", "/cards/"+line, `{"quantity":3}`, active, 409, "0")
	if conflict["code"] != "deck.version_conflict" {
		t.Fatal(conflict)
	}
	detail := request(owner, "GET", "/versions/"+active, "", "", 200)
	changes := analysisList(detail["changes"])
	if len(changes) != 1 {
		t.Fatalf("expected one change: %+v", detail)
	}
	change := deckString(analysisMap(changes[0])["id"])
	request(owner, "POST", "/versions/"+active+"/changes/"+change+"/restore", `{"revision":1}`, "", 200)
	var quantity int
	if err = db.QueryRow(ctx, `SELECT quantity FROM deck_card WHERE deck_id=$1`, deck).Scan(&quantity); err != nil || quantity != 1 {
		t.Fatalf("restored quantity %d: %v", quantity, err)
	}
	request(owner, "POST", "/versions/"+alternative+"/activate", fmt.Sprintf(`{"activeVersionId":%q,"revision":0}`, active), "", 200)
	request(owner, "PATCH", "/cards/"+line, `{"quantity":3}`, active, 409)
	request(owner, "DELETE", "/versions/"+alternative+"?revision=0", "", "", 409)
	request(owner, "PATCH", "/versions/"+active, `{"name":"Original"}`, "", 200)
	request(owner, "DELETE", "/versions/"+active+"?revision=1", "", "", 409)
	request(owner, "DELETE", "/versions/"+active+"?revision=2", "", "", 200)

	var activeLine string
	if err = db.QueryRow(ctx, `SELECT id FROM deck_card WHERE deck_id=$1`, deck).Scan(&activeLine); err != nil {
		t.Fatal(err)
	}
	for quantity := 2; quantity <= 26; quantity++ {
		request(owner, "PATCH", "/cards/"+activeLine, fmt.Sprintf(`{"quantity":%d}`, quantity), alternative, 200)
	}
	detail = request(owner, "GET", "/versions/"+alternative, "", "", 200)
	changes = analysisList(detail["changes"])
	if len(changes) != 20 {
		t.Fatalf("expected 20 retained changes, got %d", len(changes))
	}
	last := deckString(analysisMap(changes[len(changes)-1])["id"])
	request(owner, "POST", "/versions/"+alternative+"/changes/"+last+"/restore", `{"revision":25}`, "", 200)
	if err = db.QueryRow(ctx, `SELECT quantity FROM deck_card WHERE deck_id=$1`, deck).Scan(&quantity); err != nil || quantity != 6 {
		t.Fatalf("restored retained history: quantity %d, %v", quantity, err)
	}
	if err = db.QueryRow(ctx, `SELECT id FROM deck_card WHERE deck_id=$1 AND section='main'`, deck).Scan(&activeLine); err != nil {
		t.Fatal(err)
	}
	request(owner, "POST", "/cards/"+activeLine+"/move", `{"section":"commander","quantity":1}`, alternative, 200)
	detail = request(owner, "GET", "/versions/"+alternative, "", "", 200)
	changes = analysisList(detail["changes"])
	if len(analysisList(analysisMap(changes[0])["cards"])) != 2 {
		t.Fatal("moving a card should record both sections in one change")
	}
	request(owner, "POST", "/cards/"+activeLine+"/move", `{"section":"commander","quantity":2}`, alternative, 400)

	var third string
	if err = db.QueryRow(ctx, `SELECT id FROM deck_versions WHERE deck_id=$1 AND name='Third'`, deck).Scan(&third); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE deck_versions SET cards=jsonb_build_array(jsonb_build_object('i','missing','s','main','q',1)) WHERE id=$1`, third)
	request(owner, "POST", "/versions/"+third+"/activate", fmt.Sprintf(`{"activeVersionId":%q,"revision":0}`, alternative), "", 409)
	var current string
	if err = db.QueryRow(ctx, `SELECT active_version_id FROM deck WHERE id=$1`, deck).Scan(&current); err != nil || current != alternative {
		t.Fatalf("failed activation changed the active version: %s, %v", current, err)
	}
	request(owner, "POST", "/import", `{"decklist":"1 Forest"}`, alternative, 200)
	detail = request(owner, "GET", "/versions/"+alternative, "", "", 200)
	changes = analysisList(detail["changes"])
	if analysisMap(changes[0])["kind"] != "import" {
		t.Fatal("an import should be recorded as one change")
	}
	request(owner, "DELETE", "/versions/"+third+"?revision=0", "", "", 200)
	request(owner, "POST", "/versions", `{"name":"Second slot"}`, "", 201)
	statuses := make(chan int, 2)
	for _, name := range []string{"Concurrent A", "Concurrent B"} {
		go func(name string) {
			r := httptest.NewRequest("POST", "/decks/"+deck+"/versions", strings.NewReader(fmt.Sprintf(`{"name":%q}`, name)))
			r.Header.Set("Authorization", "Bearer "+loginJWT(secret, owner, []string{"ROLE_USER"}, now, time.Hour))
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			statuses <- w.Code
		}(name)
	}
	a, b := <-statuses, <-statuses
	if !((a == 201 && b == 409) || (a == 409 && b == 201)) {
		t.Fatalf("concurrent saves should respect the version limit: %d, %d", a, b)
	}
}
