package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type analysisReleaseProbe struct {
	apiDatabaseTracer
	onRelease func()
}

func (p *analysisReleaseProbe) TraceRelease(pool *pgxpool.Pool, data pgxpool.TraceReleaseData) {
	p.apiDatabaseTracer.TraceRelease(pool, data)
	if p.onRelease != nil {
		callback := p.onRelease
		p.onRelease = nil
		callback()
	}
}

func TestAdvancedAnalysisTransactionBoundary(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	writer, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 1
	config.MinConns = 0
	probe := &analysisReleaseProbe{}
	config.ConnConfig.Tracer = probe
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := func() string {
		value, err := deckUUID()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	owner, deck, card := id(), id(), id()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := writer.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at) VALUES($1,$2,$3,'test',now(),now(),now())`, owner, owner+"@example.test", owner[len(owner)-20:])
	defer func() {
		writer.Exec(context.Background(), "DELETE FROM deck WHERE id=$1", deck)
		writer.Exec(context.Background(), "DELETE FROM app_user WHERE id=$1", owner)
		writer.Exec(context.Background(), "DELETE FROM card WHERE id=$1", card)
	}()
	exec(`INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,'Test','commander','public',true,$1,now(),now())`, deck, owner)
	exec(`INSERT INTO card(id,scryfall_id,name,normalized_name,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,updated_at) VALUES($1,$1,'Forest','forest','[]','["G"]','{}','{}','normal',true,'[]','["G"]','{}','[]','{}',now())`, card)
	exec(`INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES($1,$2,$3,1,'main',now())`, id(), deck, card)
	s := service{db: db}
	request := func(viewer string, want bool) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/decks/"+deck+"/analysis/advanced", nil)
		if ok := s.analysisForDeck(ctx, w, r, deck, "en", true, viewer); ok != want {
			t.Fatalf("unexpected success %v, response %s", ok, w.Body.String())
		}
		if db.Stat().AcquiredConns() != 0 {
			t.Fatal("connection leaked")
		}
		var data map[string]any
		if want && (w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil) {
			t.Fatal(w.Code, w.Body.String())
		}
		return data
	}
	// Change the input exactly between the read and write transactions.
	probe.onRelease = func() {
		exec("UPDATE deck_card SET quantity=2 WHERE deck_id=$1", deck)
	}
	request(owner, false)
	probe.onRelease = func() {
		exec("UPDATE deck SET visibility='private' WHERE id=$1", deck)
	}
	request("", false)
	var rulesVersion string
	if err := writer.QueryRow(ctx, "SELECT version FROM deck_analysis_data_version WHERE key='rules'").Scan(&rulesVersion); err != nil {
		t.Fatal(err)
	}
	probe.onRelease = func() {
		exec("UPDATE deck_analysis_data_version SET version=$1 WHERE key='rules'", id())
	}
	request(owner, false)
	exec("UPDATE deck_analysis_data_version SET version=$1 WHERE key='rules'", rulesVersion)
	var count int
	if err := writer.QueryRow(ctx, "SELECT count(*) FROM deck_advanced_analysis_snapshot WHERE deck_id=$1", deck).Scan(&count); err != nil || count != 0 {
		t.Fatal("stale snapshot saved", count, err)
	}
	before := db.Stat().AcquireCount()
	result := request(owner, true)
	if db.Stat().AcquireCount()-before != 2 || analysisPath(result, "snapshot", "hit") != false {
		t.Fatal("expected separate read and save transactions")
	}
	before = db.Stat().AcquireCount()
	cached := request(owner, true)
	if db.Stat().AcquireCount()-before != 1 || analysisPath(cached, "snapshot", "hit") != true {
		t.Fatal("expected a single cached read")
	}
	if analysisPath(cached, "snapshot", "deckHash") != analysisPath(result, "snapshot", "deckHash") {
		t.Fatal("cached hash differs")
	}
}
