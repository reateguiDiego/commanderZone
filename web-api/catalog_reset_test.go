package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This test intentionally requires a dedicated, empty catalog database.
func TestCatalogResetRestoreCycle(t *testing.T) {
	dsn := os.Getenv("CATALOG_RESET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CATALOG_RESET_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	var cards, decks, active int
	if err = db.QueryRow(ctx, "SELECT current_database(),(SELECT count(*) FROM card),(SELECT count(*) FROM deck_card),(SELECT count(*) FROM game WHERE status='active')").Scan(&database, &cards, &decks, &active); err != nil {
		t.Fatal(err)
	}
	if database != "commanderzone_test_phase123_restore" || cards != 0 || decks != 0 || active != 0 {
		t.Fatal("requires dedicated empty reset test database")
	}
	t.Setenv("DATABASE_URL", dsn)
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	user, deck, cardOne, cardTwo, rowOne, rowTwo := id(), id(), id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	file := func(cards ...string) string {
		list := []map[string]any{}
		for _, card := range cards {
			list = append(list, map[string]any{"id": card, "oracle_id": card, "name": "Forest " + card[:8], "type_line": "Basic Land — Forest", "oracle_text": "{T}: Add {G}.", "cmc": 0, "layout": "normal", "colors": []string{}, "color_identity": []string{"G"}, "legalities": map[string]string{"commander": "legal"}, "image_uris": map[string]string{"normal": "https://example.test/forest.png"}, "image_status": "highres_scan", "set": "tst", "set_name": "Test Set", "rarity": "common", "collector_number": card[:8], "lang": "en", "produced_mana": []string{"G"}})
		}
		raw, e := json.Marshal(list)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(t.TempDir(), "cards.json")
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	all := file(cardOne, cardTwo)
	if err = syncCatalog([]string{"--file=" + all}); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)", user, user+"@example.test", user[:20], now)
	exec("INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,'Reset fixture','commander','private',false,$1,$3,$3)", deck, user, now)
	for _, item := range []struct {
		id, card, section string
		quantity          int
	}{{rowOne, cardOne, "main", 7}, {rowTwo, cardTwo, "commander", 1}} {
		exec("INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) SELECT $1,$2,id,$3,$4,$5 FROM card WHERE scryfall_id=$6", item.id, deck, item.quantity, item.section, now, item.card)
	}
	check := func(query string, want int) {
		t.Helper()
		var n int
		if e := db.QueryRow(ctx, query).Scan(&n); e != nil || n != want {
			t.Fatalf("%s: got %d want %d err=%v", query, n, want, e)
		}
	}
	if err = catalogReset([]string{"--stage=prepare"}); err == nil {
		t.Fatal("prepare without confirmation succeeded")
	}
	if err = catalogReset([]string{"--stage=prepare", "--confirm"}); err != nil {
		t.Fatal(err)
	}
	check("SELECT count(*) FROM card", 0)
	check("SELECT count(*) FROM deck_card", 0)
	check("SELECT count(*) FROM card_catalog_reset_deck_card_backup", 2)
	if err = catalogReset([]string{"--stage=prepare", "--confirm"}); err == nil {
		t.Fatal("overwrote pending backup")
	}
	if err = syncCatalog([]string{"--file=" + file(cardOne)}); err != nil {
		t.Fatal(err)
	}
	if err = catalogReset([]string{"--stage=restore"}); err == nil {
		t.Fatal("incomplete restoration claimed success")
	}
	check("SELECT count(*) FROM deck_card", 1)
	check("SELECT count(*) FROM card_catalog_reset_deck_card_backup", 2)
	if err = syncCatalog([]string{"--file=" + all}); err != nil {
		t.Fatal(err)
	}
	if err = catalogReset([]string{"--stage=restore"}); err != nil {
		t.Fatal(err)
	}
	check("SELECT count(*) FROM deck_card", 2)
	check("SELECT count(*) FROM card_catalog_reset_deck_card_backup", 0)
	check("SELECT count(*) FROM card_print", 2)
	var matches int
	err = db.QueryRow(ctx, "SELECT count(*) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.updated_at=$2 AND ((dc.id=$3 AND c.scryfall_id=$4 AND dc.quantity=7 AND dc.section='main') OR (dc.id=$5 AND c.scryfall_id=$6 AND dc.quantity=1 AND dc.section='commander'))", deck, now, rowOne, cardOne, rowTwo, cardTwo).Scan(&matches)
	if err != nil || matches != 2 {
		t.Fatalf("restored data mismatch: %d %v", matches, err)
	}
	if err = catalogReset([]string{"--stage=restore"}); err != nil {
		t.Fatal(err)
	}
	check("SELECT count(*) FROM deck_card", 2)
}
