package main

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"
)

func TestFoldSearchPreservesHangul(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"대지력", "대지력"},
		{norm.NFD.String("비행"), "비행"},
		{"  비행  Vínculo\tVITAL  ", "비행 vinculo vital"},
		{"Daña primero", "dana primero"},
		{"ÉCLAIR", "eclair"},
	} {
		if got := foldSearch(tc.input); got != tc.want {
			t.Errorf("foldSearch(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestRulesSearchAcrossPrintings(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, table := range []string{"card", "card_print", "card_print_locale", "card_token_relation", "card_search_entry"} {
		if _, err := tx.Exec(ctx, "CREATE TEMP TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)"); err != nil {
			t.Fatal(err)
		}
	}
	add := func(id, name, lang, oracle, printed string, faces ...any) {
		t.Helper()
		data := map[string]any{
			"id": id, "name": name, "lang": lang, "set": "test", "collector_number": id,
			"type_line": "Creature", "oracle_text": oracle, "printed_text": printed,
			"legalities": map[string]any{"commander": "legal"}, "card_faces": faces,
		}
		if ok, err := importPrinting(ctx, tx, data, nil, false); err != nil || !ok {
			t.Fatalf("import %s: %v", id, err)
		}
	}
	add("a", "Alpha", "en", "Landfall — Draw a card.", "")
	add("b", "Alpha", "es", "Landfall — Draw a card.", "")
	add("c", "Alpha", "es", "Landfall — Draw a card.", "Roba una carta. Acción.")
	add("d", "Beta", "es", "Draw a card.", "")
	add("e", "Gamma", "en", "Landfall — Gain life.", "", map[string]any{"name": "Acción", "type_line": "Vuela"})
	add("f", "Delta", "ko", "Landfall — Draw a card.", "대지력 — 카드를 한 장 뽑는다.")
	add("g", "Epsilon", "ko", "Flying", "비행")
	// Older imports escaped non-ASCII characters in the stored JSON.
	escapedFaces := `[{"oracle_text":"First strike","printed_text":"Acciones. Da\u00f1a primero."},{"printedText":"V\u00ednculo vital. Vuela.","oracleText":"Lifelink"}]`
	for _, table := range []string{"card", "card_print_locale"} {
		if _, err := tx.Exec(ctx, "UPDATE "+table+" SET card_faces=$1::json WHERE name='Beta'", escapedFaces); err != nil {
			t.Fatal(err)
		}
	}
	var oracle, printed string
	if err := upsertPrintViews(ctx, tx, "c", nil, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "SELECT oracle_text,printed_text FROM card_print_locale WHERE print_scryfall_id='c'").Scan(&oracle, &printed); err != nil || oracle != "Landfall — Draw a card." || printed != "Roba una carta. Acción." {
		t.Fatalf("locale fields: %q, %q, %v", oracle, printed, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO card_search_entry(lang,dedupe_key,card_id,name,sort_name,normalized_name,updated_at)
		SELECT CASE WHEN lang='ko' THEN 'ko' ELSE 'es' END,normalized_name,id,name,normalized_name,normalized_name,now()
		FROM card WHERE scryfall_id IN ('b','d','e','f','g')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s := service{db: db}
	for _, tc := range []struct {
		query string
		total int64
		first string
	}{
		{"oracleTextA=landfall", 2, "b"},
		{"oracleTextA=aterrizaje", 1, "b"},
		{"oracleTextA=accion", 2, "b"},
		{"oracleTextA=accion&oracleTextExact=true", 1, "b"},
		{"oracleTextA=vuela", 1, "d"},
		{"oracleTextA=da%C3%B1a+primero", 1, "d"},
		{"oracleTextA=vinculo+vital&oracleTextExact=true", 1, "d"},
		{"oracleTextA=primero.+lifelink", 0, ""},
		{"oracleTextA=lifelink", 1, "d"},
		{"oracleTextA=accion&oracleTextB=landfall", 1, "b"},
		{"oracleTextA=vuela&oracleTextB=landfall&oracleTextMode=or", 3, "b"},
		{"oracleTextA=%25", 0, ""},
		{"lang=ko&oracleTextA=대지력", 1, "f"},
		{"lang=ko&oracleTextA=" + norm.NFD.String("비행") + "&oracleTextExact=true", 1, "g"},
	} {
		q, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		lang := q.Get("lang")
		if lang == "" {
			lang = "es"
		}
		for _, entry := range []bool{true, false} {
			filter, err := buildSearchFilters(q, entry)
			if err != nil {
				t.Fatal(err)
			}
			result, err := s.searchOrderedCards(ctx, filter, nil, "", lang, "name_asc", false, false, entry, 0, 1)
			if err != nil || result.Total != tc.total || (tc.total > 0 && (len(result.IDs) != 1 || result.IDs[0] != tc.first)) {
				t.Fatalf("%s entry=%v: got %+v, %v", tc.query, entry, result, err)
			}
		}
	}
}
