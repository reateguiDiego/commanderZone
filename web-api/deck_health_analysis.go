package main

import (
	"context"
	"strings"
)

type healthSectionRule struct {
	section, metric, roles, cards, evidence, codes string
	minimum                                        int
}

var healthRules = []healthSectionRule{
	{"ramp", "ramp", "permanentRamp", "permanentRamp fastMana burstMana rituals manaFixing oneShotMana", "permanentRamp fastMana burstMana rituals oneShotMana", "low_permanent_ramp ramp_is_mostly_one_shot ramp_not_seen_early", 8},
	{"draw", "draw", "draw", "draw cardSelection", "draw cardSelection", "low_draw low_card_selection", 8},
	{"interaction", "spot_removal", "spotRemoval creatureRemoval artifactRemoval enchantmentRemoval counterspells graveyardHate", "spotRemoval creatureRemoval artifactRemoval enchantmentRemoval counterspells graveyardHate", "spotRemoval counterspells graveyardHate", "low_early_interaction", 6},
	{"wipes", "board_wipe", "boardWipes", "boardWipes massBounce pseudoWipes conditionalWipes exileWipes asymmetricalWipes overloadedWipes artifactWipes enchantmentWipes graveyardWipes answersIndestructibleWipes modalWipes scalableWipes combatOnlyWipes", "boardWipes massBounce pseudoWipes conditionalWipes", "low_hard_board_wipes wipes_are_mostly_bounce_or_conditional wipes_are_mostly_pseudo wipes_are_mostly_bounce no_indestructible_answer no_artifact_enchantment_wipe_coverage too_many_symmetrical_wipes_for_creature_deck own_plan_collision_wipes expensive_wipe_package no_cheap_emergency_wipe opponent_compensation_risk", 2},
	{"tutors", "tutor", "trueTutors typedTutors", "trueTutors typedTutors landTutors rampSearch opponentTutors", "trueTutors typedTutors landTutors rampSearch", "low_true_tutors_for_combo tutor_count_inflated_by_ramp_search", 0},
	{"sacrifice", "sacrifice_outlet", "sacrificeOutlets", "sacrificeOutlets oneShotSacrifice selfSacrifice sacrificePayoffs", "sacrificeOutlets oneShotSacrifice selfSacrifice sacrificePayoffs", "low_real_sacrifice_outlets sacrifice_is_mostly_one_shot", 3},
	{"wincons", "wincon", "wincons combatFinishers", "wincons combatFinishers infectThreats extraCombatEngines", "wincons combatFinishers infectThreats", "low_wincons value_without_closure", 2},
	{"stax", "stax", "stax tax", "stax tax symmetricalStaxRisk", "stax tax symmetricalStaxRisk", "symmetrical_stax_risk", 0},
}

func healthStatus(value, minimum int) string {
	if minimum <= 0 {
		if value > 0 {
			return "good"
		}
		return "unknown"
	}
	if value >= (minimum*3+1)/2 {
		return "excellent"
	}
	if value >= minimum {
		return "good"
	}
	if value >= (minimum+1)/2 {
		return "warning"
	}
	return "critical"
}
func healthIssueStatus(base string, issues []any, codes string) string {
	allowed := map[string]bool{}
	for _, k := range strings.Fields(codes) {
		allowed[k] = true
	}
	for _, v := range issues {
		i := analysisMap(v)
		if !allowed[deckString(i["code"])] {
			continue
		}
		if i["severity"] == "critical" {
			return "critical"
		}
		if i["severity"] == "warning" && base != "critical" {
			base = "warning"
		}
	}
	return base
}
func healthReason(section, status string, value, minimum int) any {
	if status != "warning" && status != "critical" {
		return nil
	}
	if minimum > 0 && value < minimum {
		return "belowRecommendedMinimum"
	}
	switch section {
	case "mana":
		return "manaIssueDetected"
	case "wipes", "boardWipes":
		return "boardWipeIssueDetected"
	case "consistency":
		return "consistencyIssueDetected"
	case "combos":
		return "comboIssueDetected"
	case "typal":
		return "typalIssueDetected"
	}
	return "relatedIssueDetected"
}
func healthMessage(section, status string) string {
	label := strings.ToUpper(section[:1]) + section[1:]
	if section == "wincons" {
		label = "Win conditions"
	} else if section == "combos" {
		label = "Combo package"
	}
	switch status {
	case "excellent":
		return label + " looks strong."
	case "good":
		return label + " looks functional."
	case "warning":
		return label + " needs review."
	case "critical":
		return label + " is likely under-supported."
	}
	return label + " cannot be evaluated confidently."
}
func healthMatchedCards(groups map[string][]map[string]any, keys string) []map[string]any {
	out := []map[string]any{}
	positions := map[string]int{}
	for _, metric := range strings.Fields(keys) {
		for _, c := range groups[metric] {
			id := analysisRefKey(c)
			if id == "" {
				continue
			}
			index, ok := positions[id]
			if !ok {
				clone := map[string]any{}
				for k, v := range c {
					clone[k] = v
				}
				clone["matchedMetrics"] = []string{}
				index = len(out)
				positions[id] = index
				out = append(out, clone)
			}
			list := out[index]["matchedMetrics"].([]string)
			if !wipeHas(list, metric) {
				out[index]["matchedMetrics"] = append(list, metric)
			}
		}
	}
	return out
}
func healthMapOrEmpty(m map[string]any) any {
	if len(m) == 0 {
		return []any{}
	}
	return m
}
func healthEvidenceInts(source map[string]any, keys string) map[string]any {
	out := map[string]any{}
	for _, k := range strings.Fields(keys) {
		out[k] = bracketInt(source[k])
	}
	return out
}
func loadAnalysisRules(ctx context.Context, q queryer) (map[string]int, error) {
	rows, err := q.Query(ctx, `SELECT metric,min_recommended FROM analysis_rule WHERE format='commander' AND archetype IS NULL AND active=true`)
	if err != nil {
		return nil, err
	}
	rules := map[string]int{}
	for rows.Next() {
		var metric string
		var minimum *int
		if err = rows.Scan(&metric, &minimum); err != nil {
			rows.Close()
			return nil, err
		}
		metric = strings.TrimSpace(metric)
		if metric != "" && minimum != nil {
			rules[metric] = *minimum
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return rules, nil
}
func evaluateHealthWithRules(metrics, combos, consistency map[string]any, issues []any, typal map[string]any, rules map[string]int) map[string]any {
	roles := analysisMap(metrics["roles"])
	roleCards, _ := metrics["roleCards"].(map[string][]map[string]any)
	health := map[string]any{}
	for _, r := range healthRules {
		minimum, ok := rules[r.metric]
		source := "analysis_rule"
		if !ok {
			minimum, source = r.minimum, "fallback"
		}
		value := 0
		for _, k := range strings.Fields(r.roles) {
			value += max(0, bracketInt(roles[k]))
		}
		status := healthIssueStatus(healthStatus(value, minimum), issues, r.codes)
		evidence := healthEvidenceInts(roles, r.evidence)
		evidence["value"], evidence["minRecommended"] = value, minimum
		health[r.section] = map[string]any{"status": status, "message": healthMessage(r.section, status), "reasonCode": healthReason(r.section, status, value, minimum), "evidence": evidence, "cards": healthMatchedCards(roleCards, r.cards), "value": value, "minRecommended": minimum, "source": source}
	}
	comboGroups := map[string][]map[string]any{}
	for _, g := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		metric := g
		if g == "complete" {
			metric = "completeCombos"
		}
		for _, v := range analysisList(combos[g]) {
			c := analysisMap(v)
			for _, key := range []string{"cards", "missingCards"} {
				for _, r := range analysisList(c[key]) {
					if ref := analysisMap(r); ref != nil {
						comboGroups[metric] = append(comboGroups[metric], ref)
					}
				}
			}
		}
	}
	status := "good"
	if bracketInt(combos["completeCount"]) > 0 && bracketInt(combos["winLikeCount"]) > 0 {
		status = "excellent"
	}
	status = healthIssueStatus(status, issues, "combo_pieces_without_complete_combos many_partial_combos commander_required_combo_dependency low_combo_access")
	message := healthMessage("combos", status)
	if bracketInt(combos["completeCount"]) == 0 && bracketInt(combos["partialOneMissingCount"]) == 0 {
		message = "No combo package detected."
	}
	health["combos"] = map[string]any{"status": status, "message": message, "reasonCode": healthReason("combos", status, 0, 0), "evidence": healthEvidenceInts(combos, "completeCount partialOneMissingCount winLikeCount commanderRequiredCount"), "cards": healthMatchedCards(comboGroups, "completeCombos partialOneMissing partialTwoMissing")}
	opening := analysisMap(consistency["openingHand"])
	status = "unknown"
	if opening["keepableHandRate"] != nil {
		rate := analysisFloat(opening["keepableHandRate"])
		status = "critical"
		if rate >= .75 {
			status = "good"
		} else if rate >= .60 {
			status = "warning"
		}
	}
	status = healthIssueStatus(status, issues, "low_keepable_hand_rate high_mulligan_pressure too_many_low_land_openers too_many_flooded_openers low_early_development low_early_interaction ramp_not_seen_early low_combo_access")
	health["consistency"] = map[string]any{"status": status, "message": healthMessage("consistency", status), "reasonCode": healthReason("consistency", status, 0, 0), "evidence": project(opening, "keepableHandRate zeroOrOneLandRate fivePlusLandsRate earlyPlayInOpeningRate"), "cards": healthMatchedCards(roleCards, "lands permanentRamp draw cardSelection spotRemoval counterspells trueTutors wincons comboPieces")}
	mana := analysisMap(metrics["mana"])
	if len(mana) == 0 {
		health["mana"] = map[string]any{"status": "unknown", "message": "Mana base cannot be evaluated confidently.", "reasonCode": nil, "evidence": map[string]any{"lands": nil, "coloredSources": []any{}, "tappedLands": nil, "deadFetchlands": nil, "commanderCastability": "unknown", "landCycleRisks": []any{}}, "cards": []any{}}
	} else {
		status = healthIssueStatus("good", issues, "low_colored_sources weak_primary_color_sources low_early_color_access low_commander_castability commander_color_bottleneck too_many_tapped_lands too_many_slow_lands colorless_land_pressure fetchlands_without_targets fetchlands_mostly_tapped_targets typed_land_density_low_for_fetches typed_land_density_low_for_checklands checklands_not_supported filterlands_need_input_sources pathways_create_color_choice_pressure bounce_lands_tempo_risk painland_life_pressure ramp_does_not_fix_colors rituals_not_stable_ramp cost_reducers_not_mana_sources")
		messages := map[string]string{"good": "Mana base looks functional.", "warning": "Mana base needs review.", "critical": "Mana base has serious color or speed pressure."}
		cast := "unknown"
		for _, v := range analysisMap(analysisPath(mana, "requirements", "commanderCastability")) {
			s := analysisMap(v)["status"]
			if s == "critical" {
				cast = "critical"
				break
			}
			if s == "warning" {
				cast = "warning"
			} else if s == "good" && cast == "unknown" {
				cast = "good"
			}
		}
		sources := map[string]any{}
		for _, k := range strings.Fields("white blue black red green") {
			if n, ok := analysisMap(mana["sources"])[k]; ok {
				sources[k] = n
			}
		}
		risks := map[string]any{}
		for _, k := range strings.Fields("fetchSynergyScore checklandSupport tappedLandPressure colorlessUtilityPressure pathwayColorChoicePressure filterlandInputPressure bounceLandTempoPressure") {
			if v := analysisPath(mana, "landCycleAnalysis", k); v != nil && v != "unknown" {
				risks[k] = v
			}
		}
		health["mana"] = map[string]any{"status": status, "message": messages[status], "reasonCode": healthReason("mana", status, 0, 0), "evidence": map[string]any{"lands": analysisPath(mana, "lands", "total"), "coloredSources": healthMapOrEmpty(sources), "tappedLands": analysisPath(mana, "lands", "tappedLands"), "deadFetchlands": analysisPath(mana, "fetchlands", "deadFetchlands"), "commanderCastability": cast, "landCycleRisks": healthMapOrEmpty(risks), "keepableManaRate": opening["keepableManaRate"], "hasAllEarlyColorsRate": opening["hasAllEarlyColorsRate"]}, "cards": healthMatchedCards(roleCards, "lands manaFixing colorFixing fetchlands landRamp manaRocks manaDorks permanentRamp")}
	}
	wipes := analysisMap(metrics["boardWipes"])
	if len(wipes) == 0 {
		health["boardWipes"] = map[string]any{"status": "unknown", "message": "Board wipe package cannot be evaluated confidently.", "reasonCode": nil, "evidence": map[string]any{"hardCreatureWipes": 0, "pseudoWipes": 0, "answersIndestructible": 0, "asymmetricalWipes": 0, "artifactEnchantmentCoverage": 0}}
	} else {
		hard := bracketInt(wipes["hardCreatureWipes"])
		coverage := bracketInt(wipes["artifactEnchantmentWipes"]) + max(bracketInt(wipes["artifactWipes"]), bracketInt(wipes["enchantmentWipes"]))
		answer := bracketInt(wipes["answersIndestructible"])
		flex := bracketInt(wipes["modalWipes"]) + bracketInt(wipes["asymmetricalWipes"])
		bounce := bracketInt(wipes["massBounce"])
		status = "critical"
		if hard >= 3 && (coverage > 0 || answer > 0) && flex > 0 {
			status = "excellent"
		} else if hard >= 2 || hard >= 1 && (bounce > 0 || coverage > 0) {
			status = "good"
		} else if hard >= 1 || bounce > 0 {
			status = "warning"
		}
		status = healthIssueStatus(status, issues, healthRules[3].codes+" board_wipes_self_plan_risk")
		messages := map[string]string{"excellent": "Board wipe package has strong hard-wipe and coverage signals.", "good": "Board wipe package looks functional.", "warning": "Board wipe package needs review.", "critical": "Board wipe package is likely under-supported."}
		evidence := healthEvidenceInts(wipes, "hardCreatureWipes hardTotal total massBounce conditionalWipes answersIndestructible asymmetricalWipes modalWipes overloadedWipes combatOnlyWipes selfPlanRiskWipes effectiveLowCostWipes")
		evidence["pseudoWipes"], evidence["averageManaValue"], evidence["artifactEnchantmentCoverage"] = bracketInt(wipes["pseudoTotal"]), analysisFloat(wipes["averageManaValue"]), coverage
		health["boardWipes"] = map[string]any{"status": status, "message": messages[status], "reasonCode": healthReason("boardWipes", status, 0, 0), "evidence": evidence}
	}
	if typal["detected"] == true {
		primary := deckString(typal["primaryType"])
		if primary == "" {
			primary = "Tribal"
		}
		status = "warning"
		switch typal["confidence"] {
		case "high":
			status = "excellent"
		case "medium":
			status = "good"
		}
		status = healthIssueStatus(status, issues, "typal_density_without_support typal_support_without_density typal_commander_mismatch")
		refs := []map[string]any{}
		types, _ := typal["types"].([]map[string]any)
		if len(types) > 0 {
			selected := types[0]
			for _, t := range types {
				if t["type"] == primary {
					selected = t
					break
				}
			}
			for _, k := range []string{"creatureCards", "supportCards"} {
				if list, ok := selected[k].([]map[string]any); ok {
					for _, c := range list {
						refs = appendAnalysisRef(refs, c)
					}
				}
			}
		}
		health["typal"] = map[string]any{"status": status, "message": primary + " tribal identity detected.", "reasonCode": healthReason("typal", status, 0, 0), "evidence": map[string]any{"primaryType": primary, "creatureCount": bracketInt(typal["creatureCount"]), "supportCount": bracketInt(typal["supportCount"]), "commanderMatches": typal["commanderMatches"] == true}, "cards": refs, "value": bracketInt(typal["creatureCount"]), "minRecommended": nil, "source": "typal_analysis"}
	}
	return health
}
