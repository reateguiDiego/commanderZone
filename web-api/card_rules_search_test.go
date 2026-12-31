package main

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"
)

func TestLocalizedRulesKeywords(t *testing.T) {
	rows := strings.Split(strings.TrimSpace(keywordTable), "\n")
	langs := strings.Split(rows[0], "\t")
	seen := map[string]map[string]string{}
	for _, lang := range langs {
		seen[lang] = map[string]string{}
	}
	for _, row := range rows[1:] {
		if len(strings.Split(row, "\t")) != len(langs) {
			t.Fatalf("wrong column count for %q", row)
		}
	}
	for _, entry := range glossarySeed() {
		if got := seen[entry.Lang][entry.Term]; got != "" {
			t.Errorf("%s duplicate term %q for %q and %q", entry.Lang, entry.Term, got, entry.Oracle)
		}
		seen[entry.Lang][entry.Term] = entry.Oracle
	}
	for lang := range languageLabels {
		if len(seen[lang]) == 0 {
			t.Errorf("missing rules keywords for %s", lang)
		}
	}
}

func TestRulesGlossaryLanguageInference(t *testing.T) {
	words := rulesGlossary{
		"vol": {"fr": "flying", "ca": "flying"},
		"vuela": {"es": "flying"},
		"fliegend": {"de": "flying"},
		"toque mortal": {"es": "deathtouch"},
		"landfall": {"en": "landfall"},
	}
	for _, tc := range []struct{ term, preferred, wantLang, wantOracle string }{
		{"vuela", "en", "es", "flying"},
		{"vol", "ca", "ca", "flying"},
		{"vol", "en", "en", ""},
		{"vol", "", "", ""},
		{"cuando vuela", "en", "es", ""},
		{"gana toque mortal", "en", "es", ""},
		{"vuela fliegend", "pt", "pt", ""},
		{"landfall", "de", "en", "landfall"},
		{"texto libre", "es", "es", ""},
	} {
		if lang, oracle := words.resolve(tc.term, tc.preferred); lang != tc.wantLang || oracle != tc.wantOracle {
			t.Errorf("%q (%s) resolved to %q, %q", tc.term, tc.preferred, lang, oracle)
		}
	}
}

func TestFoldSearchPreservesHangul(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"대지력", "대지력"},
		{norm.NFD.String("비행"), "비행"},
		{"  비행  Vínculo\tVITAL  ", "비행 vinculo vital"},
		{"Daña primero", "dana primero"},
		{"ÉCLAIR", "eclair"},
		{"カード", "カード"},
		{norm.NFD.String("フラッシュバック"), "フラッシュバック"},
		{"ПОЛЁТ", "полет"},
		{"Первый удар", "первый удар"},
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
	for _, table := range []string{"card", "card_print", "card_print_locale", "card_token_relation", "card_search_entry", "card_rules_glossary"} {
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
	add("h", "Zeta", "fr", "Flying", "Vol")
	add("i", "Eta", "fr", "Draw a card.", "Évolution")
	add("j", "Theta", "de", "Flying", "Flugfähigkeit")
	add("k", "Iota", "zhs", "Landfall", "地落")
	add("l", "Kappa", "zht", "Landfall", "每當一個地進戰場。")
	add("m", "Lambda", "ja", "Draw a card.", "カードを１枚引く。")
	add("n", "Mu", "ja", "Flashback", "フラッシュバック")
	add("o", "Nu", "pt", "Vigilance", "Vigilância")
	add("p", "Xi", "it", "Deathtouch", "Tocco letale")
	add("r", "Rho", "ru", "Haste", "Ускорение")
	add("s", "Sigma", "en", "Flashback", "")
	add("t", "Beta", "en", "Draw a card.", "")
	add("u", "Theta", "en", "Flying", "")
	if _, err := tx.Exec(ctx, `UPDATE card SET keywords='["New mechanic"]' WHERE scryfall_id='s';
		INSERT INTO card_rules_glossary(term,lang,label,oracle_term) VALUES('volando','es','Volando','flying')`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := rebuildRulesGlossary(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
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
		SELECT CASE WHEN scryfall_id='e' THEN 'es' ELSE lang END,normalized_name,id,name,normalized_name,normalized_name,now()
		FROM card WHERE scryfall_id NOT IN ('a','c')
		UNION ALL SELECT fallback.lang,normalized_name,id,name,normalized_name,normalized_name,now()
		FROM card CROSS JOIN (VALUES ('ca'),('nl')) fallback(lang) WHERE scryfall_id IN ('a','e')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s := service{db: db}
	glossary, err := s.rulesGlossary(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if glossary["new mechanic"]["en"] != "new mechanic" || glossary["volando"]["es"] != "flying" {
		t.Fatal("glossary refresh lost catalog terms or manual aliases")
	}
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
		{"lang=fr&oracleTextA=vol", 1, "h"},
		{"lang=en&oracleTextA=fliegend", 1, "u"},
		{"lang=en&oracleTextA=acción+vuela", 0, ""},
		{"lang=en&oracleTextA=vínculo+vital.+vuela", 1, "t"},
		{"lang=en&oracleTextA=fliegend&oracleTextB=vuela&oracleTextMode=or", 2, "t"},
		{"lang=de&oracleTextA=fliegend", 1, "j"},
		{"lang=de&oracleTextA=Flugfähigkeit", 1, "j"},
		{"lang=zhs&oracleTextA=地落", 1, "k"},
		{"lang=zht&oracleTextA=地落", 1, "l"},
		{"lang=zht&oracleTextA=进战场", 0, ""},
		{"lang=ja&oracleTextA=カード&oracleTextExact=true", 1, "m"},
		{"lang=ja&oracleTextA=フラッシュバック", 1, "n"},
		{"lang=en&oracleTextA=flash", 0, ""},
		{"lang=en&oracleTextA=flashback", 1, "s"},
		{"lang=ca&oracleTextA=aterratge", 2, "a"},
		{"lang=nl&oracleTextA=landval", 2, "a"},
		{"lang=pt&oracleTextA=vigilancia", 1, "o"},
		{"lang=it&oracleTextA=tocco+letale", 1, "p"},
		{"lang=ru&oracleTextA=ускорение", 1, "r"},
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
			filter, err := buildSearchFilters(q, entry, glossary)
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
