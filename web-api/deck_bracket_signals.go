package main

import (
	"math"
	"strings"
)

const denialNames = "armageddon|ravages of war|ruination|sunder|jokulhaups|obliterate|decree of annihilation|winter orb|static orb|blood moon|magus of the moon|back to basics|stasis"
const turnsNames = "time warp|temporal manipulation|nexus of fate|expropriate|time stretch|capture of jingzhou|temporal mastery|walk the aeons|karn's temporal sundering"
const efficientNames = "demonic tutor|vampiric tutor|imperial seal|gamble|diabolic intent|mystical tutor|enlightened tutor|worldly tutor|eladamri's call|green sun's zenith|finale of devastation|demonic consultation|tainted pact|grim tutor|personal tutor|spellseeker|stoneforge mystic|fabricate|recruiter of the guard"
const fastNames = "mana crypt|mox diamond|chrome mox|mox opal|lotus petal|jeweled lotus|mana vault|grim monolith|ancient tomb|sol ring"
const freeNames = "force of will|force of negation|fierce guardianship|deflecting swat|deadly rollick|flawless maneuver|pact of negation|mental misstep|mindbreak trap|snuff out|subtlety|endurance|fury|solitude"
const compactNames = "thassa's oracle|demonic consultation|tainted pact|underworld breach|dockside extortionist|isochron scepter|dramatic reversal|food chain|hermit druid|ad nauseam|doomsday"

func analysisNamed(c map[string]any, names string) bool {
	n := analysisName(c)
	for _, v := range strings.Split(names, "|") {
		if n == v {
			return true
		}
	}
	return false
}
func analysisLegal(c map[string]any) bool {
	p := analysisProfile(c)
	_, a := p["commanderLegal"]
	_, b := p["commanderBanned"]
	return !a && !b || p["commanderLegal"] == true && p["commanderBanned"] != true
}
func analysisTutor(c map[string]any) bool {
	m := analysisMana(c)
	if analysisBool(m, "isFetchland", "isLand", "isLandRamp", "isLandTutor", "isLandSearchToBattlefield", "isLandSearchToHand") || analysisLand(c) || analysisRole(c, "land") || analysisSubrole(c, "land_tutor", "ramp_search", "opponent_tutor", "fetchland") {
		return false
	}
	switch m["manaSourceCategory"] {
	case "fetchland", "land_ramp", "ramp_search", "land_tutor":
		return false
	}
	return analysisNamed(c, efficientNames) || analysisSubrole(c, "true_tutor", "typed_tutor") || analysisRole(c, "tutor")
}
func analysisFast(c map[string]any) bool {
	return analysisMana(c)["isFastMana"] == true || analysisRole(c, "fast_mana") || analysisFlag(c, "fast_mana") || analysisPath(analysisProfile(c), "flags", "fastMana") == true || analysisNamed(c, fastNames)
}
func analysisFree(c map[string]any) bool {
	return analysisNamed(c, freeNames) || analysisFlag(c, "free_interaction") || analysisPath(analysisProfile(c), "flags", "freeInteraction") == true
}
func analysisWinCombo(c map[string]any) bool {
	return analysisBool(c, "producesWinLike", "producesWin", "lethalLoop", "producesInfiniteMana", "producesInfiniteDamage", "producesInfiniteTokens")
}
func signalCards(cards []map[string]any, predicate func(map[string]any) bool) map[string]any {
	refs := []map[string]any{}
	count := 0
	for _, c := range cards {
		if predicate(c) {
			count += analysisQuantity(c)
			refs = append(refs, analysisReference(c))
		}
	}
	return map[string]any{"count": count, "cards": uniqueAnalysisRefs(refs)}
}
func signalCount(c map[string]any, k string) int { return bracketInt(c[k]) }
func signalRound(v float64) int                  { return int(math.Round(v)) }
func signalStatusPressure(s any) int {
	switch s {
	case "critical":
		return 100
	case "warning":
		return 70
	case "good", "excellent":
		return 10
	}
	return 35
}
func detectBracketSignals(resolved []map[string]any, metrics, combos, mana, archetypes map[string]any) map[string]any {
	cards := []map[string]any{}
	byOracle := map[string]map[string]any{}
	for _, c := range resolved {
		if analysisLegal(c) {
			cards = append(cards, c)
			byOracle[deckString(c["oracleId"])] = c
		}
	}
	gc := signalCards(cards, func(c map[string]any) bool {
		return analysisProfile(c)["isGameChanger"] == true || analysisFlag(c, "game_changer", "manual_game_changer")
	})
	mass := signalCards(cards, func(c map[string]any) bool {
		return analysisNamed(c, denialNames) || analysisHas(analysisProfile(c)["conditionKeys"], "mass_land_denial", "land_denial", "mana_denial") || analysisSubrole(c, "mass_land_denial", "land_denial", "mana_denial")
	})
	mass["detected"] = signalCount(mass, "count") > 0
	extra := signalCards(cards, func(c map[string]any) bool {
		return analysisNamed(c, turnsNames) || analysisRole(c, "extra_turn") || analysisSubrole(c, "extra_turn", "extra_turn_engine")
	})
	repeat := false
	for _, c := range cards {
		repeat = repeat || analysisNamed(c, "nexus of fate|walk the aeons") || analysisHas(analysisProfile(c)["conditionKeys"], "extra_turn_loop", "repeatable_extra_turn", "extra_turn_engine")
	}
	extra["repeatableExtraTurns"] = repeat
	extra["chainsOrLoops"] = repeat || signalCount(extra, "count") >= 3
	twoItems := []any{}
	compactItems := []any{}
	early, late := 0, 0
	for _, c := range cards {
		if analysisFlag(c, "compact_wincon") || analysisNamed(c, compactNames) {
			compactItems = append(compactItems, map[string]any{"kind": "card", "card": analysisReference(c)})
		}
	}
	for _, v := range analysisList(combos["complete"]) {
		c := analysisMap(v)
		if !analysisWinCombo(c) {
			continue
		}
		required := analysisStrings(c["requiredOracleIds"])
		size := len(required)
		if c["comboSize"] != nil {
			size = bracketInt(c["comboSize"])
		}
		if size <= 3 {
			compactItems = append(compactItems, map[string]any{"kind": "combo", "comboVariantId": spellString(c["comboVariantId"]), "externalId": spellString(c["externalId"]), "name": spellString(c["name"]), "cards": analysisList(c["cards"])})
		}
		if size != 2 {
			continue
		}
		known, total := 0, 0.0
		for _, id := range required {
			if card := byOracle[id]; card != nil {
				known++
				total += analysisFloat(analysisProfile(card)["manaValue"])
			}
		}
		fast := bracketInt(c["comboPowerScore"]) >= 70 || member(deckString(c["bracketTag"]), "bracket_4|bracket_5|cedh|high_power|fast") || known >= 2 && total <= 5 && c["requiresTemplate"] != true
		if fast {
			early++
		} else {
			late++
		}
		item := project(c, "comboVariantId externalId name comboPowerScore comboComplexityScore bracketTag")
		item["beforeTurnSix"], item["lateGameOnly"], item["requiresCommander"], item["requiresTemplate"], item["cards"] = fast, !fast, c["requiresCommander"] == true, c["requiresTemplate"] == true, analysisList(c["cards"])
		twoItems = append(twoItems, item)
	}
	two := map[string]any{"count": len(twoItems), "beforeTurnSix": early, "lateGameOnly": late, "combos": twoItems}
	compact := map[string]any{"count": len(compactItems), "cardsOrCombos": compactItems}
	tutors := signalCards(cards, analysisTutor)
	efficient := 0
	for _, c := range cards {
		quality := analysisPath(analysisProfile(c), "roleScores", "tutor", "quality")
		if analysisTutor(c) && (analysisNamed(c, efficientNames) || analysisFlag(c, "efficient_tutor") || analysisPath(analysisProfile(c), "flags", "efficientTutor") == true || quality == "premium" || quality == "good") {
			efficient += analysisQuantity(c)
		}
	}
	tutors["efficientCount"] = efficient
	fast := signalCards(cards, analysisFast)
	premium, permanent, oneShot, colorless, colored := 0, 0, 0, 0, 0
	for _, c := range cards {
		if !analysisFast(c) {
			continue
		}
		q := analysisQuantity(c)
		m := analysisMana(c)
		if analysisNamed(c, fastNames) {
			premium += q
		}
		if analysisBool(m, "isPermanentRamp", "isManaRock", "isManaDork") || analysisLand(c) || analysisPath(analysisProfile(c), "types", "artifact") == true || analysisPath(analysisProfile(c), "types", "creature") == true {
			permanent += q
		}
		if analysisBool(m, "isOneShotMana", "isRitual", "isBurstMana") {
			oneShot += q
		}
		colors := analysisStrings(m["producedManaColors"])
		if len(colors) == 1 && strings.EqualFold(colors[0], "C") || len(colors) == 0 && m["producesColorless"] == true {
			colorless += q
		}
		if analysisHas(m["producedManaColors"], "W", "U", "B", "R", "G") || m["producesAnyColor"] == true {
			colored += q
		}
	}
	fast["premiumCount"], fast["permanentCount"], fast["oneShotCount"], fast["colorlessCount"], fast["coloredCount"] = premium, permanent, oneShot, colorless, colored
	free := signalCards(cards, analysisFree)
	freePremium := 0
	for _, c := range cards {
		if analysisFree(c) && analysisNamed(c, freeNames) {
			freePremium += analysisQuantity(c)
		}
	}
	free["premiumCount"] = freePremium
	lands := analysisMap(mana["lands"])
	cycles := analysisMap(mana["landCycleAnalysis"])
	requirements := analysisMap(mana["requirements"])
	ramp := analysisMap(mana["ramp"])
	fixing := analysisMap(mana["fixing"])
	fetch := analysisMap(mana["fetchlands"])
	totalLands := max(0, signalCount(lands, "total"))
	untapped, tapped := 0, 0
	if totalLands > 0 {
		untapped = min(100, signalRound(float64(signalCount(lands, "untappedLands"))*100/float64(totalLands)))
		tapped = signalRound((float64(signalCount(lands, "tappedLands")) + .5*float64(signalCount(lands, "conditionallyTappedLands"))) * 100 / float64(totalLands))
	}
	slow := 0
	for _, k := range []string{"bounceLandTempoPressure", "pathwayColorChoicePressure", "filterlandInputPressure", "checklandSupport"} {
		slow = max(slow, signalStatusPressure(cycles[k]))
	}
	utility := signalStatusPressure(cycles["colorlessUtilityPressure"])
	earlySources := analysisMap(analysisPath(mana, "earlySources", "turn2"))
	demand := analysisMap(requirements["earlyPipDemand"])
	colorScore, nColors := 0, 0
	for _, color := range []string{"white", "blue", "black", "red", "green"} {
		d := signalCount(demand, color)
		if d > 0 {
			colorScore += min(100, signalRound(float64(signalCount(earlySources, color))*100/float64(max(1, d*3))))
			nColors++
		}
	}
	if nColors == 0 {
		colorScore = 50
	} else {
		colorScore = signalRound(float64(colorScore) / float64(nColors))
	}
	fetchScore := 55
	switch cycles["fetchSynergyScore"] {
	case "good":
		fetchScore = 85
	case "warning":
		fetchScore = 45
	case "critical":
		fetchScore = 15
	}
	if n := signalCount(fetch, "count"); n > 0 {
		fetchScore -= signalRound(float64(signalCount(fetch, "deadFetchlands")) * 45 / float64(n))
	}
	fetchScore = bracketClamp(fetchScore)
	castScore, nCast := 0, 0
	for _, v := range analysisMap(requirements["commanderCastability"]) {
		c := analysisMap(v)
		if c == nil {
			continue
		}
		score := 55
		switch c["status"] {
		case "excellent":
			score = 100
		case "good":
			score = 80
		case "warning":
			score = 45
		case "critical":
			score = 15
		}
		castScore += score
		nCast++
	}
	if nCast == 0 {
		castScore = 50
	} else {
		castScore = signalRound(float64(castScore) / float64(nCast))
	}
	fixScore := min(100, signalCount(fixing, "landRampFixing")*8+signalCount(fixing, "artifactFixing")*6+signalCount(fixing, "creatureFixing")*6+signalCount(fixing, "rainbowSources")*7)
	mv, count := 0.0, 0
	for _, c := range cards {
		if !analysisLand(c) {
			q := analysisQuantity(c)
			mv += analysisFloat(analysisProfile(c)["manaValue"]) * float64(q)
			count += q
		}
	}
	curveScore := 50
	if count > 0 {
		curveScore = bracketClamp(80 - max(0, signalRound((mv/float64(count)-2.6)*16)) + min(20, signalCount(ramp, "permanentRamp")*3+signalCount(fast, "count")*4))
	}
	score := bracketClamp(40 + min(18, premium*4) + signalRound(float64(colorScore-50)*.22) + signalRound(float64(untapped-55)*.18) + signalRound(float64(castScore-50)*.14) + signalRound(float64(fixScore-35)*.08) + signalRound(float64(curveScore-50)*.10) - signalRound(float64(tapped)*.18) - signalRound(float64(slow)*.11) - signalRound(float64(utility)*.08) + signalRound(float64(fetchScore-50)*.08))
	reasons := []string{}
	if premium > 0 {
		reasons = append(reasons, "Premium fast mana improves early deployment.")
	}
	if colorScore >= 75 {
		reasons = append(reasons, "Early colored access is strong.")
	} else if colorScore > 0 && colorScore < 45 {
		reasons = append(reasons, "Early colored access is constrained.")
	}
	if tapped >= 30 {
		reasons = append(reasons, "Tapped land pressure slows early turns.")
	}
	if utility >= 70 {
		reasons = append(reasons, "Colorless utility lands pressure colored source counts.")
	}
	if castScore < 50 {
		reasons = append(reasons, "Commander castability is weak for the current sources.")
	}
	efficiency := map[string]any{"score": score, "fastManaPremiumCount": premium, "earlyColorAccessScore": colorScore, "untappedSourceScore": untapped, "tappedLandPressure": tapped, "slowLandPressure": slow, "colorlessUtilityPressure": utility, "fetchTargetQuality": fetchScore, "commanderCastability": castScore, "rampFixingQuality": fixScore, "curveCompatibility": curveScore, "reasons": reasons}
	primary, confidence := deckString(archetypes["primary"]), deckString(archetypes["confidence"])
	if primary == "" {
		primary = "unknown"
	}
	if confidence == "" {
		confidence = "low"
	}
	themeScore := 0
	if scores := analysisList(archetypes["scores"]); len(scores) > 0 {
		themeScore = signalCount(analysisMap(scores[0]), "score")
	}
	if primary == "mixed" || primary == "unknown" {
		themeScore = min(45, themeScore)
	} else {
		themeScore = min(100, themeScore)
	}
	theme := map[string]any{"primaryArchetype": primary, "confidence": confidence, "score": themeScore}
	cedh, high, low := 0, 0, 0
	refs := []map[string]any{}
	for _, c := range cards {
		q := analysisQuantity(c)
		matched := false
		if analysisFlag(c, "cedh_staple") || analysisPath(analysisProfile(c), "flags", "cedhStaple") == true {
			cedh += q
			matched = true
		}
		if analysisFlag(c, "high_power_staple") {
			high += q
			matched = true
		}
		if analysisFlag(c, "low_opportunity_cost") {
			low += q
			matched = true
		}
		if matched {
			refs = append(refs, analysisReference(c))
		}
	}
	staples := map[string]any{"score": min(100, cedh*14+high*9+low*2), "cedhStaples": cedh, "highPowerStaples": high, "lowOpportunityCost": low, "cards": uniqueAnalysisRefs(refs)}
	speed := map[string]any{"score": min(100, premium*9+signalCount(fast, "count")*4+early*22+signalRound(float64(score)*.35)), "fastManaCount": signalCount(fast, "count"), "premiumFastManaCount": premium, "beforeTurnSixTwoCardCombos": early, "manaEfficiencyScore": score}
	roles := analysisMap(metrics["roles"])
	hate, counters, stax := signalCount(roles, "graveyardHate"), signalCount(roles, "counterspells"), signalCount(roles, "stax")
	meta := map[string]any{"score": min(100, freePremium*12+signalCount(free, "count")*6+signalCount(mass, "count")*10+hate*3+counters*2+stax*4), "freeInteractionCount": signalCount(free, "count"), "premiumFreeInteractionCount": freePremium, "massLandDenialCount": signalCount(mass, "count"), "graveyardHateCount": hate, "counterspellCount": counters, "staxCount": stax}
	return map[string]any{"gameChangerSignal": gc, "massLandDenialSignal": mass, "extraTurnSignal": extra, "twoCardComboSignal": two, "nonLandTutorSignal": tutors, "fastManaSignal": fast, "freeInteractionSignal": free, "compactWinconSignal": compact, "manaEfficiencySignal": efficiency, "themeSignal": theme, "staplesSignal": staples, "speedSignal": speed, "metagameSignal": meta}
}
