package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadPrecons(t *testing.T) {
	card := mtgjsonCard{Name: "Partner", Count: 1}
	card.Identifiers.ScryfallID = "test-print"
	land := card
	land.Name, land.Count, land.Identifiers.ScryfallID = "Island", 98, "test-land"
	deck := mtgjsonDeck{
		Type: "Commander Deck", Name: "Two partners", Code: "TST",
		ReleaseDate: "2020-01-01", Source: "https://magic.wizards.com/",
		Commander: []mtgjsonCard{card, card}, MainBoard: []mtgjsonCard{land},
	}
	deck.Commander[1].Name = "Other partner"
	deck.Commander[1].Identifiers.ScryfallID = "test-partner"
	archive := func() []byte {
		t.Helper()
		var buffer bytes.Buffer
		gz := gzip.NewWriter(&buffer)
		tarFile := tar.NewWriter(gz)
		collector := deck
		collector.Name = "Two partners Collector's Edition (FINAL FANTASY X)"
		for name, data := range map[string]mtgjsonDeck{
			"Other.json": {Type: "Standard Deck"},
			"Partners_TST.json": deck,
			"Collector_TST.json": collector,
		} {
			raw, err := json.Marshal(map[string]any{"data": data})
			if err != nil {
				t.Fatal(err)
			}
			if err = tarFile.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(raw))}); err != nil {
				t.Fatal(err)
			}
			if _, err = tarFile.Write(raw); err != nil {
				t.Fatal(err)
			}
		}
		if err := tarFile.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	raw := archive()
	lists, err := readPrecons(bytes.NewReader(raw))
	if err != nil || len(lists) != 1 || lists[0].ID != "Partners_TST" || len(lists[0].Cards) != 3 ||
		lists[0].Cards[1].Section != "commander" || lists[0].Cards[2].Quantity != 98 {
		t.Fatalf("unexpected catalog: %+v, %v", lists, err)
	}
	if _, err = readPrecons(bytes.NewReader(raw[:len(raw)-5])); err == nil {
		t.Fatal("accepted a truncated archive")
	}
	deck.MainBoard[0].Count--
	if _, err = readPrecons(bytes.NewReader(archive())); err == nil {
		t.Fatal("accepted a partial list")
	}
}

func TestCommunityPreconCopy(t *testing.T) {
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
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	newID := func() string {
		id, err := deckUUID()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	viewer, leader, land, id := newID(), newID(), newID(), newID()
	exec(`INSERT INTO app_user(id,email,display_name,password,card_language,created_at,updated_at)
		VALUES($1,$2,'Library test','test','es',now(),now())`, viewer, viewer+"@example.test")
	for _, c := range []struct{ id, name, kind string }{
		{leader, "Leader " + id, "Legendary Creature — Elf"},
		{land, "Forest " + id, "Basic Land — Forest"},
	} {
		exec(`INSERT INTO card(id,scryfall_id,name,normalized_name,set_code,collector_number,type_line,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,updated_at)
			VALUES($1,$1,$2,$2,$3,'1',$4,'[]','["G"]','{"commander":"legal"}','{}','normal',true,'[]','[]','{}','[]','{}',now())`, c.id, c.name, c.id[:8], c.kind)
	}
	cards := []preconCard{
		{Name: "Leader " + id, ScryfallID: leader, Section: "commander", Quantity: 1},
		{Name: "Forest " + id, ScryfallID: land, Section: "main", Quantity: 99},
	}
	exec(`INSERT INTO card_print(scryfall_id,normalized_name,set_code,collector_number,default_name,default_lang,default_image_uris,default_card_faces,layout,commander_legal,updated_at)
		VALUES($1,$2,$3,'1',$2,'en','{}','[]','normal',true,now())`, leader, cards[0].Name, leader[:8])
	exec(`INSERT INTO card_print_locale(print_scryfall_id,lang,name,printed_name,image_uris,card_faces,updated_at)
		VALUES($1,'es',$2,$3,'{}','[]',now())`, leader, cards[0].Name, "Líder "+id)
	exec(`INSERT INTO commander_precon(id,name,set_code,released_on,source_url,cards)
		VALUES($1,'Library test','TST','2020-01-01','https://magic.wizards.com/',$2)`, id, cards)
	collectorID := newID()
	exec(`INSERT INTO commander_precon(id,name,set_code,released_on,source_url,cards)
		VALUES($1,'Library test Collector’s Edition','TST','2020-01-01','https://magic.wizards.com/',$2)`, collectorID, cards)
	page, err := preconPage(ctx, tx, "es", "TST", "Líder "+id, 1, 20)
	if err != nil || page["total"] != 1 {
		t.Fatalf("filtered catalog: %v, %v", page, err)
	}
	if _, err := preconDetail(ctx, tx, collectorID, "es"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected hidden collector edition, got %v", err)
	}
	if _, err := copyPrecon(ctx, tx, collectorID, viewer, "es"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected hidden collector edition on copy, got %v", err)
	}
	detail, err := preconDetail(ctx, tx, id, "es")
	if err != nil {
		t.Fatal(err)
	}
	deck := analysisMap(detail["deck"])
	if deck["valid"] != true || len(analysisList(deck["commanders"])) != 1 || deck["canonicalPath"] != "/community/precons/"+id+"/" {
		t.Fatalf("incorrect precon: %v", deck)
	}
	copy, err := copyPrecon(ctx, tx, id, viewer, "es")
	if err != nil {
		t.Fatal(err)
	}
	saved := analysisMap(copy["deck"])
	_, counts := deckSections(analysisList(saved["cards"]))
	if saved["visibility"] != "private" || saved["creatorUserId"] != viewer || saved["valid"] != true || counts["playableTotal"] != 100 {
		t.Fatalf("incorrect copy: %v", saved)
	}
	cards[1].ScryfallID = newID()
	exec("UPDATE commander_precon SET cards=$2 WHERE id=$1", id, cards)
	if _, err = copyPrecon(ctx, tx, id, viewer, "es"); !errors.Is(err, errPreconIncomplete) {
		t.Fatalf("expected a missing card error, got %v", err)
	}
}
