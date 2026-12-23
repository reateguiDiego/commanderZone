package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPhase11CatalogParity(t *testing.T) {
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
	// Read existing generated datasets, excluding metadata that changes on a rebuild.
	rows, err := db.Query(ctx, `SELECT to_jsonb(p)||jsonb_build_object('wipe',to_jsonb(w),'tags',(SELECT jsonb_agg(t.tag_slug ORDER BY t.tag_slug) FROM external_card_tag t WHERE t.oracle_id=p.oracle_id AND t.active AND t.source='scryfall_tagger'),'combo_relevance',c.relevance),
 (SELECT coalesce(jsonb_object_agg(role||'|'||coalesce(subrole,''),jsonb_build_array(source,confidence)),'{}') FROM card_role WHERE oracle_id=p.oracle_id AND active),
 (SELECT coalesce(jsonb_object_agg(role,jsonb_build_array(quality,speed,repeatability,mana_efficiency,conditionality,score,coalesce(notes,''))),'{}') FROM card_role_quality WHERE oracle_id=p.oracle_id),
 (SELECT coalesce(jsonb_object_agg(archetype,jsonb_build_array(weight,evidence)),'{}') FROM card_archetype_signal WHERE oracle_id=p.oracle_id),
 (SELECT coalesce(jsonb_object_agg(condition_key,jsonb_build_array(required_role,required_count,description)),'{}') FROM card_condition WHERE oracle_id=p.oracle_id AND source='rule'),
 (SELECT coalesce(jsonb_object_agg(flag,weight),'{}') FROM card_power_flag WHERE oracle_id=p.oracle_id)
 FROM card_oracle_profile p LEFT JOIN card_board_wipe_profile w USING(oracle_id)
 LEFT JOIN (SELECT oracle_id,CASE WHEN bool_or(produces_win OR produces_infinite_mana OR produces_infinite_damage OR jsonb_exists(features,'lethal_loop') OR coalesce(combo_power_score,0)>=40) THEN 'strong' ELSE 'medium' END relevance FROM combo_analysis_profile CROSS JOIN LATERAL jsonb_array_elements_text(required_oracle_ids) AS required(oracle_id) GROUP BY oracle_id) c ON c.oracle_id=p.oracle_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	counts := map[string]int{}
	roleDiffs := map[string]int{}
	examples := map[string]string{}
	processed := 0
	equal := func(a, b any) bool {
		left, _ := json.Marshal(a)
		right, _ := json.Marshal(b)
		return string(left) == string(right)
	}
	for rows.Next() {
		var row, storedRoles, storedQualities, storedSignals, storedConditions, storedFlags map[string]any
		if err := rows.Scan(&row, &storedRoles, &storedQualities, &storedSignals, &storedConditions, &storedFlags); err != nil {
			t.Fatal(err)
		}
		generated := semanticRoles(row)
		roles := map[string]any{}
		names := []string{}
		for key, r := range generated {
			roles[key] = []any{r.source, r.confidence}
			names = append(names, r.role)
		}
		qs := map[string]any{}
		conditions := semanticConditions(row)
		for key, q := range semanticQualities(row, names, conditions) {
			qs[key] = []any{q.quality, q.speed, q.repeatability, q.efficiency, q.conditionality, q.score, q.notes}
		}
		signals := map[string]any{}
		for key, s := range semanticArchetypes(row, generated) {
			signals[key] = []any{s.weight, s.evidence}
		}
		conds := map[string]any{}
		for _, c := range conditions {
			conds[c.key] = []any{c.role, c.count, c.description}
		}
		row["semantic_fast_mana"] = roles["fast_mana|"] != nil
		flags := map[string]any{}
		for key, weight := range semanticPowerFlags(row) {
			flags[key] = weight
		}
		wipe := analysisMap(row["wipe"])
		delete(wipe, "analysis_hash")
		delete(wipe, "updated_at")
		for key, pair := range map[string][2]any{"roles": {roles, storedRoles}, "quality": {qs, storedQualities}, "archetypes": {signals, storedSignals}, "conditions": {conds, storedConditions}, "flags": {flags, storedFlags}, "board_wipe": {boardWipeProfile(row), wipe}} {
			if !equal(pair[0], pair[1]) {
				counts[key]++
				if examples[key] == "" {
					examples[key] = deckString(row["name"])
				}
			}
		}
		for key, value := range roles {
			if !equal(value, storedRoles[key]) {
				roleDiffs["generated "+key]++
			}
		}
		for key, value := range storedRoles {
			if !equal(value, roles[key]) {
				roleDiffs["stored "+key]++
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
	t.Logf("Compared %d cards", processed)
	t.Logf("role differences: %v", roleDiffs)
	for _, key := range []string{"roles", "quality", "archetypes", "conditions", "flags", "board_wipe"} {
		t.Logf("%s: %d mismatches (first example: %s)", key, counts[key], examples[key])
		if counts[key] > 0 {
			t.Fail()
		}
	}
}

func TestPhase11ComboParity(t *testing.T) {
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
	rows, err := db.Query(ctx, `SELECT to_jsonb(v)||jsonb_build_object('cards',(SELECT jsonb_agg(to_jsonb(c)) FROM spellbook_combo_card c WHERE c.combo_variant_id=v.id),'requirements',(SELECT jsonb_agg(to_jsonb(r)) FROM spellbook_combo_requirement r WHERE r.combo_variant_id=v.id),'feature_types',(SELECT jsonb_agg(f.feature_type) FROM spellbook_combo_feature cf JOIN spellbook_feature f ON f.id=cf.feature_id WHERE cf.combo_variant_id=v.id)),to_jsonb(p)-'updated_at'-'analysis_hash' FROM spellbook_combo_variant v JOIN combo_analysis_profile p ON p.combo_variant_id=v.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	processed := 0
	mismatches := map[string]int{}
	for rows.Next() {
		var row, stored map[string]any
		if err = rows.Scan(&row, &stored); err != nil {
			t.Fatal(err)
		}
		generated := comboProfile(row)
		for key, want := range stored {
			a, _ := json.Marshal(generated[key])
			b, _ := json.Marshal(want)
			if string(a) != string(b) {
				mismatches[key]++
			}
		}
		processed++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if processed == 0 {
		t.Fatal("empty combo dataset")
	}
	t.Logf("Compared %d combos", processed)
	if len(mismatches) > 0 {
		t.Fatalf("combo mismatches: %v", mismatches)
	}
}
