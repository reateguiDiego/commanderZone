package main

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

const comboProfileFields = "combo_variant_id external_id required_oracle_ids required_count combo_size identity features produces_win produces_infinite_mana produces_infinite_damage produces_infinite_tokens produces_infinite_draw produces_mill produces_lock requires_commander requires_graveyard requires_battlefield requires_template popularity bracket_tag combo_power_score combo_complexity_score"

func comboProfile(row map[string]any) map[string]any {
	ids, names, features := map[string]bool{}, map[string]bool{}, map[string]bool{}
	count, requirements := 0, 0
	commander, graveyard, battlefield, template := false, false, false, false
	for _, key := range []string{"cards", "requirements"} {
		for _, item := range analysisList(row[key]) {
			card := analysisMap(item)
			quantity := max(1, bracketInt(card["quantity"]))
			if key == "cards" {
				count += quantity
				if id := strings.TrimSpace(deckString(card["oracle_id"])); id != "" {
					ids[id] = true
				}
				names[strings.ToLower(strings.TrimSpace(deckString(card["name"])))] = true
			} else {
				requirements += quantity
				template = template || strings.TrimSpace(deckString(card["template_id"])) != ""
			}
			commander = commander || card["must_be_commander"] == true
			graveyard = graveyard || analysisHas(card["zone_locations"], "G", "GRAVEYARD") || strings.TrimSpace(deckString(card["graveyard_card_state"])) != ""
			battlefield = battlefield || analysisHas(card["zone_locations"], "B", "BATTLEFIELD") || strings.TrimSpace(deckString(card["battlefield_card_state"])) != ""
		}
	}
	for _, item := range analysisList(row["feature_types"]) {
		feature := strings.TrimSpace(deckString(item))
		if feature == "" {
			feature = "other"
		}
		features[feature] = true
	}
	if names["exquisite blood"] && (names["sanguine bond"] || names["vito, thorn of the dusk rose"]) || names["bloodchief ascension"] && names["mindcrank"] {
		features["lethal_loop"] = true
	}
	sorted := func(set map[string]bool) []string {
		result := make([]string, 0, len(set))
		for value := range set {
			result = append(result, value)
		}
		sort.Strings(result)
		return result
	}
	size := min(32767, count+requirements)
	bracket := strings.TrimSpace(deckString(row["bracket_tag"]))
	var bracketValue any
	if bracket != "" {
		bracketValue = bracket
	}
	power := 0
	for feature, points := range map[string]int{"win_game": 40, "infinite_mana": 25, "infinite_damage": 20, "infinite_tokens": 15, "lethal_loop": 35} {
		if features[feature] {
			power += points
		}
	}
	if bracket == "E" || bracket == "S" {
		power += 10
	}
	complexity := 50
	if size <= 2 && !template && !graveyard && !commander {
		complexity = 100
	} else if size <= 3 {
		complexity = 75
	}
	for _, required := range []bool{template, graveyard, commander} {
		if required {
			complexity -= 10
		}
	}
	return map[string]any{
		"combo_variant_id": row["id"], "external_id": row["external_id"], "required_oracle_ids": sorted(ids),
		"required_count": min(32767, count), "combo_size": size, "identity": analysisList(row["identity"]), "features": sorted(features),
		"produces_win": features["win_game"], "produces_infinite_mana": features["infinite_mana"], "produces_infinite_damage": features["infinite_damage"],
		"produces_infinite_tokens": features["infinite_tokens"], "produces_infinite_draw": features["draw"] && (features["infinite_mana"] || features["win_game"]),
		"produces_mill": features["mill"], "produces_lock": features["lock"], "requires_commander": commander, "requires_graveyard": graveyard,
		"requires_battlefield": battlefield, "requires_template": template, "popularity": row["popularity"], "bracket_tag": bracketValue,
		"combo_power_score": min(100, power), "combo_complexity_score": max(0, complexity),
	}
}

func rebuildComboAnalysisProfiles(ctx context.Context, tx pgx.Tx) error {
	tag, err := tx.Exec(ctx, "DELETE FROM combo_analysis_profile p WHERE NOT EXISTS (SELECT 1 FROM spellbook_combo_variant v WHERE v.id=p.combo_variant_id)")
	if err != nil {
		return err
	}
	changed := tag.RowsAffected()
	cursor := ""
	for {
		rows, err := readObjects(ctx, tx, `SELECT to_jsonb(v)||jsonb_build_object(
            'cards', (SELECT jsonb_agg(to_jsonb(c)) FROM spellbook_combo_card c WHERE c.combo_variant_id=v.id),
            'requirements', (SELECT jsonb_agg(to_jsonb(r)) FROM spellbook_combo_requirement r WHERE r.combo_variant_id=v.id),
            'feature_types', (SELECT jsonb_agg(f.feature_type) FROM spellbook_combo_feature cf JOIN spellbook_feature f ON f.id=cf.feature_id WHERE cf.combo_variant_id=v.id))
            FROM (SELECT * FROM spellbook_combo_variant WHERE id::text>$1 ORDER BY id::text LIMIT 500) v ORDER BY v.id::text`, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			cursor = deckString(row["id"])
			count, err := upsertAnalysisProfile(ctx, tx, "combo_analysis_profile", "analysis_hash", comboProfile(row), comboProfileFields)
			if err != nil {
				return err
			}
			changed += count
		}
	}
	if changed > 0 {
		return touchAnalysisVersion(ctx, tx, "combo")
	}
	return nil
}
