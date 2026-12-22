package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

func analysisRefKey(c map[string]any) string {
	for _, k := range []string{"deckCardId", "cardId", "oracleId", "name"} {
		if s := deckString(c[k]); s != "" {
			return s
		}
	}
	return ""
}
func appendAnalysisRef(list []map[string]any, c map[string]any) []map[string]any {
	key := analysisRefKey(c)
	if key == "" {
		return list
	}
	for _, v := range list {
		if analysisRefKey(v) == key {
			return list
		}
	}
	return append(list, c)
}
func aggregateAnalysisRoles(cards, unmatched []map[string]any) map[string]any {
	roles := map[string]int{}
	refs := map[string][]map[string]any{}
	for _, k := range strings.Fields("lands permanentRamp fastMana burstMana rituals manaFixing oneShotMana draw cardSelection trueTutors typedTutors landTutors rampSearch opponentTutors spotRemoval creatureRemoval artifactRemoval enchantmentRemoval counterspells protection graveyardHate boardWipes massBounce pseudoWipes conditionalWipes exileWipes asymmetricalWipes overloadedWipes artifactWipes enchantmentWipes graveyardWipes answersIndestructibleWipes modalWipes scalableWipes combatOnlyWipes sacrificeOutlets oneShotSacrifice selfSacrifice sacrificePayoffs wincons combatFinishers combatSupport infectThreats extraCombatEngines stax tax symmetricalStaxRisk tokenMakers payoffs enablers comboPieces recursion reanimation costReducers fetchlands colorFixing landRamp manaRocks manaDorks discard lifegain") {
		roles[k] = 0
		refs[k] = []map[string]any{}
	}
	quality := map[string]map[string]int{}
	qualityRefs := map[string]map[string][]map[string]any{}
	for _, k := range []string{"ramp", "tutor", "wipe", "protection", "wincon"} {
		quality[k] = map[string]int{}
		qualityRefs[k] = map[string][]map[string]any{}
		for _, v := range []string{"premium", "good", "medium", "slow", "oneShot"} {
			quality[k][v] = 0
			qualityRefs[k][v] = []map[string]any{}
		}
	}
	identity := map[string]bool{}
	for _, c := range cards {
		for k := range comboColors(analysisProfile(c)["colorIdentity"]) {
			identity[k] = true
		}
	}
	total, missing, lands := 0, 0, 0
	for _, c := range unmatched {
		missing += analysisQuantity(c)
	}
	for _, c := range cards {
		q := analysisQuantity(c)
		total += q
		p, m := analysisProfile(c), analysisMana(c)
		ref := comboReference(c)
		add := func(k string) { roles[k] += q; refs[k] = appendAnalysisRef(refs[k], ref) }
		land := analysisLand(c) || analysisRole(c, "land")
		if land {
			lands += q
			add("lands")
		}
		oneShot := analysisBool(m, "isOneShotMana", "isRitual", "isBurstMana") || analysisPath(p, "roleScores", "ramp", "repeatability") == "one_shot" || analysisRole(c, "burst_mana", "ritual") || analysisSubrole(c, "one_shot_mana")
		excludesTutor := analysisBool(m, "isFetchland", "isLand", "isLandRamp", "isLandTutor", "isLandSearchToBattlefield", "isLandSearchToHand") || member(deckString(m["manaSourceCategory"]), "fetchland|land_ramp|ramp_search|land_tutor")
		for _, pair := range strings.Fields("permanentRamp:ramp fastMana:fast_mana burstMana:burst_mana rituals:ritual manaFixing:mana_fixing draw:draw cardSelection:card_selection spotRemoval:spot_removal creatureRemoval:creature_removal artifactRemoval:artifact_removal enchantmentRemoval:enchantment_removal counterspells:counterspell protection:protection graveyardHate:graveyard_hate boardWipes:board_wipe sacrificeOutlets:sacrifice_outlet wincons:wincon combatFinishers:combat_finisher stax:stax tax:tax tokenMakers:token_maker payoffs:payoff enablers:enabler comboPieces:combo_piece recursion:recursion reanimation:reanimation costReducers:cost_reducer discard:discard lifegain:lifegain") {
			k := strings.Split(pair, ":")
			if !analysisRole(c, k[1]) {
				continue
			}
			if len(m) > 0 && member(k[0], "permanentRamp|fastMana|burstMana|rituals|manaFixing|costReducers") {
				continue
			}
			if k[0] == "permanentRamp" && oneShot || k[0] == "sacrificeOutlets" && analysisSubrole(c, "one_shot_sacrifice", "self_sacrifice") {
				continue
			}
			add(k[0])
		}
		for _, pair := range strings.Fields("typedTutors:typed_tutor landTutors:land_tutor rampSearch:ramp_search opponentTutors:opponent_tutor massBounce:mass_bounce pseudoWipes:pseudo_wipe conditionalWipes:conditional_wipe oneShotSacrifice:one_shot_sacrifice selfSacrifice:self_sacrifice sacrificePayoffs:sacrifice_payoff combatSupport:combat_support infectThreats:infect_threat") {
			k := strings.Split(pair, ":")
			if (land || excludesTutor) && member(k[0], "typedTutors|landTutors|rampSearch|opponentTutors") {
				continue
			}
			if analysisSubrole(c, k[1]) {
				add(k[0])
			}
		}
		if !land && !excludesTutor && !analysisSubrole(c, "opponent_tutor") && (analysisSubrole(c, "true_tutor") || analysisRole(c, "tutor") && !analysisSubrole(c, "typed_tutor", "land_tutor", "ramp_search", "opponent_tutor", "true_tutor")) {
			add("trueTutors")
		}
		if oneShot && m["isOneShotMana"] != true {
			add("oneShotMana")
		}
		if len(m) == 0 && !analysisRole(c, "fast_mana") && (analysisPath(p, "flags", "fastMana") == true || analysisFlag(c, "fast_mana")) {
			add("fastMana")
		}
		if analysisHas(p["conditionKeys"], "symmetrical_stax_risk") {
			add("symmetricalStaxRisk")
		}
		if analysisRole(c, "extra_combat") || analysisSubrole(c, "extra_combat_engine") {
			add("extraCombatEngines")
		}
		if len(m) > 0 {
			for _, pair := range strings.Fields("fetchlands:isFetchland manaRocks:isManaRock manaDorks:isManaDork fastMana:isFastMana burstMana:isBurstMana rituals:isRitual oneShotMana:isOneShotMana costReducers:isCostReducer") {
				k := strings.Split(pair, ":")
				if m[k[1]] == true {
					add(k[0])
				}
			}
			if m["isFetchland"] != true {
				if m["isLandTutor"] == true || m["manaSourceCategory"] == "land_tutor" {
					add("landTutors")
				}
				if analysisBool(m, "isLandRamp", "isLandSearchToBattlefield") || member(deckString(m["manaSourceCategory"]), "land_ramp|ramp_search") {
					add("rampSearch")
				}
				if m["isLandRamp"] == true {
					add("landRamp")
				}
			}
			if m["isPermanentRamp"] == true && !analysisBool(m, "isRitual", "isBurstMana", "isOneShotMana", "isCostReducer") {
				add("permanentRamp")
			}
			covered := comboColors(m["producedManaColors"])
			for _, t := range analysisStrings(m["fetchableLandTypes"]) {
				for i, typ := range []string{"plains", "island", "swamp", "mountain", "forest"} {
					if strings.EqualFold(t, typ) {
						covered[basicColors[i]] = true
					}
				}
			}
			if m["producesAnyColor"] == true {
				for k := range identity {
					covered[k] = true
				}
			}
			n := 0
			for k := range covered {
				if identity[k] {
					n++
				}
			}
			if len(identity) >= 2 && n >= 2 {
				add("colorFixing")
				add("manaFixing")
			}
		}
		for _, pair := range []string{"ramp:ramp", "tutor:tutor", "wipe:board_wipe", "protection:protection", "wincon:wincon"} {
			k := strings.Split(pair, ":")
			if k[0] == "tutor" && (land || excludesTutor) {
				continue
			}
			score := analysisMap(analysisPath(p, "roleScores", k[1]))
			value := deckString(score["quality"])
			if _, ok := quality[k[0]][value]; ok {
				quality[k[0]][value] += q
				qualityRefs[k[0]][value] = appendAnalysisRef(qualityRefs[k[0]][value], ref)
			}
			if score["repeatability"] == "one_shot" {
				quality[k[0]]["oneShot"] += q
				qualityRefs[k[0]]["oneShot"] = appendAnalysisRef(qualityRefs[k[0]]["oneShot"], ref)
			}
		}
	}
	return map[string]any{"cards": map[string]int{"totalCards": total + missing, "uniqueCards": len(cards) + len(unmatched), "resolvedCards": total, "unmatchedCards": missing, "lands": lands, "nonlands": max(0, total-lands)}, "roles": roles, "roleCards": refs, "quality": quality, "qualityCards": qualityRefs}
}

var typalCreature = regexp.MustCompile(`(?i)\bcreature\b`)

func creatureSubtypes(typ string) []string {
	typ = strings.NewReplacer("—", "-", "–", "-").Replace(typ)
	result := []string{}
	seen := map[string]bool{}
	for _, face := range strings.Split(typ, "//") {
		if !typalCreature.MatchString(face) {
			continue
		}
		_, sub, ok := strings.Cut(face, "-")
		if !ok {
			continue
		}
		words := strings.Fields(sub)
		for i := 0; i < len(words); i++ {
			word := strings.Trim(words[i], " \t\n\r\x00\v,.;:()[]")
			if word == "" {
				continue
			}
			if strings.EqualFold(word, "Time") && i+1 < len(words) && strings.EqualFold(words[i+1], "Lord") {
				word = "Time Lord"
				i++
			}
			if !seen[word] {
				seen[word] = true
				result = append(result, word)
			}
		}
	}
	return result
}
func analyzeTypal(cards []map[string]any) map[string]any {
	groups := map[string]map[string]any{}
	generic := []map[string]any{}
	total := 0
	group := func(t string) map[string]any {
		if groups[t] == nil {
			groups[t] = map[string]any{"type": t, "creatureCount": 0, "supportCount": 0, "commanderMatches": false, "creatureCards": []map[string]any{}, "supportCards": []map[string]any{}}
		}
		return groups[t]
	}
	for _, c := range cards {
		q := analysisQuantity(c)
		types := creatureSubtypes(deckString(analysisProfile(c)["typeLine"]))
		ref := comboReference(c)
		if len(types) > 0 {
			total += q
			for _, t := range types {
				g := group(t)
				g["creatureCount"] = bracketInt(g["creatureCount"]) + q
				g["creatureCards"] = appendAnalysisRef(g["creatureCards"].([]map[string]any), ref)
				if c["section"] == "commander" {
					g["commanderMatches"] = true
				}
			}
		}
		support := analysisFloat(analysisPath(analysisProfile(c), "archetypeWeights", "typal")) > 0 || analysisSubrole(c, "typal", "anthem", "tribal")
		if !support {
			continue
		}
		if len(types) == 0 {
			generic = appendAnalysisRef(generic, ref)
			continue
		}
		for _, t := range types {
			g := group(t)
			g["supportCount"] = bracketInt(g["supportCount"]) + q
			g["supportCards"] = appendAnalysisRef(g["supportCards"].([]map[string]any), ref)
		}
	}
	types := []map[string]any{}
	for _, g := range groups {
		for _, ref := range generic {
			g["supportCards"] = appendAnalysisRef(g["supportCards"].([]map[string]any), ref)
			g["supportCount"] = bracketInt(g["supportCount"]) + analysisQuantity(ref)
		}
		types = append(types, g)
	}
	sort.Slice(types, func(i, j int) bool {
		a, b := types[i], types[j]
		for _, k := range []string{"creatureCount", "supportCount"} {
			if a[k] != b[k] {
				return bracketInt(a[k]) > bracketInt(b[k])
			}
		}
		return deckString(a["type"]) < deckString(b["type"])
	})
	types = types[:min(6, len(types))]
	out := map[string]any{"detected": false, "primaryType": nil, "confidence": "low", "creatureCount": 0, "supportCount": 0, "commanderMatches": false, "types": types}
	if len(types) == 0 || total == 0 {
		return out
	}
	top := types[0]
	n, s := bracketInt(top["creatureCount"]), bracketInt(top["supportCount"])
	commander := top["commanderMatches"] == true
	share := float64(n) / float64(total)
	if n >= 8 && share >= .35 || n >= 5 && share >= .25 && (commander || s >= 2) || n >= 12 && share >= .25 {
		out["detected"], out["primaryType"], out["creatureCount"], out["supportCount"], out["commanderMatches"] = true, top["type"], n, s, commander
		if n >= 18 && s >= 5 && commander && share >= .55 {
			out["confidence"] = "high"
		} else if n >= 12 || s >= 2 || commander {
			out["confidence"] = "medium"
		}
	}
	return out
}
func analyzePower(cards []map[string]any, combos map[string]any) map[string]any {
	signals := map[string]int{}
	refs := map[string][]map[string]any{}
	for _, k := range strings.Fields("fastMana efficientTutors freeInteraction compactWincons completeWinLikeCombos completeInfiniteCombos lowOpportunityCost cedhStaples manaPositiveComboPieces highPowerStaples gameChanger strongTutors strongProtection") {
		signals[k] = 0
		refs[k] = []map[string]any{}
	}
	signals["completeWinLikeCombos"] = bracketInt(combos["winLikeCount"])
	signals["completeInfiniteCombos"] = bracketInt(combos["infiniteManaCount"]) + bracketInt(combos["infiniteDamageCount"]) + bracketInt(combos["infiniteTokensCount"])
	for _, c := range cards {
		p := analysisProfile(c)
		ref := comboReference(c)
		strong := func(role string) bool {
			v := analysisPath(p, "roleScores", role, "quality")
			return v == "premium" || v == "good"
		}
		matches := map[string]bool{"fastMana": analysisRole(c, "fast_mana") || analysisFlag(c, "fast_mana") || analysisPath(p, "flags", "fastMana") == true, "efficientTutors": analysisFlag(c, "efficient_tutor") || analysisPath(p, "flags", "efficientTutor") == true, "freeInteraction": analysisFlag(c, "free_interaction") || analysisPath(p, "flags", "freeInteraction") == true, "compactWincons": analysisFlag(c, "compact_wincon"), "lowOpportunityCost": analysisFlag(c, "low_opportunity_cost"), "cedhStaples": analysisFlag(c, "cedh_staple") || analysisPath(p, "flags", "cedhStaple") == true, "manaPositiveComboPieces": analysisFlag(c, "mana_positive_combo_piece"), "highPowerStaples": analysisFlag(c, "high_power_staple"), "gameChanger": p["isGameChanger"] == true || analysisFlag(c, "manual_game_changer"), "strongTutors": strong("tutor") && !analysisSubrole(c, "typed_tutor", "land_tutor", "ramp_search", "opponent_tutor"), "strongProtection": strong("protection")}
		for key, on := range matches {
			if on {
				signals[key] += analysisQuantity(c)
				refs[key] = appendAnalysisRef(refs[key], ref)
			}
		}
	}
	for _, v := range analysisList(combos["complete"]) {
		c := analysisMap(v)
		for _, k := range []string{"completeWinLikeCombos", "completeInfiniteCombos"} {
			if k == "completeWinLikeCombos" && c["producesWinLike"] != true || k == "completeInfiniteCombos" && !analysisBool(c, "producesInfiniteMana", "producesInfiniteDamage", "producesInfiniteTokens") {
				continue
			}
			for _, card := range analysisList(c["cards"]) {
				refs[k] = appendAnalysisRef(refs[k], analysisMap(card))
			}
		}
	}
	score := 0
	evidence := []string{}
	for _, r := range []struct {
		k, label  string
		max, mult int
	}{{"completeWinLikeCombos", "complete win-like combos", 36, 18}, {"completeInfiniteCombos", "complete infinite combos", 18, 9}, {"compactWincons", "compact wincons", 16, 8}, {"efficientTutors", "efficient tutors", 18, 6}, {"fastMana", "fast mana cards", 16, 5}, {"freeInteraction", "free interaction cards", 14, 5}, {"cedhStaples", "cEDH staple flags", 18, 9}, {"manaPositiveComboPieces", "mana-positive combo pieces", 12, 6}, {"highPowerStaples", "high-power staple flags", 12, 6}, {"gameChanger", "game changer/manual game changer cards", 10, 5}, {"strongTutors", "strong tutor signals", 8, 3}, {"strongProtection", "strong protection signals", 8, 2}, {"lowOpportunityCost", "low opportunity cost cards as flexibility", 4, 1}} {
		n := signals[r.k]
		if points := min(r.max, n*r.mult); points > 0 {
			score += points
			evidence = append(evidence, fmt.Sprintf("%d %s", n, r.label))
		}
	}
	raw := 0
	for _, k := range strings.Fields("completeWinLikeCombos completeInfiniteCombos compactWincons efficientTutors fastMana freeInteraction cedhStaples manaPositiveComboPieces highPowerStaples") {
		raw += signals[k]
	}
	if signals["lowOpportunityCost"] >= 8 && raw == 0 {
		score = min(score, 34)
		evidence = append(evidence, "low opportunity cost density alone did not raise the power band")
	}
	band := "precon_like"
	switch {
	case signals["completeWinLikeCombos"] >= 2 && signals["efficientTutors"]+signals["fastMana"]+signals["freeInteraction"]+signals["cedhStaples"] >= 8 || score >= 78 && (signals["completeWinLikeCombos"] > 0 || signals["cedhStaples"] > 0):
		band = "cedh_like"
	case score >= 62:
		band = "high_power"
	case score >= 45:
		band = "high_casual"
	case score >= 30:
		band = "upgraded"
	case score >= 14:
		band = "casual"
	}
	confidence := "low"
	if raw >= 6 || signals["completeWinLikeCombos"] > 0 && raw >= 3 {
		confidence = "high"
	} else if raw >= 3 || score >= 35 {
		confidence = "medium"
	}
	return map[string]any{"band": band, "confidence": confidence, "signals": signals, "signalCards": refs, "evidence": evidence, "notes": []string{"Low opportunity cost cards count as flexibility, not raw power.", "Power is a conservative band estimate, not a numeric level or match outcome prediction."}}
}
