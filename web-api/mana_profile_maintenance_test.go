package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestManaProfileClassification(t *testing.T) {
	cases := []struct {
		name, typeLine, text string
		colors               []string
		flags                map[string]any
		expected             map[string]any
	}{
		{"forest", "Basic Land — Forest", "{T}: Add {G}.", []string{"G"}, map[string]any{"is_land": true}, map[string]any{"is_basic_land": true, "land_cycle_type": "basic", "usable_turn_one": true}},
		{"breeding pool", "Land — Forest Island", "As this land enters, you may pay 2 life. If you don't, it enters tapped.", []string{"G", "U"}, map[string]any{"is_land": true}, map[string]any{"land_cycle_type": "shockland", "requires_life_payment": true, "enters_tapped_conditionally": true, "is_color_fixing": true}},
		{"polluted delta", "Land", "{T}, Pay 1 life, Sacrifice this land: Search your library for an Island or Swamp card, put it onto the battlefield, then shuffle.", nil, map[string]any{"is_land": true}, map[string]any{"is_fetchland": true, "can_fetch_typed_nonbasic": true, "fetch_life_payment": true, "usable_turn_one": false}},
		{"sol ring", "Artifact", "{T}: Add {C}{C}.", []string{"C"}, map[string]any{"is_artifact": true}, map[string]any{"mana_source_category": "mana_rock", "is_fast_mana": true, "is_permanent_ramp": true}},
		{"dark ritual", "Instant", "Add {B}{B}{B}.", []string{"B"}, map[string]any{"is_instant": true}, map[string]any{"mana_source_category": "ritual", "is_burst_mana": true, "is_permanent_ramp": false}},
		{"cultivate", "Sorcery", "Search your library for up to two basic land cards, reveal those cards, put one onto the battlefield tapped and the other into your hand, then shuffle.", nil, map[string]any{"is_sorcery": true}, map[string]any{"mana_source_category": "land_ramp", "is_land_search_to_battlefield": true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			row := map[string]any{"name": c.name, "normalized_name": c.name, "type_line": c.typeLine, "oracle_text": c.text, "produced_mana": c.colors}
			for k, v := range c.flags {
				row[k] = v
			}
			p := manaProfile(row)
			for k, want := range c.expected {
				if p[k] != want {
					t.Errorf("%s = %v, want %v", k, p[k], want)
				}
			}
		})
	}
}

func TestManaProfileRebuildPersistence(t *testing.T) {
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
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE card_oracle_profile (oracle_id uuid PRIMARY KEY, name text, normalized_name text, type_line text, oracle_text text, produced_mana jsonb, is_land boolean)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE card_mana_profile (LIKE public.card_mana_profile INCLUDING ALL)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE deck_analysis_data_version (LIKE public.deck_analysis_data_version INCLUDING ALL)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO card_oracle_profile VALUES ($1,'Forest','forest','Basic Land — Forest','{T}: Add {G}.','["G"]',true)`, id)
	if err != nil {
		t.Fatal(err)
	}
	var before, after, category string
	for i := 0; i < 2; i++ {
		if err = rebuildDerivedProfiles(ctx, tx, "card_mana_profile", "mana", "", manaProfile); err != nil {
			t.Fatal(err)
		}
		if err = tx.QueryRow(ctx, `SELECT mana_source_category FROM card_mana_profile WHERE oracle_id=$1`, id).Scan(&category); err != nil || category != "land" {
			t.Fatal(category, err)
		}
		if err = tx.QueryRow(ctx, `SELECT version FROM deck_analysis_data_version WHERE key='mana'`).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			before = after
		} else if before != after {
			t.Fatal("version changed on identical rebuild")
		}
	}
}

func TestManaProfileCatalogParity(t *testing.T) {
	dsn := os.Getenv("MANA_PARITY_DATABASE_URL")
	if dsn == "" {
		t.Skip("catalogue parity database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(ctx, `SELECT to_jsonb(p),to_jsonb(m)-'updated_at' FROM card_oracle_profile p JOIN card_mana_profile m USING(oracle_id)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	processed := 0
	mismatches := map[string]int{}
	examples := map[string]string{}
	for rows.Next() {
		var oracle, expected map[string]any
		if err = rows.Scan(&oracle, &expected); err != nil {
			t.Fatal(err)
		}
		actual := manaProfile(oracle)
		for key, want := range expected {
			got, _ := json.Marshal(actual[key])
			target, _ := json.Marshal(want)
			if string(got) != string(target) {
				mismatches[key]++
				if examples[key] == "" {
					examples[key] = fmt.Sprintf("%s: Go %s, stored %s", oracle["name"], got, target)
				}
			}
		}
		processed++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if processed == 0 {
		t.Fatal("empty catalogue")
	}
	t.Logf("Compared %d profiles", processed)
	for field, count := range mismatches {
		t.Errorf("%s: %d mismatches; %s", field, count, examples[field])
	}
}
