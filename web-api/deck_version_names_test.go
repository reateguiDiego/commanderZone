package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeckVersionCardNamesFollowCardLanguage(t *testing.T) {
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

	owner, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	card, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := tx.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC()
	exec(`INSERT INTO app_user(id,email,display_name,password,card_language,created_at,updated_at) VALUES($1,$2,'History test','test','es',$3,$3)`, owner, owner+"@example.test", now)
	name := "History card " + card
	exec(`INSERT INTO card(id,scryfall_id,name,normalized_name,set_code,collector_number,colors,color_identity,legalities,image_uris,layout,commander_legal,all_parts,produced_mana,prices,card_faces,face_stats,updated_at) VALUES($1,$1,$2,$2,$3,'1','[]','[]','{}','{}','normal',true,'[]','[]','{}','[]','{}',$4)`, card, name, card[:8], now)
	exec(`INSERT INTO card_print(scryfall_id,normalized_name,set_code,collector_number,default_name,default_lang,default_image_uris,default_card_faces,layout,commander_legal,updated_at) VALUES($1,$2,$3,'1',$2,'en','{}','[]','normal',true,$4)`, card, name, card[:8], now)
	exec(`INSERT INTO card_print_locale(print_scryfall_id,lang,name,printed_name,image_uris,card_faces,updated_at) VALUES($1,'es',$2,'Carta traducida','{}','[]',$3)`, card, name, now)

	changes := []versionChange{{Cards: []versionDelta{{ID: card}, {ID: card}}}}
	for _, test := range []struct{ lang, want string }{{"es", "Carta traducida"}, {"fr", name}, {"en", name}} {
		exec(`UPDATE app_user SET card_language=$2 WHERE id=$1`, owner, test.lang)
		names, e := deckVersionCardNames(ctx, tx, owner, changes)
		if e != nil || names[card] != test.want {
			t.Fatalf("language %s: got %q, want %q, error %v", test.lang, names[card], test.want, e)
		}
	}
}
