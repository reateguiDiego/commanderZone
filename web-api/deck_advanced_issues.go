package main

import (
	"fmt"
	"math"
	"strings"
)

type deckIssueList []any

func (issues *deckIssueList) add(code, severity, title, message string, evidence map[string]any, action string) {
	*issues = append(*issues, map[string]any{"code": code, "severity": severity, "title": title, "message": message, "evidence": evidence, "suggestedActionType": action})
}

func detectAdvancedIssues(metrics, combos, archetypes, power, consistency map[string]any, unmatched []map[string]any, typal map[string]any, rules map[string]int) []any {
	issues := deckIssueList{}
	roles := analysisMap(metrics["roles"])
	r := func(key string) int { return bracketInt(roles[key]) }
	c := func(key string) int { return bracketInt(combos[key]) }
	minimum := func(key string, fallback int) int {
		if n, ok := rules[key]; ok {
			return n
		}
		return fallback
	}
	high := power["band"] == "high_power" || power["band"] == "cedh_like"
	primary := deckString(archetypes["primary"])
	plan := func(keys ...string) bool {
		return analysisHas([]string{primary}, keys...) || analysisHas(archetypes["secondary"], keys...)
	}
	ramp := minimum("ramp", 8)
	if r("permanentRamp") < ramp {
		issues.add("low_permanent_ramp", "warning", "Low permanent ramp", fmt.Sprintf("Permanent ramp is below the Commander baseline (%d detected, %d recommended).", r("permanentRamp"), ramp), map[string]any{"permanentRamp": r("permanentRamp"), "minRecommended": ramp}, "add_role")
	}
	oneShot := r("oneShotMana") + r("burstMana") + r("rituals")
	if oneShot >= 4 && oneShot > max(1, r("permanentRamp")*2) {
		issues.add("ramp_is_mostly_one_shot", "warning", "Ramp is mostly one-shot mana", "The ramp package leans on burst or ritual effects more than repeatable permanent ramp.", map[string]any{"permanentRamp": r("permanentRamp"), "oneShotManaSignals": oneShot}, "review_role_mix")
	}
	if r("rituals") >= 4 && oneShot > max(1, r("permanentRamp")) {
		issues.add("rituals_not_stable_ramp", "warning", "Rituals are not stable ramp", "Ritual and burst mana can enable explosive turns, but they do not replace repeatable mana development.", map[string]any{"rituals": r("rituals"), "burstMana": r("burstMana"), "permanentRamp": r("permanentRamp")}, "replace_rituals_with_permanent_ramp")
	}
	if r("costReducers") >= 4 {
		issues.add("cost_reducers_not_mana_sources", "info", "Cost reducers are not mana sources", "Cost reducers can improve spell efficiency, but they should not be counted as stable mana sources.", map[string]any{"costReducers": r("costReducers"), "permanentRamp": r("permanentRamp"), "minRecommendedRamp": ramp}, "add_permanent_ramp")
	}
	if r("permanentRamp") >= ramp && r("landRamp") > 0 && bracketInt(analysisPath(metrics, "mana", "fixing", "landRampFixing")) == 0 {
		issues.add("ramp_does_not_fix_colors", "info", "Ramp does not fix colors", "The ramp package develops mana, but current mana analysis does not see land-ramp color fixing.", map[string]any{"permanentRamp": r("permanentRamp"), "landRamp": r("landRamp"), "landRampFixing": 0}, "add_land_ramp_that_fixes")
	}
	draw := minimum("draw", 8)
	if r("draw") < draw {
		issues.add("low_draw", "warning", "Low card draw", fmt.Sprintf("Card draw is below the Commander baseline (%d detected, %d recommended).", r("draw"), draw), map[string]any{"draw": r("draw"), "minRecommended": draw}, "add_role")
	}
	if r("cardSelection") < 2 {
		issues.add("low_card_selection", "info", "Low card selection", "The deck has little card selection to smooth early and midgame draws.", map[string]any{"cardSelection": r("cardSelection")}, "add_role")
	}
	tutors := r("trueTutors") + r("typedTutors")
	if (primary == "combo" || high) && tutors < 3 {
		issues.add("low_true_tutors_for_combo", "warning", "Low true tutor density", "The plan has combo or high-power signals, but true tutors are low.", map[string]any{"trueTutors": r("trueTutors"), "typedTutors": r("typedTutors"), "strategicTutors": tutors, "primaryArchetype": primary}, "add_role")
	}
	if r("rampSearch") >= 4 && r("trueTutors") <= 1 {
		issues.add("tutor_count_inflated_by_ramp_search", "info", "Tutor count is mostly ramp search", "Several search effects find lands or ramp, but they should not be treated like true tutors.", map[string]any{"rampSearch": r("rampSearch"), "trueTutors": r("trueTutors")}, "review_role_mix")
	}
	issues.mana(analysisMap(metrics["mana"]))
	issues.wipes(metrics, archetypes, power, minimum("board_wipe", 2))
	temporary := r("oneShotSacrifice") + r("selfSacrifice")
	sacrifice := plan("aristocrats", "sacrifice") || r("sacrificePayoffs") >= 3 || r("sacrificePayoffs") >= 2 && (temporary >= 2 || r("tokenMakers") >= 3 && r("sacrificeOutlets") < 3)
	if sacrifice && r("sacrificeOutlets") < 3 {
		issues.add("low_real_sacrifice_outlets", "warning", "Low repeatable sacrifice outlets", "The deck has sacrifice signals but not enough real repeatable sacrifice outlets.", map[string]any{"sacrificeOutlets": r("sacrificeOutlets"), "sacrificePayoffs": r("sacrificePayoffs")}, "add_role")
	}
	if temporary >= 3 && r("sacrificeOutlets") <= 1 {
		issues.add("sacrifice_is_mostly_one_shot", "warning", "Sacrifice is mostly one-shot", "One-shot and self-sacrifice cards do not replace repeatable sacrifice outlets.", map[string]any{"oneShotOrSelfSacrifice": temporary, "sacrificeOutlets": r("sacrificeOutlets")}, "review_role_mix")
	}
	if r("comboPieces") >= 6 && c("completeCount") == 0 {
		issues.add("combo_pieces_without_complete_combos", "warning", "Combo pieces without complete combos", "Your deck contains many cards that appear in known combos, but no complete combo lines were detected.", map[string]any{"comboPieces": r("comboPieces"), "completeCombos": c("completeCount")}, "review_package")
	}
	if c("partialOneMissingCount") >= 5 {
		issues.add("many_partial_combos", "info", "Many one-card-away combo lines", "The deck has several known combo lines missing exactly one required piece.", map[string]any{"partialOneMissingCount": c("partialOneMissingCount")}, "review_package")
	}
	if c("commanderRequiredCount") >= 2 {
		issues.add("commander_required_combo_dependency", "info", "Commander-dependent combo package", "Several complete combo lines require the commander, increasing dependency on commander access.", map[string]any{"commanderRequiredCount": c("commanderRequiredCount"), "completeCount": c("completeCount")}, "review_package")
	}
	closure := r("wincons") + r("combatFinishers") + c("completeCount")
	if closure < 2 {
		issues.add("low_wincons", "warning", "Low win condition density", "The deck has few explicit win conditions, combat finishers, or complete combo lines.", map[string]any{"wincons": r("wincons"), "combatFinishers": r("combatFinishers"), "completeCombos": c("completeCount")}, "add_role")
	}
	if r("draw")+r("payoffs") >= 10 && closure < 2 {
		issues.add("value_without_closure", "warning", "Value without closure", "The deck has value engines but few clear ways to close the game.", map[string]any{"drawPlusPayoffs": r("draw") + r("payoffs"), "closureSignals": closure}, "add_role")
	}
	if r("symmetricalStaxRisk") > 0 {
		issues.add("symmetrical_stax_risk", "warning", "Symmetrical stax risk", "Some stax effects may constrain your own plan as well as opponents.", map[string]any{"symmetricalStaxRisk": r("symmetricalStaxRisk")}, "review_package")
	}
	issues.typal(typal)
	signals := analysisMap(power["signals"])
	strong := bracketInt(signals["fastMana"]) + bracketInt(signals["efficientTutors"]) + bracketInt(signals["freeInteraction"]) + bracketInt(signals["completeWinLikeCombos"])
	if high || strong >= 8 {
		issues.add("high_power_signals_detected", "info", "High-power signals detected", "Fast mana, efficient tutors, free interaction, or complete combos push the deck toward higher-power bands.", map[string]any{"strongPowerSignals": strong}, "review_package")
	}
	if n := bracketInt(signals["lowOpportunityCost"]); n >= 5 {
		issues.add("low_opportunity_cost_only_flexibility", "info", "Low opportunity cost is flexibility", "Low opportunity cost cards improve flexibility, but they are not counted as raw power by themselves.", map[string]any{"lowOpportunityCost": n}, "none")
	}
	issues.consistency(consistency, primary == "control" || primary == "stax" || high, plan("combo"))
	quantity := 0
	for _, card := range unmatched {
		quantity += analysisQuantity(card)
	}
	if quantity > 0 {
		issues.add("unmatched_cards_skipped", "warning", "Some cards were skipped", "Some deck cards were not included in advanced analysis because local analysis profiles could not be resolved.", map[string]any{"unmatchedCards": len(unmatched), "unmatchedQuantity": quantity}, "review_data")
	}
	return []any(issues)
}

func (issues *deckIssueList) typal(typal map[string]any) {
	if typal["detected"] == true {
		primary, ok := typal["primaryType"].(string)
		if !ok {
			primary = "the primary creature type"
		}
		creatures, support := bracketInt(typal["creatureCount"]), bracketInt(typal["supportCount"])
		if creatures >= 10 && support < 2 {
			issues.add("typal_density_without_support", "warning", "Tribal density without enough support", fmt.Sprintf("The deck has a clear %s creature base, but few cards that actively reward or support that tribe.", primary), map[string]any{"primaryType": primary, "creatureCount": creatures, "supportCount": support}, "add_role")
		}
		if typal["commanderMatches"] != true && (typal["confidence"] == "medium" || typal["confidence"] == "high") {
			issues.add("typal_commander_mismatch", "info", "Commander does not match the main tribe", fmt.Sprintf("The deck looks like %s tribal, but the commander does not share that creature type.", primary), map[string]any{"primaryType": primary, "commanderMatches": false}, "review_package")
		}
		return
	}
	for _, value := range analysisList(typal["types"]) {
		t := analysisMap(value)
		if bracketInt(t["supportCount"]) >= 3 && bracketInt(t["creatureCount"]) < 8 {
			issues.add("typal_support_without_density", "warning", "Tribal support without enough creatures", fmt.Sprintf("The deck has support for %s tribal, but not enough matching creature cards to make that package reliable.", t["type"]), map[string]any{"primaryType": t["type"], "creatureCount": t["creatureCount"], "supportCount": t["supportCount"]}, "review_role_mix")
			return
		}
	}
}

func (issues *deckIssueList) consistency(result map[string]any, interaction, combo bool) {
	opening := analysisMap(result["openingHand"])
	rate := func(source map[string]any, key string, threshold float64, less, on bool, code, title, message, action string) {
		v := source[key]
		if v == nil || !on {
			return
		}
		n := analysisFloat(v)
		if less && n < threshold || !less && n > threshold {
			issues.add(code, "warning", title, message, map[string]any{key: v}, action)
		}
	}
	rate(opening, "keepableHandRate", .60, true, true, "low_keepable_hand_rate", "Low keepable hand rate", "Opening hand simulation estimates a low probability of seeing a keepable hand.", "adjust_ratio")
	rate(opening, "keepableManaRate", .60, true, true, "low_early_color_access", "Low early color access", "Opening hand simulation estimates low keepable mana, after color and tapped-land behavior.", "add_untapped_sources")
	rate(opening, "hasPrimaryColorRate", .70, true, true, "weak_primary_color_sources", "Weak primary color access", "Opening hand simulation estimates low access to the deck primary early color.", "add_colored_sources")
	rate(analysisMap(analysisPath(result, "colorAccess", "commanderCurve")), "canCastOnCurveRate", .55, true, true, "low_commander_castability", "Low commander castability", "Mana simulation estimates low probability of casting the commander on curve.", "add_commander_color_sources")
	rate(analysisMap(result["mulligan"]), "keepableBy6Rate", .75, true, true, "high_mulligan_pressure", "High mulligan pressure", "Opening hand simulation estimates a low probability of seeing a keepable hand by a mulligan to 6.", "adjust_ratio")
	rate(opening, "zeroOrOneLandRate", .30, false, true, "too_many_low_land_openers", "Too many low-land openers", "Opening hand simulation estimates a high probability of seeing zero-or-one-land hands.", "adjust_ratio")
	rate(opening, "fivePlusLandsRate", .20, false, true, "too_many_flooded_openers", "Too many flooded openers", "Opening hand simulation estimates a high probability of seeing five-plus-land hands.", "adjust_ratio")
	rate(opening, "tappedLandHeavyRate", .25, false, true, "too_many_tapped_lands", "Too many tapped lands", "Opening hand simulation estimates high tapped-land pressure.", "reduce_tapped_lands")
	rate(opening, "slowlandEarlyDelayRate", .25, false, true, "too_many_slow_lands", "Too many slow early lands", "Opening hand simulation estimates slowlands frequently delay early access.", "reduce_slow_lands")
	rate(opening, "earlyPlayInOpeningRate", .55, true, true, "low_early_development", "Low early development", "Opening hand simulation estimates a low probability of seeing an early play.", "adjust_ratio")
	rate(opening, "earlyInteractionInOpeningRate", .30, true, interaction, "low_early_interaction", "Low early interaction access", "Opening hand simulation estimates a low probability of seeing early interaction for this plan.", "adjust_ratio")
	rate(analysisMap(analysisPath(result, "byTurn", "turn3")), "permanentRampSeenRate", .35, true, true, "ramp_not_seen_early", "Ramp not seen early often enough", "Card access simulation estimates a low probability of seeing permanent ramp by turn 3.", "adjust_ratio")
	rate(analysisMap(result["comboAccess"]), "completeTwoCardComboByTurn5Rate", .15, true, combo, "low_combo_access", "Low direct combo access", "Card access simulation estimates a low probability of seeing a complete two-card combo by turn 5.", "adjust_ratio")
}

func (issues *deckIssueList) mana(mana map[string]any) {
	if len(mana) == 0 {
		return
	}
	fetch := analysisMap(mana["fetchlands"])
	count, dead := bracketInt(fetch["count"]), bracketInt(fetch["deadFetchlands"])
	if dead > 0 {
		severity := "warning"
		if dead >= max(1, count) {
			severity = "critical"
		}
		issues.add("fetchlands_without_targets", severity, "Fetchlands without valid targets", "Mana analysis found fetchlands that do not have valid fetch targets in the deck.", map[string]any{"deadFetchlands": dead, "fetchlands": count, "recommendedAction": "add_fetchable_targets"}, "add_fetchable_targets")
	}
	sources := analysisMap(mana["sources"])
	early := analysisMap(analysisPath(mana, "earlySources", "turn2"))
	req := analysisMap(mana["requirements"])
	pips := analysisMap(req["pipDemand"])
	earlyPips := analysisMap(req["earlyPipDemand"])
	cast := analysisMap(req["commanderCastability"])
	recommended := func(d, e int) int {
		if d <= 0 {
			return 0
		}
		bonus := 0
		if e > 0 {
			bonus = 3
		}
		return max(8, min(20, (d+1)/2+bonus))
	}
	colors := strings.Fields("white blue black red green colorless")
	primary := ""
	primaryDemand := 0
	for _, color := range colors {
		raw, ok := pips[color]
		if !ok {
			continue
		}
		if _, ok := sources[color]; !ok {
			continue
		}
		d := bracketInt(raw)
		e := bracketInt(earlyPips[color])
		s := bracketInt(sources[color])
		es := bracketInt(early[color])
		rec := recommended(d, e)
		if d > primaryDemand {
			primaryDemand = d
			primary = color
		}
		if d > 0 && s < rec {
			severity := "warning"
			if s < max(6, int(math.Floor(float64(rec)*.65))) {
				severity = "critical"
			}
			issues.add("low_colored_sources", severity, "Low colored sources", fmt.Sprintf("The deck has low %s source density for its pip demand.", color), map[string]any{"color": color, "sourceCount": s, "pipDemand": d, "earlyPipDemand": e, "recommendedSources": rec, "recommendedAction": "add_" + color + "_sources"}, "add_colored_sources")
		}
		if e > 0 && es < min(8, max(4, (e+1)/2)) {
			issues.add("low_early_color_access", "warning", "Low early color access", fmt.Sprintf("Early cards require %s, but turn-two source access looks low.", color), map[string]any{"color": color, "earlySourceCount": es, "earlyPipDemand": e}, "add_untapped_sources")
		}
	}
	if primary != "" && bracketInt(sources[primary]) < recommended(primaryDemand, bracketInt(earlyPips[primary])) {
		issues.add("weak_primary_color_sources", "warning", "Weak primary color sources", "The deck primary color has fewer sources than its pip demand suggests.", map[string]any{"color": primary, "sourceCount": bracketInt(sources[primary]), "pipDemand": primaryDemand, "earlyPipDemand": bracketInt(earlyPips[primary])}, "add_colored_sources")
	}
	pressure := func(v any) bool { return v == "warning" || v == "critical" }
	for _, color := range colors {
		m := analysisMap(cast[color])
		status := deckString(m["status"])
		if pressure(status) {
			issues.add("commander_color_bottleneck", status, "Commander color bottleneck", fmt.Sprintf("Commander castability is constrained by %s sources.", color), map[string]any{"color": color, "requiredPips": bracketInt(m["requiredPips"]), "sourceCount": bracketInt(m["sourceCount"]), "earlySourceCount": bracketInt(m["earlySourceCount"]), "status": status}, "add_commander_color_sources")
		}
	}
	cycle := analysisMap(mana["landCycleAnalysis"])
	lands := analysisMap(mana["lands"])
	if count > 0 {
		for _, color := range colors {
			n := bracketInt(analysisPath(fetch, "effectiveColorSources", color))
			u := bracketInt(analysisPath(fetch, "untappedEffectiveColorSources", color))
			t := bracketInt(analysisPath(fetch, "tappedOnlyEffectiveColorSources", color))
			if n > 0 && t > 0 && u == 0 {
				issues.add("fetchlands_mostly_tapped_targets", "warning", "Fetchlands mostly find tapped targets", fmt.Sprintf("Fetchlands find %s, but only through tapped targets.", color), map[string]any{"color": color, "fetchlands": count, "effectiveColorSources": n, "untappedEffectiveColorSources": u, "tappedOnlyEffectiveColorSources": t}, "improve_fetch_targets")
			}
		}
		if cycle["fetchSynergyScore"] == "warning" && analysisFloat(cycle["typedLandDensity"]) < .25 {
			issues.add("typed_land_density_low_for_fetches", "warning", "Typed land density is low for fetches", "Fetchlands are present, but typed fetchable target density looks low.", map[string]any{"fetchlands": count, "typedLandDensity": analysisFloat(cycle["typedLandDensity"]), "fetchSynergyScore": cycle["fetchSynergyScore"]}, "add_fetchable_targets")
		}
	}
	if cycle["tappedLandPressure"] == "critical" {
		issues.add("too_many_tapped_lands", "warning", "Too many tapped lands", "Mana analysis sees high tapped-land pressure, which can slow early development.", map[string]any{"tappedLandPressure": cycle["tappedLandPressure"], "tappedLands": lands["tappedLands"], "conditionallyTappedLands": lands["conditionallyTappedLands"]}, "reduce_tapped_lands")
	}
	if pressure(cycle["colorlessUtilityPressure"]) {
		issues.add("colorless_land_pressure", "warning", "Colorless utility land pressure", "Mana analysis sees enough colorless utility lands to pressure colored source counts.", map[string]any{"colorlessUtilityPressure": cycle["colorlessUtilityPressure"], "colorlessUtilityLands": lands["colorlessUtilityLands"]}, "reduce_colorless_utility_lands")
	}
	for _, rule := range []struct{ key, code, title, message, action string }{
		{"checklandSupport", "typed_land_density_low_for_checklands", "Typed land density is low for checklands", "Mana analysis sees checklands without enough typed/basic land support.", "improve_checkland_support"},
		{"filterlandInputPressure", "filterlands_need_input_sources", "Filterlands need input sources", "Mana analysis sees filterlands that may not provide independent colored access early.", "reduce_unsupported_filterlands"},
		{"pathwayColorChoicePressure", "pathways_create_color_choice_pressure", "Pathways create color choice pressure", "Mana analysis sees pathway density that can force mutually exclusive early color choices.", "reduce_pathway_color_pressure"},
		{"bounceLandTempoPressure", "bounce_lands_tempo_risk", "Bounce lands create tempo risk", "Mana analysis sees bounce lands that can slow early land development.", "reduce_bounce_lands"},
	} {
		if pressure(cycle[rule.key]) {
			e := map[string]any{rule.key: cycle[rule.key]}
			issues.add(rule.code, "warning", rule.title, rule.message, e, rule.action)
			if rule.key == "checklandSupport" {
				issues.add("checklands_not_supported", "warning", "Checklands are not supported", "Checklands probably enter tapped too often because typed/basic land support is low.", e, "improve_checkland_support")
			}
		}
	}
	if n := bracketInt(analysisPath(mana, "landCycles", "painland")); n >= 6 {
		issues.add("painland_life_pressure", "info", "Painland life pressure", "Painlands are usually acceptable in Commander, but a high count can add up with other life costs.", map[string]any{"painlands": n}, "review_painland_life_pressure")
	}
}

func (issues *deckIssueList) wipes(metrics, archetypes, power map[string]any, minimum int) {
	roles := analysisMap(metrics["roles"])
	board := analysisMap(metrics["boardWipes"])
	r := func(k string) int { return bracketInt(roles[k]) }
	w := func(k string) int { return bracketInt(board[k]) }
	primary := deckString(archetypes["primary"])
	band := power["band"]
	high := band == "high_power" || band == "cedh_like"
	primaryIs := func(keys ...string) bool { return analysisHas([]string{primary}, keys...) }
	secondaryIs := func(keys ...string) bool { return analysisHas(archetypes["secondary"], keys...) }
	wantsHard := primaryIs("control", "midrange", "stax", "battlecruiser") || secondaryIs("control", "midrange", "stax") || high
	hard, creature, soft := w("hardTotal"), w("hardCreatureWipes"), w("massBounce")+w("pseudoTotal")+w("conditionalWipes")
	if len(board) == 0 {
		hard = r("boardWipes")
		creature = hard
		soft = r("massBounce") + r("pseudoWipes") + r("conditionalWipes")
	}
	if hard < minimum {
		severity := "warning"
		if hard == 0 && wantsHard {
			severity = "critical"
		}
		issues.add("low_hard_board_wipes", severity, "Few hard board wipes", fmt.Sprintf("Hard board wipes are below the baseline (%d detected, %d recommended).", hard, minimum), map[string]any{"boardWipes": hard, "hardCreatureWipes": creature, "minRecommended": minimum, "primaryArchetype": primary, "powerBand": band}, "add_hard_creature_wipe")
	}
	if soft >= 2 && soft > hard {
		issues.add("wipes_are_mostly_bounce_or_conditional", "warning", "Wipes are mostly soft or conditional", "Mass bounce, pseudo-wipes, and conditional wipes are separated from hard board wipes.", map[string]any{"boardWipes": hard, "softOrConditionalWipes": soft}, "review_role_mix")
	}
	if len(board) == 0 {
		return
	}
	total := w("total")
	if board["total"] == nil {
		total = max(hard, soft)
	}
	pseudo, combat, bounce, conditional := w("pseudoTotal"), w("combatOnlyWipes"), w("massBounce"), w("conditionalWipes")
	risk := w("selfPlanRiskWipes")
	answers := w("answersIndestructible")
	coverage := w("artifactEnchantmentWipes") + max(w("artifactWipes"), w("enchantmentWipes"))
	if total >= 2 && pseudo+combat+conditional >= int(math.Ceil(float64(total)*.6)) && hard < total {
		issues.add("wipes_are_mostly_pseudo", "warning", "Wipes are mostly pseudo-wipes", "The wipe count is mostly pseudo, combat-only, or conditional rather than reliable hard resets.", map[string]any{"totalWipes": total, "hardWipes": hard, "pseudoWipes": pseudo, "combatOnlyWipes": combat, "conditionalWipes": conditional}, "reduce_pseudo_wipes")
	}
	if total >= 2 && bounce >= max(2, (total+1)/2) && creature <= 1 {
		issues.add("wipes_are_mostly_bounce", "warning", "Wipes are mostly bounce", "The wipe package leans on mass bounce and has little hard creature reset coverage.", map[string]any{"totalWipes": total, "massBounce": bounce, "hardCreatureWipes": creature}, "add_hard_creature_wipe")
	}
	if hard > 0 && answers == 0 {
		issues.add("no_indestructible_answer", "warning", "No wipe answers indestructible", "The deck has board wipes, but none are classified as exile, sacrifice, -X/-X, tuck, or shuffle answers.", map[string]any{"hardWipes": hard, "answersIndestructible": answers}, "add_wipe_that_answers_indestructible")
	}
	if coverage == 0 && wantsHard {
		issues.add("no_artifact_enchantment_wipe_coverage", "warning", "No mass artifact or enchantment wipe coverage", "The deck has no mass artifact or enchantment wipe coverage for a plan that usually wants broad permanent answers.", map[string]any{"artifactWipes": w("artifactWipes"), "enchantmentWipes": w("enchantmentWipes"), "artifactEnchantmentWipes": w("artifactEnchantmentWipes"), "primaryArchetype": primary, "powerBand": band}, "add_artifact_enchantment_wipe")
	}
	if w("graveyardWipes") == 0 && r("graveyardHate") == 0 && (primaryIs("graveyard", "reanimator", "control") || secondaryIs("graveyard", "reanimator") || high) {
		issues.add("no_graveyard_wipe_coverage", "info", "No mass graveyard wipe coverage", "The current wipe package has no graveyard exile coverage for a plan or power band where that can matter.", map[string]any{"graveyardWipes": 0, "graveyardHate": r("graveyardHate"), "primaryArchetype": primary, "powerBand": band}, "add_graveyard_wipe")
	}
	creaturePlan := primaryIs("tokens", "typal", "voltron", "aggro", "creatures") || secondaryIs("tokens", "typal", "voltron", "aggro", "creatures") || r("tokenMakers") >= 5 || r("combatFinishers") >= 3
	if risk >= 3 && creaturePlan {
		issues.add("too_many_symmetrical_wipes_for_creature_deck", "warning", "Too many symmetrical wipes for a creature plan", "The deck has a creature-forward plan and several wipes that can reset its own board.", map[string]any{"selfPlanRiskWipes": risk, "hardCreatureWipes": creature, "primaryArchetype": primary}, "replace_symmetrical_wipe_with_asymmetrical")
	}
	notes := []string{}
	expensive := 0
	for _, v := range analysisList(board["details"]) {
		d := analysisMap(v)
		notes = append(notes, analysisStrings(d["notes"])...)
		mv := analysisFloat(d["manaValue"])
		cost := mv
		if d["effectiveCostMin"] != nil {
			cost = analysisFloat(d["effectiveCostMin"])
		}
		if mv >= 6 && cost >= 6 {
			expensive++
		}
	}
	if risk > 0 {
		issues.add("own_plan_collision_wipes", "warning", "Wipes collide with the deck plan", "Some wipes overlap with the deck own permanent, graveyard, artifact, enchantment, token, or creature plan.", map[string]any{"selfPlanRiskWipes": risk, "riskNotes": analysisStrings(notes)}, "reduce_self_harming_wipes")
	}
	if risk >= 2 {
		issues.add("board_wipes_self_plan_risk", "warning", "Board wipes may pressure the deck plan", "Some wipes overlap with the deck own permanent strategy.", map[string]any{"selfPlanRiskWipes": risk, "hardWipes": hard}, "review_role_mix")
	}
	average := analysisFloat(board["averageManaValue"])
	if expensive == 0 && average >= 6 {
		expensive = total
	}
	cheap := w("effectiveLowCostWipes")
	if total >= 2 && expensive >= int(math.Ceil(float64(total)*.6)) && cheap == 0 {
		issues.add("expensive_wipe_package", "warning", "Wipe package is expensive", "Most wipes cost six or more mana and no low-cost emergency wipe is classified.", map[string]any{"totalWipes": total, "expensiveWipes": expensive, "averageManaValue": average, "effectiveLowCostWipes": cheap}, "add_cheaper_wipe")
	}
	if total > 0 && cheap == 0 && (primaryIs("control", "midrange") || secondaryIs("control", "midrange") || high) {
		issues.add("no_cheap_emergency_wipe", "warning", "No cheap emergency wipe", "The deck has wipes, but none are classified as efficient low-cost emergency resets.", map[string]any{"totalWipes": total, "effectiveLowCostWipes": 0, "primaryArchetype": primary, "powerBand": band}, "add_cheaper_wipe")
	}
	if w("overloadedWipes") > 0 {
		issues.add("overload_wipe_available", "info", "Overload wipe available", "The deck has at least one wipe with an alternative mass mode such as overload.", map[string]any{"overloadedWipes": w("overloadedWipes")}, "none")
	}
	if w("asymmetricalWipes") > 0 || w("oneSidedWipes") > 0 {
		issues.add("asymmetrical_wipe_strength", "info", "Asymmetrical wipe strength", "The deck has one-sided or asymmetrical board wipe coverage.", map[string]any{"asymmetricalWipes": w("asymmetricalWipes"), "oneSidedWipes": w("oneSidedWipes")}, "none")
	}
	if w("modalWipes") > 0 {
		issues.add("modal_wipe_strength", "info", "Modal wipe strength", "The deck has flexible modal board wipe coverage.", map[string]any{"modalWipes": w("modalWipes")}, "none")
	}
	if w("opponentCompensationWipes") > 0 {
		issues.add("opponent_compensation_risk", "info", "Opponent compensation risk", "Some wipes can compensate opponents, for example by ramping or replacing resources.", map[string]any{"opponentCompensationWipes": w("opponentCompensationWipes")}, "review_opponent_compensation_wipes")
	}
}
