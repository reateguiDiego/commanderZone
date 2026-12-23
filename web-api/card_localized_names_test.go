package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLocalizedDoubleFaceNames(t *testing.T) {
	row := map[string]any{"name": "Front // Back", "card_faces": []any{map[string]any{"name": "Front", "printed_name": " Frente "}, map[string]any{"name": "Back", "printedName": "Dorso"}}}
	view := localizationView(row)
	if view["name"] != "Frente // Dorso" || view["printedName"] != "Frente // Dorso" {
		t.Fatal(view)
	}
	faces := analysisList(view["cardFaces"])
	if analysisMap(faces[0])["name"] != "Frente" || analysisMap(faces[1])["name"] != "Dorso" {
		t.Fatal(faces)
	}
	canonical := localizationPayload(row, false)
	if canonical["name"] != "Front // Back" || analysisMap(analysisList(canonical["cardFaces"])[0])["name"] != "Front" {
		t.Fatal(canonical)
	}
	row["printed_name"] = "Nombre completo"
	if view = localizationView(row); view["name"] != "Nombre completo" {
		t.Fatal(view)
	}
	delete(row, "printed_name")
	delete(analysisMap(analysisList(row["card_faces"])[1]), "printedName")
	if view = localizationView(row); view["name"] != "Frente // Back" {
		t.Fatal(view)
	}
}

func TestLocalizedDisplayNamesCatalog(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(ctx, `SELECT l.print_scryfall_id FROM card_print_locale l JOIN card c ON c.scryfall_id=l.print_scryfall_id WHERE l.lang='es' AND coalesce(l.printed_name,'')='' AND json_array_length(l.card_faces)>1 AND l.card_faces->0->>'printed_name' IS NOT NULL AND lower(coalesce(l.image_status,'')) NOT IN ('missing','placeholder') ORDER BY l.print_scryfall_id LIMIT 100`)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		t.Fatal("no double-faced fixtures")
	}
	names, err := localizedDisplayNames(ctx, db, ids, "es")
	if err != nil {
		t.Fatal(err)
	}
	views, err := loadCardViewsFrom(ctx, db, ids, "es", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if names[id] == "" || views[id]["name"] != names[id] {
			t.Errorf("%s: names %q view %v", id, names[id], views[id]["name"])
		}
	}
	t.Logf("Compared %d double-faced card payloads against name-only lookup", len(ids))
}
