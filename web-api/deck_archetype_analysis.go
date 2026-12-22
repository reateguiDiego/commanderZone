package main

import (
	"fmt"
	"sort"
	"strings"
)

func archetypeAnalysis(metrics map[string]any, cards []map[string]any, combos, typal map[string]any) (map[string]any, []any) {
	roles, _ := metrics["roles"].(map[string]int)
	roleRefs, _ := metrics["roleCards"].(map[string][]map[string]any)
	weights := map[string]float64{}
	signals := map[string]int{}
	refs := map[string][]map[string]any{}
	order := strings.Fields("combo aristocrats reanimator control stax blink tokens typal voltron_infect spellslinger artifact enchantress landfall theft discard mill lifegain")
	for _, k := range order {
		refs[k] = []map[string]any{}
	}
	addRefs := func(k string, items []map[string]any) {
		for _, c := range items {
			refs[k] = appendAnalysisRef(refs[k], c)
		}
	}
	roleMap := map[string]string{"combo": "comboPieces trueTutors protection fastMana", "aristocrats": "sacrificeOutlets sacrificePayoffs tokenMakers recursion payoffs", "reanimator": "reanimation recursion discard", "control": "spotRemoval creatureRemoval artifactRemoval enchantmentRemoval counterspells boardWipes draw cardSelection stax tax", "stax": "stax tax symmetricalStaxRisk", "blink": "enablers payoffs", "tokens": "tokenMakers payoffs combatFinishers", "voltron_infect": "protection infectThreats combatFinishers", "spellslinger": "costReducers draw cardSelection rituals burstMana", "landfall": "rampSearch", "discard": "discard", "lifegain": "lifegain"}
	for _, k := range order {
		for _, role := range strings.Fields(roleMap[k]) {
			addRefs(k, roleRefs[role])
		}
	}
	for _, c := range cards {
		p := analysisProfile(c)
		q := analysisQuantity(c)
		for k, v := range analysisMap(p["archetypeWeights"]) {
			weights[k] += analysisFloat(v) * float64(q)
		}
		typ := strings.ToLower(deckString(p["typeLine"]))
		flag := func(k string) bool { return analysisFlag(c, k) }
		sub := func(k ...string) bool { return analysisSubrole(c, k...) }
		condition := func(k string) bool { return analysisHas(p["conditionKeys"], k) }
		types := analysisMap(p["types"])
		matches := map[string]bool{"compactWincons": flag("compact_wincon"), "efficientTutors": flag("efficient_tutor") || analysisPath(p, "flags", "efficientTutor") == true, "manaPositiveComboPieces": flag("mana_positive_combo_piece"), "freeInteraction": flag("free_interaction") || analysisPath(p, "flags", "freeInteraction") == true, "largeThreats": analysisFloat(p["manaValue"]) >= 6 && types["land"] != true, "graveyard": condition("requires_discard_outlets") || analysisRole(c, "recursion", "reanimation"), "equipmentAura": strings.Contains(typ, "equipment") || strings.Contains(typ, "aura"), "instantSorcery": analysisBool(types, "instant", "sorcery"), "storm": sub("storm") || condition("storm_like"), "artifact": types["artifact"] == true, "enchantment": types["enchantment"] == true, "landfall": sub("landfall"), "theft": sub("theft"), "discard": sub("discard_payoff"), "mill": sub("mill"), "blink": sub("blink", "blink_enabler")}
		for key, on := range matches {
			if on {
				signals[key] += q
			}
		}
		ref := comboReference(c)
		for k, on := range map[string]bool{"combo": matches["compactWincons"] || matches["efficientTutors"] || matches["manaPositiveComboPieces"] || matches["freeInteraction"], "reanimator": matches["largeThreats"], "voltron_infect": matches["equipmentAura"], "spellslinger": matches["instantSorcery"] || sub("storm"), "artifact": matches["artifact"], "enchantress": matches["enchantment"], "landfall": matches["landfall"], "theft": matches["theft"], "discard": matches["discard"], "mill": matches["mill"], "blink": matches["blink"]} {
			if on {
				addRefs(k, []map[string]any{ref})
			}
		}
	}
	for _, group := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		for _, v := range analysisList(combos[group]) {
			c := analysisMap(v)
			for _, k := range []string{"cards", "missingCards"} {
				for _, r := range analysisList(c[k]) {
					addRefs("combo", []map[string]any{analysisMap(r)})
				}
			}
		}
	}
	if types, ok := typal["types"].([]map[string]any); ok && len(types) > 0 {
		for _, k := range []string{"creatureCards", "supportCards"} {
			if list, ok := types[0][k].([]map[string]any); ok {
				addRefs("typal", list)
			}
		}
	}
	scores := []map[string]any{}
	score := func(k string, n int, evidence ...string) {
		if evidence == nil {
			evidence = []string{}
		}
		scores = append(scores, map[string]any{"archetype": k, "score": bracketClamp(n), "evidence": evidence, "cards": refs[k]})
	}
	label := func(n int, s string) string { return fmt.Sprintf("%d %s", n, s) }
	win := bracketInt(combos["winLikeCount"])
	infinite := bracketInt(combos["infiniteManaCount"]) + bracketInt(combos["infiniteDamageCount"]) + bracketInt(combos["infiniteTokensCount"])
	partial := bracketInt(combos["partialOneMissingCount"])
	n := 0
	e := []string{}
	for _, r := range []struct {
		count, cap, mult int
		label            string
	}{{win, 40, 24, "complete win-like combos"}, {infinite, 24, 12, "complete infinite combos"}, {partial, 16, 4, "one-card-away combo lines"}, {signals["compactWincons"], 12, 6, "compact wincons"}, {signals["efficientTutors"], 12, 3, "efficient tutors"}, {signals["manaPositiveComboPieces"], 8, 4, "mana-positive combo pieces"}, {signals["freeInteraction"] + roles["protection"], 8, 2, "protection/free interaction pieces"}, {roles["comboPieces"], 6, 1, "raw combo-piece cards"}} {
		if points := min(r.cap, r.count*r.mult); points > 0 {
			n += points
			e = append(e, label(r.count, r.label))
		}
	}
	if roles["comboPieces"] >= 6 && win == 0 && partial <= 1 {
		n = min(n, 39)
		e = append(e, "combo-piece density exists, but no complete win-like line was detected")
	}
	score("combo", n, e...)
	outlets, payoffs, fodder := roles["sacrificeOutlets"], roles["sacrificePayoffs"]+min(4, roles["payoffs"]), roles["tokenMakers"]+roles["recursion"]
	n = min(30, outlets*8) + min(28, payoffs*6) + min(22, fodder*3)
	e = []string{label(outlets, "real sacrifice outlets"), label(payoffs, "sacrifice/payoff cards"), label(fodder, "token or recursion support cards")}
	if outlets < 2 || payoffs < 2 || fodder < 2 {
		n = min(n, 44)
		if roles["oneShotSacrifice"]+roles["selfSacrifice"] > outlets {
			e = append(e, "one-shot/self-sacrifice cards do not replace real outlets")
		}
	}
	score("aristocrats", n, e...)
	reanimation, graveyard, threats := roles["reanimation"], roles["recursion"]+roles["discard"]+signals["graveyard"], signals["largeThreats"]
	n = min(36, reanimation*9) + min(22, graveyard*4) + min(16, threats*4)
	e = []string{label(reanimation, "reanimation cards"), label(graveyard, "graveyard setup/support cards")}
	if threats > 0 {
		e = append(e, label(threats, "large threats"))
	}
	if reanimation < 2 || graveyard < 2 {
		n = min(n, 42)
	}
	score("reanimator", n, e...)
	interaction := roles["spotRemoval"] + roles["creatureRemoval"] + roles["artifactRemoval"] + roles["enchantmentRemoval"]
	counter, wipes, draw := roles["counterspells"], roles["boardWipes"], roles["draw"]+roles["cardSelection"]
	score("control", min(26, counter*5)+min(26, interaction*3)+min(18, wipes*6)+min(18, draw*2)+min(8, (roles["stax"]+roles["tax"])*2), label(counter, "counterspells"), label(interaction, "removal cards"), label(wipes, "hard board wipes"), label(draw, "draw/selection cards"))
	score("stax", min(46, roles["stax"]*9)+min(24, roles["tax"]*6)+min(10, roles["symmetricalStaxRisk"]*2), label(roles["stax"], "stax cards"), label(roles["tax"], "tax cards"), label(roles["symmetricalStaxRisk"], "symmetrical stax-risk cards"))
	score("tokens", min(34, roles["tokenMakers"]*5)+min(24, roles["payoffs"]*4)+min(18, roles["combatFinishers"]*6), label(roles["tokenMakers"], "token makers"), label(roles["payoffs"], "payoffs"), label(roles["combatFinishers"], "combat finishers"))
	n = 0
	e = []string{}
	if typal["detected"] == true {
		creatures, support := bracketInt(typal["creatureCount"]), bracketInt(typal["supportCount"])
		n = min(44, creatures*3) + min(24, support*6)
		e = append(e, label(creatures, deckString(typal["primaryType"])+" creature cards"), label(support, "tribal support cards"))
		if typal["commanderMatches"] == true {
			n += 14
			e = append(e, "commander matches the primary creature type")
		}
		if typal["confidence"] == "high" {
			n += 10
		}
	}
	score("typal", n, e...)
	score("voltron_infect", min(26, roles["protection"]*4)+min(26, roles["infectThreats"]*10)+min(18, roles["combatFinishers"]*5)+min(16, signals["equipmentAura"]*4), label(roles["protection"], "protection cards"), label(roles["infectThreats"], "infect threats"), label(signals["equipmentAura"], "equipment/aura signals"))
	burst := roles["rituals"] + roles["burstMana"]
	score("spellslinger", min(24, signals["instantSorcery"]*2)+min(18, roles["costReducers"]*5)+min(16, draw*2)+min(16, burst*4)+min(14, signals["storm"]*7), label(signals["instantSorcery"], "instant/sorcery cards"), label(roles["costReducers"], "cost reducers"), label(burst, "ritual/burst mana cards"))
	for _, k := range []string{"blink", "artifact", "enchantress", "landfall", "theft", "discard", "mill", "lifegain"} {
		sanity := signals[k]
		switch k {
		case "blink":
			sanity += roles["enablers"] + roles["payoffs"]
		case "enchantress":
			sanity = signals["enchantment"]
		case "landfall":
			sanity += roles["rampSearch"]
		case "discard":
			sanity += roles["discard"]
		case "lifegain":
			sanity = roles["lifegain"]
		}
		weight := weights[k]
		n = min(48, signalRound(weight*2)) + min(20, sanity*3)
		if weight > 0 && sanity < 4 {
			n = min(n, 45)
		}
		if sanity < 8 {
			n = min(n, 62)
		}
		score(k, n, fmt.Sprintf("%.1f aggregated archetype weight", weight), label(sanity, "supporting role/type signals"))
	}
	priority := map[string]int{}
	for i, k := range order {
		priority[k] = i
	}
	sort.Slice(scores, func(i, j int) bool {
		a, b := scores[i], scores[j]
		if a["score"] != b["score"] {
			return bracketInt(a["score"]) > bracketInt(b["score"])
		}
		ac, bc := len(a["cards"].([]map[string]any)), len(b["cards"].([]map[string]any))
		if ac != bc {
			return ac > bc
		}
		return priority[deckString(a["archetype"])] < priority[deckString(b["archetype"])]
	})
	top, second := bracketInt(scores[0]["score"]), bracketInt(scores[1]["score"])
	competitive := 0
	for _, s := range scores {
		if bracketInt(s["score"]) >= max(35, top-10) {
			competitive++
		}
	}
	fragmented := top < 45 || top-second < 8 && top < 70 || competitive >= 4
	primary, confidence := deckString(scores[0]["archetype"]), "low"
	issues := []any{}
	if fragmented {
		primary = "mixed"
		if top >= 45 {
			confidence = "fragmented"
		}
		issues = append(issues, map[string]any{"code": "fragmented_plan", "severity": "warning", "title": "Fragmented plan", "message": "The deck shows several competing archetype signals without a clearly dominant plan.", "evidence": map[string]any{"topArchetype": scores[0]["archetype"], "topScore": top, "secondScore": second}, "suggestedActionType": "review_package"})
	} else if top >= 75 && top-second >= 15 {
		confidence = "high"
	} else if top >= 55 && top-second >= 8 {
		confidence = "medium"
	}
	secondary := []string{}
	for _, s := range scores {
		k := deckString(s["archetype"])
		if k != primary && bracketInt(s["score"]) >= 35 {
			secondary = append(secondary, k)
			break
		}
	}
	public := []any{}
	for _, s := range scores {
		k := deckString(s["archetype"])
		if primary == "mixed" && len(public) == 0 || k == primary || len(secondary) > 0 && k == secondary[0] {
			public = append(public, s)
		}
	}
	return map[string]any{"primary": primary, "secondary": secondary, "confidence": confidence, "scores": public}, issues
}
