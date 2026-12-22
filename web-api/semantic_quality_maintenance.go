package main

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type semanticQuality struct {
	quality, speed, repeatability, efficiency, conditionality string
	score                                                     int
	notes                                                     string
}

func semanticQualities(row map[string]any, roles []string, conditions []semanticCondition) map[string]semanticQuality {
	result := map[string]semanticQuality{}
	mana, err := strconv.ParseFloat(deckString(row["mana_value"]), 64)
	numeric := err == nil
	low := numeric && mana <= 2
	slow := numeric && mana >= 4
	repeatability := maintenancePick(row["is_instant"] == true || row["is_sorcery"] == true, "one_shot", "permanent")
	conditionality := maintenancePick(len(conditions) > 0, "conditional", "low")
	name := deckString(row["name"])
	text := strings.ToLower(deckString(row["oracle_text"]))
	has := func(role string) bool { return analysisHas(roles, role) }
	manual := func(bucket string) bool { return semanticManualMatch(semanticManualQuality[bucket], name) }
	pickScore := func(condition bool, yes, no int) int {
		if condition {
			return yes
		}
		return no
	}
	newQuality := func(quality, speed string, high bool, score int, notes string) semanticQuality {
		return semanticQuality{quality, speed, repeatability, maintenancePick(high, "high", "medium"), conditionality, score, notes}
	}
	if has("ramp") || has("fast_mana") || has("burst_mana") {
		role := "ramp"
		if has("fast_mana") {
			role = "fast_mana"
		} else if has("burst_mana") {
			role = "burst_mana"
		}
		premium := has("fast_mana") || manual("premium_fast_mana")
		oneShot := has("ritual") || repeatability == "one_shot"
		q := newQuality(maintenancePick(premium, "premium", maintenancePick(low && !oneShot, "good", maintenancePick(numeric && mana >= 3, "slow", "medium"))), maintenancePick(premium || low, "fast", "slow"), premium || low, pickScore(premium, 95, pickScore(low, 80, 55)), maintenancePick(premium, "Known premium fast mana.", ""))
		if oneShot {
			q.repeatability = "one_shot"
		}
		result[role] = q
		if role == "fast_mana" && has("ramp") {
			result["ramp"] = q
		}
		if role != "burst_mana" && has("burst_mana") {
			b := q
			b.repeatability = "one_shot"
			b.notes = "One-shot burst mana."
			result["burst_mana"] = b
		}
		if has("ritual") {
			r := q
			r.repeatability = "one_shot"
			r.notes = "One-shot ritual or burst-mana effect."
			result["ritual"] = r
		}
	}
	if has("tutor") {
		premium := manual("premium_tutor")
		good := premium || manual("good_tutor")
		conditional := maintenanceMatch(`search your library for (an?|up to one) (artifact|creature|enchantment|instant|sorcery|land|basic|legendary)`, text)
		q := newQuality(maintenancePick(premium, "premium", maintenancePick(good, "good", maintenancePick(conditional, "conditional", maintenancePick(numeric && mana >= 3, "medium", "good")))), maintenancePick(low, "fast", maintenancePick(slow, "slow", "medium")), premium || low, pickScore(premium, 95, pickScore(good, 84, pickScore(numeric && mana >= 3, 65, 76))), maintenancePick(conditional, "Limited or conditional tutor.", ""))
		if conditional {
			q.conditionality = "conditional"
		}
		result["tutor"] = q
	}
	if has("draw") {
		premium := manual("premium_draw")
		result["draw"] = newQuality(maintenancePick(premium, "premium", maintenancePick(low, "good", maintenancePick(slow, "slow", "medium"))), maintenancePick(low, "fast", maintenancePick(slow, "slow", "medium")), premium || low, pickScore(premium, 95, pickScore(low, 78, 58)), maintenancePick(premium, "Known premium draw engine.", ""))
	}
	if has("counterspell") {
		premium := manual("premium_counterspell")
		good := premium || manual("good_counterspell")
		conditional := strings.Contains(text, "unless its controller pays") || strings.Contains(text, "noncreature spell") || strings.Contains(text, "activated or triggered ability")
		q := newQuality(maintenancePick(premium, "premium", maintenancePick(good, "good", maintenancePick(conditional, "conditional", maintenancePick(numeric && mana >= 3, "medium", "good")))), maintenancePick(numeric && mana >= 3, "medium", "fast"), premium || low, pickScore(premium, 92, pickScore(good, 82, pickScore(numeric && mana >= 3, 62, 74))), maintenancePick(premium, "Known premium interaction.", ""))
		if conditional {
			q.conditionality = "conditional"
		}
		result["counterspell"] = q
	}
	if has("protection") {
		premium := manual("premium_protection")
		good := premium || manual("good_protection")
		result["protection"] = newQuality(maintenancePick(premium, "premium", maintenancePick(good, "good", maintenancePick(slow, "slow", "medium"))), maintenancePick(low, "fast", "medium"), premium || low, pickScore(premium, 90, pickScore(good, 78, 62)), maintenancePick(conditionality == "conditional", "Requires supporting board state.", ""))
	}
	if has("spot_removal") || has("creature_removal") || has("artifact_removal") || has("enchantment_removal") {
		flexible := has("spot_removal") && (has("artifact_removal") || has("enchantment_removal"))
		result["spot_removal"] = newQuality(maintenancePick(low, "good", maintenancePick(slow, "slow", "medium")), maintenancePick(low, "fast", maintenancePick(slow, "slow", "medium")), low, pickScore(low, 78, 58)+pickScore(flexible, 8, 0), maintenancePick(flexible, "Flexible removal coverage.", ""))
	}
	if has("board_wipe") {
		efficient := numeric && mana <= 4
		result["board_wipe"] = newQuality(maintenancePick(efficient, "good", maintenancePick(numeric && mana >= 5, "slow", "medium")), maintenancePick(efficient, "medium", "slow"), efficient, pickScore(efficient, 78, 58), "")
	}
	compact := semanticManualMatch(semanticManualPowerFlags["compact_wincon"], name)
	expensive := numeric && mana >= 5
	for _, role := range strings.Fields("combo_piece wincon token_maker sacrifice_outlet payoff enabler graveyard_hate reanimation recursion cost_reducer combat_finisher extra_combat stax tax") {
		if !has(role) {
			continue
		}
		result[role] = newQuality(maintenancePick(compact, "premium", maintenancePick(low, "good", maintenancePick(expensive, "slow", "medium"))), maintenancePick(low, "fast", maintenancePick(expensive, "slow", "medium")), low || compact, pickScore(compact, 88, pickScore(low, 76, pickScore(expensive, 55, 66))), maintenancePick(compact, "Known compact win condition or combo piece.", ""))
	}
	return result
}

func rebuildSemanticQualities(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM card_role_quality WHERE source IN ('rule','scryfall_tag')`); err != nil {
		return err
	}
	cursor := ""
	for {
		rows, err := readObjects(ctx, tx, semanticRoleInputSQL, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		batch := &pgx.Batch{}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			roles := []string{}
			for _, r := range semanticRoles(row) {
				roles = append(roles, r.role)
			}
			for role, q := range semanticQualities(row, roles, semanticConditions(row)) {
				id, err := deckUUID()
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO card_role_quality(id,oracle_id,role,quality,speed,repeatability,mana_efficiency,conditionality,score,source,notes,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'rule',nullif($10,''),now()) ON CONFLICT(oracle_id,role) DO UPDATE SET quality=excluded.quality,speed=excluded.speed,repeatability=excluded.repeatability,mana_efficiency=excluded.mana_efficiency,conditionality=excluded.conditionality,score=excluded.score,source=excluded.source,notes=excluded.notes,updated_at=now() WHERE card_role_quality.source<>'manual'`, id, cursor, role, q.quality, q.speed, q.repeatability, q.efficiency, q.conditionality, q.score, q.notes)
			}
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return touchAnalysisVersion(ctx, tx, "semantic")
}
