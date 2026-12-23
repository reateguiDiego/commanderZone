package main

import (
	"fmt"
	"math"
	"strings"
)

var bracketLabels = []string{"", "Exhibition", "Core", "Upgraded", "Optimized", "cEDH"}
var bracketCriteria = []string{"", "Theme-first decks with no Game Changers, no mass land denial, no extra turns and no two-card combos.", "Casual functional decks with no Game Changers, no mass land denial, no chaining extra turns and no two-card combos.", "Upgraded decks with up to 3 Game Changers, no mass land denial, no chaining extra turns and no two-card combos before turn 6.", "Optimized decks with no deck restrictions; can include mass land denial, early combos, many Game Changers and high speed.", "cEDH metagame decks with optimized win conditions, fast mana, efficient tutors, free interaction and strong mana efficiency."}

func bracketInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}
func bracketSignal(signals map[string]any, key string) map[string]any {
	v, _ := signals[key].(map[string]any)
	return v
}
func bracketCount(s map[string]any, key string) int {
	return bracketInt(bracketSignal(s, key)["count"])
}
func bracketClamp(n int) int            { return max(0, min(100, n)) }
func bracketScore(s map[string]any) int { return bracketClamp(bracketInt(s["score"])) }
func bracketCards(s map[string]any) any {
	if v, ok := s["cards"].([]any); ok {
		return v
	}
	if v, ok := s["cards"].([]map[string]any); ok {
		return v
	}
	return []any{}
}
func bracketCode(code string, params map[string]any, message string) map[string]any {
	var p any = params
	if len(params) == 0 {
		p = []any{}
	}
	return map[string]any{"code": code, "params": p, "message": message}
}
func classifyBracket(signals map[string]any) map[string]any {
	gc := bracketCount(signals, "gameChangerSignal")
	mass := bracketCount(signals, "massLandDenialSignal")
	extra := bracketSignal(signals, "extraTurnSignal")
	combos := bracketSignal(signals, "twoCardComboSignal")
	tutors := bracketSignal(signals, "nonLandTutorSignal")
	fast := bracketSignal(signals, "fastManaSignal")
	free := bracketSignal(signals, "freeInteractionSignal")
	compact := bracketSignal(signals, "compactWinconSignal")
	theme := bracketSignal(signals, "themeSignal")
	staples := bracketSignal(signals, "staplesSignal")
	speed := bracketSignal(signals, "speedSignal")
	meta := bracketSignal(signals, "metagameSignal")
	mana := bracketScore(bracketSignal(signals, "manaEfficiencySignal"))
	early := bracketInt(combos["beforeTurnSix"])
	chains := extra["chainsOrLoops"] == true
	efficient := bracketInt(tutors["efficientCount"])
	fastPremium := bracketInt(fast["premiumCount"])
	freePremium := bracketInt(free["premiumCount"])
	wincons := bracketInt(compact["count"])
	floor := 1
	if gc >= 4 {
		floor = 4
	} else if gc >= 1 {
		floor = 3
	}
	if mass > 0 || chains || extra["repeatableExtraTurns"] == true || early > 0 {
		floor = 4
	}
	if bracketInt(extra["count"]) > 0 {
		floor = max(floor, 2)
	}
	if bracketInt(combos["count"]) > 0 {
		floor = max(floor, 3)
	}
	staplesScore := bracketClamp(bracketScore(staples) + gc*12 + bracketInt(free["count"])*4 + int(math.Round(float64(bracketScore(theme))*.15)))
	speedScore := bracketClamp(bracketScore(speed) + efficient*6 + wincons*8 + freePremium*4)
	metaScore := bracketClamp(bracketScore(meta) + bracketInt(staples["cedhStaples"])*8 + fastPremium*8 + efficient*7 + freePremium*8 + wincons*10)
	themeScore := 100 - max(staplesScore, speedScore, metaScore, mana)
	if mana < 30 {
		themeScore += 25
	}
	themeScore = bracketClamp(themeScore)
	scores := map[string]any{"themeScore": themeScore, "staplesScore": staplesScore, "speedScore": speedScore, "metagameScore": metaScore, "manaEfficiencyScore": mana}
	archetype := strings.ToLower(strings.TrimSpace(deckString(theme["primaryArchetype"])))
	cedhArchetype := false
	for _, v := range []string{"cedh", "turbo", "consult", "breach"} {
		cedhArchetype = cedhArchetype || strings.Contains(archetype, v)
	}
	core := metaScore >= 80 && mana >= 60 && fastPremium >= 2 && efficient >= 2 && freePremium >= 2
	cedh := core && (wincons >= 1 && (early >= 1 || cedhArchetype) || staplesScore >= 95 && speedScore >= 95 && metaScore >= 95 && gc >= 10 && bracketInt(tutors["count"]) >= 10 && efficient >= 4)
	ceiling := 5
	if !cedh && metaScore >= 75 && mana < 60 {
		ceiling = 4
	}
	bracket := 2
	switch {
	case cedh:
		bracket = 5
	case floor >= 4:
		bracket = min(4, ceiling)
	case floor == 3:
		bracket = 3
		if speedScore >= 70 {
			bracket = min(4, ceiling)
		}
	case speedScore >= 70:
		bracket = min(4, ceiling)
	case staplesScore >= 50:
		bracket = 3
	case themeScore >= 80 && staplesScore < 30 && speedScore < 35:
		bracket = 1
	}
	confidence := "medium"
	if ceiling < 5 && metaScore >= 75 || bracket == 5 && cedh || floor >= 4 || floor == 3 && speedScore < 70 {
		confidence = "high"
	} else if max(themeScore, staplesScore, speedScore, metaScore, mana)-min(themeScore, staplesScore, speedScore, metaScore, mana) < 20 || themeScore >= 65 && staplesScore >= 45 {
		confidence = "low"
	}
	breakers := []string{}
	breakerExplanation := []any{}
	for _, b := range []struct {
		on            bool
		code, message string
	}{{mass > 0, "mass_land_denial", "Mass Land Denial sets an Optimized floor."}, {chains, "extra_turn_chaining", "Extra turn chaining or loops set an Optimized floor."}, {early > 0, "early_two_card_combo", "Two-card combos before turn 6 set an Optimized floor."}} {
		if b.on {
			breakers = append(breakers, b.code)
			breakerExplanation = append(breakerExplanation, bracketCode("bracket.rule_breaker."+b.code, nil, b.message))
		}
	}
	gcStatus := "none_detected"
	if gc >= 4 {
		gcStatus = "requires_bracket_4_plus"
	} else if gc >= 1 {
		gcStatus = "allowed_in_bracket_3"
	}
	official := map[string]any{"gameChangers": map[string]any{"count": gc, "cards": bracketCards(bracketSignal(signals, "gameChangerSignal")), "status": gcStatus}, "massLandDenial": map[string]any{"count": mass, "cards": bracketCards(bracketSignal(signals, "massLandDenialSignal")), "detected": bracketSignal(signals, "massLandDenialSignal")["detected"] == true}, "extraTurns": map[string]any{"count": bracketInt(extra["count"]), "cards": bracketCards(extra), "chainsOrLoops": chains}, "twoCardCombos": map[string]any{"count": bracketInt(combos["count"]), "beforeTurnSix": early > 0, "lateGameOnly": bracketInt(combos["lateGameOnly"]) > 0}, "nonLandTutors": map[string]any{"count": bracketInt(tutors["count"]), "efficientCount": efficient, "cards": bracketCards(tutors)}}
	reasons := []string{}
	plural := "s"
	if gc == 1 {
		plural = ""
	}
	if gc > 0 {
		reasons = append(reasons, fmt.Sprintf("Contains %d Game Changer%s, placing it above lower brackets.", gc, plural))
	}
	if mass > 0 {
		reasons = append(reasons, "Mass Land Denial was detected, so the bracket floor is Optimized.")
	} else {
		reasons = append(reasons, "No Mass Land Denial was detected.")
	}
	if early > 0 {
		reasons = append(reasons, "A two-card combo that can present before turn 6 was detected.")
	} else {
		reasons = append(reasons, "No early two-card combo was detected.")
	}
	if staplesScore >= 50 {
		reasons = append(reasons, "Staple density is consistent with Upgraded decks.")
	}
	if speedScore >= 70 {
		reasons = append(reasons, "Speed profile is consistent with Optimized decks.")
	}
	if metaScore >= 75 {
		reasons = append(reasons, "cEDH metagame signals are high.")
	}
	blocked := "Mana efficiency is not high enough for Bracket 5, so this remains Bracket 4."
	if bracket == 5 {
		reasons = append(reasons, "Mana efficiency is high enough for cEDH.")
	} else if ceiling == 4 && metaScore >= 75 {
		reasons = append(reasons, blocked)
	}
	floorMessage := fmt.Sprintf("Official Commander Bracket gates set a minimum bracket of %d.", floor)
	if floor > 1 {
		reasons = append(reasons, floorMessage)
	}
	codes := []any{}
	addReason := func(code string, p map[string]any, m string) {
		codes = append(codes, bracketCode("bracket.reason."+code, p, m))
	}
	if floor > 1 {
		addReason("official_floor", map[string]any{"floor": floor}, floorMessage)
	} else {
		addReason("no_official_floor", nil, "No official restriction gate raises this deck above Bracket 1.")
	}
	switch {
	case bracket == 5:
		addReason("cedh_package_complete", map[string]any{"manaEfficiencyScore": mana, "metagameScore": metaScore}, "cEDH package is complete and mana efficiency is high enough.")
	case ceiling == 4 && metaScore >= 75:
		addReason("mana_efficiency_blocks_cedh", map[string]any{"manaEfficiencyScore": mana}, blocked)
	case bracket == 4:
		addReason("cedh_package_incomplete", map[string]any{"metagameScore": metaScore, "manaEfficiencyScore": mana}, "The deck does not have the complete cEDH package required for Bracket 5.")
	case bracket == 3:
		addReason("speed_below_optimized", map[string]any{"speedScore": speedScore}, "Speed signals are not high enough for Bracket 4.")
	case bracket == 2:
		addReason("staples_speed_below_upgraded", map[string]any{"staplesScore": staplesScore, "speedScore": speedScore}, "Staple and speed signals are below the Upgraded threshold.")
	default:
		addReason("theme_first_low_power", map[string]any{"themeScore": themeScore}, "Theme-first and low-power signals keep the deck in Exhibition.")
	}
	if early == 0 {
		addReason("no_early_two_card_combo", nil, "No early two-card combo was detected.")
	}
	detected := []any{}
	addSignal := func(on bool, code string, p map[string]any, m string) {
		if on {
			detected = append(detected, bracketCode("bracket.signal."+code, p, m))
		}
	}
	addSignal(gc > 0, "game_changers_detected", map[string]any{"count": gc}, fmt.Sprintf("%d Game Changer%s detected.", gc, plural))
	addSignal(mass > 0, "mass_land_denial_detected", map[string]any{"count": mass}, "Mass Land Denial was detected.")
	addSignal(bracketInt(extra["count"]) > 0, "extra_turns_detected", map[string]any{"count": bracketInt(extra["count"]), "chainsOrLoops": chains}, "Extra turn cards were detected.")
	addSignal(bracketInt(combos["count"]) > 0, "two_card_combos_detected", map[string]any{"count": bracketInt(combos["count"]), "beforeTurnSix": early}, "Two-card combo lines were detected.")
	addSignal(bracketInt(tutors["count"]) > 0, "non_land_tutors_detected", map[string]any{"count": bracketInt(tutors["count"]), "efficientCount": efficient}, "Strategic non-land tutors were detected.")
	addSignal(fastPremium > 0, "premium_fast_mana_detected", map[string]any{"premiumCount": fastPremium}, "Premium fast mana was detected.")
	addSignal(freePremium > 0, "premium_free_interaction_detected", map[string]any{"premiumCount": freePremium}, "Premium free interaction was detected.")
	addSignal(wincons > 0, "compact_wincons_detected", map[string]any{"count": wincons}, "Compact win conditions were detected.")
	addSignal(true, "mana_efficiency_score", map[string]any{"manaEfficiencyScore": mana}, fmt.Sprintf("Mana efficiency score is %d.", mana))
	primary := "detectable power, speed and staple signals are low and the deck appears theme-first."
	switch {
	case ceiling == 4 && metaScore >= 75:
		primary = "the deck has cEDH-like metagame signals, but its mana efficiency is not high enough for Bracket 5."
	case bracket == 5:
		primary = "the deck combines cEDH metagame signals with strong mana efficiency, fast mana, tutors, free interaction and compact win conditions."
	case floor >= 4:
		primary = "official bracket gates set an Optimized floor for this deck."
	case bracket == 4:
		primary = "the deck has speed and compact win-condition signals consistent with Optimized play."
	case floor == 3:
		primary = "official bracket gates place it above Core and Exhibition decks."
	case bracket == 3:
		primary = "staple density and synergy signals are consistent with Upgraded decks."
	case bracket == 2:
		primary = "it looks like a functional casual deck without stronger restriction or speed signals."
	}
	long := []string{fmt.Sprintf("CommanderZone estimates this deck as Bracket %d - %s.", bracket, bracketLabels[bracket]), fmt.Sprintf("The official-gate floor is %d and the current ceiling is %d.", floor, ceiling), fmt.Sprintf("The difference scores are theme %d, staples %d, speed %d, metagame %d and mana efficiency %d.", themeScore, staplesScore, speedScore, metaScore, mana), strings.Join(reasons, " ")}
	if bracket < 5 {
		if ceiling == 4 {
			long = append(long, "It does not move to Bracket 5 because the mana profile is not strong enough for the detected metagame signals.")
		} else {
			long = append(long, "It does not move higher because the higher-bracket speed, metagame or mana-efficiency package is incomplete.")
		}
	}
	criteria := []any{}
	for i := 1; i <= 5; i++ {
		criteria = append(criteria, map[string]any{"bracket": i, "label": bracketLabels[i], "summary": bracketCriteria[i]})
	}
	explanation := map[string]any{"short": fmt.Sprintf("Estimated as Bracket %d - %s because %s", bracket, bracketLabels[bracket], primary), "long": strings.Join(long, " "), "officialCriteria": criteria, "detectedSignalsExplanation": detected, "ruleBreakersExplanation": breakerExplanation, "differenceModel": map[string]string{"theme": "Difference between Bracket 1 and 2.", "staples": "Difference between Bracket 2 and 3.", "speed": "Difference between Bracket 3 and 4.", "metagame": "Difference between Bracket 4 and 5.", "manaEfficiency": "Important factor for Bracket 5."}, "reasonCodes": codes}
	return map[string]any{"bracket": bracket, "label": bracketLabels[bracket], "confidence": confidence, "method": "commander_brackets_beta_v1", "floor": floor, "ceiling": ceiling, "ruleBreakers": breakers, "differences": scores, "officialSignals": official, "reasonCodes": codes, "reasons": reasons, "warnings": []string{"Commander Brackets are a pregame communication tool. CommanderZone assigns an operational bracket from detectable deck signals."}, "explanation": explanation}
}
