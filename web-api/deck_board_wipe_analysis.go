package main

import (
	"context"
	"strings"
)

const wipeCounterKeys = "total hardTotal pseudoTotal creatureWipes hardCreatureWipes exileWipes destroyWipes sacrificeWipes bounceWipes massBounce damageWipes minusXMinusXWipes artifactWipes enchantmentWipes artifactEnchantmentWipes graveyardWipes nonlandPermanentWipes allPermanentWipes modalWipes conditionalWipes asymmetricalWipes oneSidedWipes overloadedWipes scalableWipes instantSpeedWipes permanentBasedWipes repeatableWipes combatOnlyWipes answersIndestructible getsAroundHexproof opponentCompensationWipes effectiveLowCostWipes selfPlanRiskWipes"

func wipeStrings(v any) []string {
	out := []string{}
	for _, s := range analysisStrings(v) {
		out = append(out, strings.ToLower(s))
	}
	return out
}
func wipeHas(values []string, keys ...string) bool {
	for _, v := range values {
		for _, k := range keys {
			if v == k {
				return true
			}
		}
	}
	return false
}
func wipeAsymmetric(symmetry string) bool {
	return member(symmetry, "asymmetrical|one_sided|opponents_only|semi_asymmetrical|controller_choice|each_player_chooses|creature_type_asymmetry")
}
func wipeScopeCreature(scope []string) bool {
	return wipeHas(scope, "creatures", "colored_permanents", "all_permanents", "nonland_permanents")
}
func wipeProfileString(v any, fallback string) string {
	s := strings.ToLower(strings.TrimSpace(deckString(v)))
	if s == "" {
		return fallback
	}
	return s
}
func wipeStrategy(cards []map[string]any, archetypes map[string]any) map[string]bool {
	creatures, artifacts, enchantments, tokens, graveyard := 0, 0, 0, 0, 0
	roles := map[string]int{}
	for _, c := range cards {
		p := analysisProfile(c)
		q := analysisQuantity(c)
		types := analysisMap(p["types"])
		if types["creature"] == true {
			creatures += q
		}
		if types["artifact"] == true {
			artifacts += q
		}
		if types["enchantment"] == true {
			enchantments += q
		}
		for _, r := range wipeStrings(p["roles"]) {
			roles[r] += q
		}
		for _, r := range wipeStrings(p["subroles"]) {
			if r == "token_maker" || r == "tokens" {
				tokens += q
			}
		}
		for _, r := range wipeStrings(p["conditionKeys"]) {
			if strings.Contains(r, "graveyard") {
				graveyard += q
			}
		}
	}
	set := map[string]bool{deckString(archetypes["primary"]): true}
	for _, a := range analysisStrings(archetypes["secondary"]) {
		set[a] = true
	}
	return map[string]bool{"creatureHeavy": creatures >= 25, "token": roles["token_maker"]+tokens >= 5 || set["tokens"], "artifact": artifacts >= 15 || set["artifact"], "enchantment": enchantments >= 12 || set["enchantress"], "graveyard": roles["recursion"]+roles["reanimation"]+graveyard >= 5 || set["graveyard"], "control": set["control"], "aristocrats": set["aristocrats"] || set["sacrifice"]}
}
func analyzeDeckWipes(ctx context.Context, q queryer, cards []map[string]any, archetypes map[string]any) (map[string]any, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, c := range cards {
		id := strings.TrimSpace(deckString(c["oracleId"]))
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(p) FROM card_board_wipe_profile p WHERE oracle_id=ANY($1::varchar[])`, ids)
	if err != nil {
		return nil, err
	}
	profiles := map[string]map[string]any{}
	for _, p := range rows {
		profiles[deckString(p["oracle_id"])] = p
	}
	return analyzeWipeProfiles(cards, archetypes, profiles), nil
}
func analyzeWipeProfiles(cards []map[string]any, archetypes map[string]any, profiles map[string]map[string]any) map[string]any {
	counts := manaCounts(wipeCounterKeys)
	details := []map[string]any{}
	strategy := wipeStrategy(cards, archetypes)
	mvTotal, mvCount := 0.0, 0
	for _, c := range cards {
		id := deckString(c["oracleId"])
		p := profiles[id]
		if id == "" || p["is_board_wipe"] != true {
			continue
		}
		q := analysisQuantity(c)
		methods, scope := wipeStrings(p["wipe_method"]), wipeStrings(p["wipe_scope"])
		typ, symmetry := wipeProfileString(p["board_wipe_type"], "other"), wipeProfileString(p["symmetry_profile"], "unknown")
		conditional := typ == "conditional_wipe"
		pseudo := p["is_pseudo_wipe"] == true || typ == "combat_only_wipe" || conditional || wipeHas(methods, "tap_freeze")
		bounce := !pseudo && (wipeHas(methods, "bounce") || p["mass_mode_type"] == "mass_bounce")
		hard := !pseudo && !conditional && !bounce && typ != "combat_only_wipe" && (p["is_permanent_wipe"] == true || wipeHas(scope, "all_permanents", "nonland_permanents") || p["is_creature_wipe"] == true && wipeHas(methods, "destroy", "exile", "sacrifice", "minus_x_minus_x", "shuffle", "tuck", "damage"))
		low := p["effective_cost_min"] != nil && analysisFloat(p["effective_cost_min"]) <= 4
		compensation := wipeProfileString(p["opponent_compensation"], "none") != "none"
		notes := []string{}
		addNote := func(n string) {
			if !wipeHas(notes, n) {
				notes = append(notes, n)
			}
		}
		if strategy["control"] && (p["has_modes"] == true || low) {
			addNote("control_friendly")
		}
		if pseudo {
			addNote("pseudo_wipe")
		}
		symmetric := member(symmetry, "symmetrical|semi_asymmetrical")
		if hard && strategy["creatureHeavy"] && symmetric && wipeHas(scope, "creatures") && !strategy["aristocrats"] {
			addNote("self_plan_risk")
		}
		if strategy["token"] && wipeHas(scope, "creatures") && wipeHas(methods, "destroy", "damage", "minus_x_minus_x") {
			addNote("self_plan_risk")
			addNote("token_plan_risk")
		}
		if strategy["artifact"] && wipeHas(scope, "artifacts") && symmetric {
			addNote("self_plan_risk")
			addNote("artifact_plan_risk")
		}
		if strategy["enchantment"] && wipeHas(scope, "enchantments") && symmetric {
			addNote("self_plan_risk")
			addNote("enchantment_plan_risk")
		}
		if strategy["graveyard"] && wipeHas(scope, "graveyards") {
			addNote("self_plan_risk")
			addNote("graveyard_plan_risk")
		}
		if p["has_alternative_mass_mode"] == true {
			addNote("alternative_mass_mode")
		}
		if compensation {
			addNote("opponent_compensation")
		}
		flags := map[string]bool{"total": true, "hardTotal": hard, "pseudoTotal": pseudo, "creatureWipes": wipeScopeCreature(scope), "hardCreatureWipes": hard && wipeScopeCreature(scope), "exileWipes": wipeHas(methods, "exile", "graveyard_exile"), "destroyWipes": wipeHas(methods, "destroy"), "sacrificeWipes": wipeHas(methods, "sacrifice"), "bounceWipes": wipeHas(methods, "bounce"), "massBounce": bounce, "damageWipes": wipeHas(methods, "damage"), "minusXMinusXWipes": wipeHas(methods, "minus_x_minus_x", "reduce_power_toughness"), "artifactWipes": wipeHas(scope, "artifacts"), "enchantmentWipes": wipeHas(scope, "enchantments"), "artifactEnchantmentWipes": wipeHas(scope, "artifacts") && wipeHas(scope, "enchantments"), "graveyardWipes": wipeHas(scope, "graveyards"), "nonlandPermanentWipes": wipeHas(scope, "nonland_permanents"), "allPermanentWipes": wipeHas(scope, "all_permanents"), "modalWipes": p["has_modes"] == true, "conditionalWipes": conditional, "asymmetricalWipes": wipeAsymmetric(symmetry), "oneSidedWipes": member(symmetry, "one_sided|opponents_only"), "overloadedWipes": p["has_alternative_mass_mode"] == true, "scalableWipes": p["is_scalable"] == true, "instantSpeedWipes": p["is_instant_speed"] == true, "permanentBasedWipes": analysisBool(p, "is_permanent_activated", "is_triggered_wipe"), "repeatableWipes": p["is_repeatable"] == true, "combatOnlyWipes": typ == "combat_only_wipe", "answersIndestructible": p["answers_indestructible"] == true, "getsAroundHexproof": p["gets_around_hexproof_shroud"] == true, "opponentCompensationWipes": compensation, "effectiveLowCostWipes": low, "selfPlanRiskWipes": wipeHas(notes, "self_plan_risk")}
		for key, on := range flags {
			if on {
				counts[key] += q
			}
		}
		if p["mana_value"] != nil {
			mvTotal += analysisFloat(p["mana_value"]) * float64(q)
			mvCount += q
		}
		types := []string{typ}
		for _, t := range []struct {
			on bool
			k  string
		}{{hard, "hard_wipe"}, {pseudo, "pseudo_wipe"}, {bounce, "mass_bounce"}, {conditional, "conditional_wipe"}} {
			if t.on && !wipeHas(types, t.k) {
				types = append(types, t.k)
			}
		}
		name := c["name"]
		if name == nil {
			name = p["name"]
		}
		if name == nil {
			name = "Unknown card"
		}
		details = append(details, map[string]any{"oracleId": id, "deckCardId": spellString(c["deckCardId"]), "cardId": spellString(c["cardId"]), "name": name, "imageUrl": spellString(c["imageUrl"]), "quantity": q, "types": types, "methods": methods, "scope": scope, "symmetry": symmetry, "manaValue": p["mana_value"], "effectiveCostMin": p["effective_cost_min"], "isHardWipe": hard, "isPseudoWipe": pseudo, "isModal": flags["modalWipes"], "isOverloaded": flags["overloadedWipes"], "isScalable": flags["scalableWipes"], "answersIndestructible": flags["answersIndestructible"], "notes": notes})
	}
	result := map[string]any{}
	for k, n := range counts {
		result[k] = n
	}
	avg := 0.0
	if mvCount > 0 {
		avg = round2(mvTotal / float64(mvCount))
	}
	result["averageManaValue"], result["details"] = avg, details
	return result
}
func applyWipeMetrics(metrics, wipes map[string]any) {
	roles, ok := metrics["roles"].(map[string]int)
	if !ok {
		return
	}
	refs, ok := metrics["roleCards"].(map[string][]map[string]any)
	if !ok {
		refs = map[string][]map[string]any{}
	}
	roleMap := map[string]string{"boardWipes": "hardCreatureWipes", "massBounce": "massBounce", "pseudoWipes": "pseudoTotal", "conditionalWipes": "conditionalWipes", "exileWipes": "exileWipes", "asymmetricalWipes": "asymmetricalWipes", "overloadedWipes": "overloadedWipes", "artifactWipes": "artifactWipes", "enchantmentWipes": "enchantmentWipes", "graveyardWipes": "graveyardWipes", "answersIndestructibleWipes": "answersIndestructible", "modalWipes": "modalWipes", "scalableWipes": "scalableWipes", "combatOnlyWipes": "combatOnlyWipes"}
	for key, source := range roleMap {
		roles[key] = max(0, bracketInt(wipes[source]))
		refs[key] = []map[string]any{}
	}
	details, _ := wipes["details"].([]map[string]any)
	for _, d := range details {
		id, name := deckString(d["oracleId"]), deckString(d["name"])
		if id == "" || name == "" {
			continue
		}
		ref := project(d, "deckCardId cardId oracleId name imageUrl quantity")
		if ref["deckCardId"] == nil {
			ref["deckCardId"] = id
		}
		if ref["cardId"] == nil {
			ref["cardId"] = id
		}
		ref["scryfallId"], ref["imageUris"], ref["cardFaces"], ref["section"] = id, []any{}, []any{}, "main"
		scope, _ := d["scope"].([]string)
		methods, _ := d["methods"].([]string)
		types, _ := d["types"].([]string)
		matches := map[string]bool{"boardWipes": d["isHardWipe"] == true && wipeScopeCreature(scope), "massBounce": wipeHas(types, "mass_bounce"), "pseudoWipes": d["isPseudoWipe"] == true, "conditionalWipes": wipeHas(types, "conditional_wipe"), "exileWipes": wipeHas(methods, "exile", "graveyard_exile"), "asymmetricalWipes": wipeAsymmetric(deckString(d["symmetry"])), "overloadedWipes": d["isOverloaded"] == true, "artifactWipes": wipeHas(scope, "artifacts"), "enchantmentWipes": wipeHas(scope, "enchantments"), "graveyardWipes": wipeHas(scope, "graveyards"), "answersIndestructibleWipes": d["answersIndestructible"] == true, "modalWipes": d["isModal"] == true, "scalableWipes": d["isScalable"] == true, "combatOnlyWipes": wipeHas(types, "combat_only_wipe")}
		for k, on := range matches {
			if on {
				refs[k] = appendAnalysisRef(refs[k], ref)
			}
		}
	}
	metrics["roleCards"] = refs
	metrics["boardWipes"] = wipes
}
