package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSemanticArchetypes(t *testing.T) {
	row := map[string]any{"name": "Panharmonicon", "normalized_name": "panharmonicon", "is_artifact": true, "oracle_text": "If a triggered ability triggers an additional time."}
	signals := semanticArchetypes(row, semanticRoles(row))
	for key, want := range map[string]int{"artifacts": 4, "blink": 5, "aristocrats": 5, "sacrifice": 5} {
		if signals[key].weight != want {
			t.Errorf("%s: got %+v", key, signals[key])
		}
	}
	row = map[string]any{"oracle_text": "Choose a creature type. Creatures you control get +1/+1.", "type_line": "Artifact — Equipment"}
	signals = semanticArchetypes(row, semanticRoles(row))
	if signals["typal"].evidence != "creature type text" || signals["voltron"].weight != 3 {
		t.Fatal(signals)
	}
}

func TestSemanticArchetypePersistence(t *testing.T) {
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
	for _, table := range []string{"card_oracle_profile", "card_archetype_signal", "external_card_tag", "card_board_wipe_profile", "combo_analysis_profile", "deck_analysis_data_version"} {
		if _, err = tx.Exec(ctx, "CREATE TEMP TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)"); err != nil {
			t.Fatal(err)
		}
	}
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"oracle_id": id, "name": "Panharmonicon", "normalized_name": "panharmonicon", "is_artifact": true, "oracle_text": "Triggers an additional time."}
	// Minimal source columns for the classifier; replacing the temporary schema avoids unrelated catalog constraints.
	if _, err = tx.Exec(ctx, `DROP TABLE pg_temp.card_oracle_profile`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE card_oracle_profile (oracle_id varchar(36) PRIMARY KEY,name text,normalized_name text,is_artifact bool,oracle_text text)`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO card_oracle_profile VALUES ($1,$2,$3,$4,$5)`, id, row["name"], row["normalized_name"], row["is_artifact"], row["oracle_text"]); err != nil {
		t.Fatal(err)
	}
	manualID, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO card_archetype_signal(id,oracle_id,archetype,weight,source,evidence,updated_at) VALUES($1,$2,'blink',9,'manual','manual',now())`, manualID, id); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = rebuildSemanticArchetypes(ctx, tx); err != nil {
			t.Fatal(err)
		}
		var weight int
		if err = tx.QueryRow(ctx, `SELECT weight FROM card_archetype_signal WHERE oracle_id=$1 AND archetype='blink'`, id).Scan(&weight); err != nil || weight != 9 {
			t.Fatal(weight, err)
		}
		if err = tx.QueryRow(ctx, `SELECT weight FROM card_archetype_signal WHERE oracle_id=$1 AND archetype='artifacts'`, id).Scan(&weight); err != nil || weight != 4 {
			t.Fatal(weight, err)
		}
	}
}

