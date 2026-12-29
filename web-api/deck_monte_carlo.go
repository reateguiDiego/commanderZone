package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// MT19937 with PHP Randomizer's bounded integer rejection sampling.
type monteRandom struct {
	state [624]uint32
	index int
}

func newMonteRandom(seed string) *monteRandom {
	h := sha256.Sum256([]byte(seed))
	n := binary.BigEndian.Uint32(h[:4]) & 0x7fffffff
	if n == 0 {
		n = 1
	}
	r := &monteRandom{index: 624}
	r.state[0] = n
	for i := 1; i < 624; i++ {
		v := r.state[i-1]
		r.state[i] = 1812433253*(v^(v>>30)) + uint32(i)
	}
	return r
}
func (r *monteRandom) next() uint32 {
	if r.index >= 624 {
		for i := 0; i < 624; i++ {
			v := (r.state[i] & 0x80000000) | (r.state[(i+1)%624] & 0x7fffffff)
			r.state[i] = r.state[(i+397)%624] ^ (v >> 1)
			if v&1 != 0 {
				r.state[i] ^= 0x9908b0df
			}
		}
		r.index = 0
	}
	v := r.state[r.index]
	r.index++
	v ^= v >> 11
	v ^= (v << 7) & 0x9d2c5680
	v ^= (v << 15) & 0xefc60000
	return v ^ (v >> 18)
}
func (r *monteRandom) bounded(n int) int {
	if n <= 1 {
		return 0
	}
	max := uint32(n - 1)
	if max&(max+1) == 0 {
		return int(r.next() & max)
	}
	limit := uint64(1) << 32
	limit -= limit % uint64(n)
	for {
		v := r.next()
		if uint64(v) < limit {
			return int(v % uint32(n))
		}
	}
}

type monteCard struct {
	id, cycle                                 string
	flags                                     map[string]bool
	colors, types, fetchColors, fetchUntapped []string
	pathway                                   string
}
type monteContext struct {
	commander, early []string
	primary          string
	commanderValue   float64
	commanderPips    map[string]int
	hasCommander     bool
	fetch            map[string]map[string]any
}

func monteColorNames(v any) []string {
	out := []string{}
	for _, color := range analysisStrings(v) {
		n := manaColorNames[strings.ToUpper(color)]
		if n == "" {
			n = strings.ToLower(color)
			if !member(n, "white|blue|black|red|green|colorless") {
				continue
			}
		}
		if !wipeHas(out, n) {
			out = append(out, n)
		}
	}
	return out
}
func monteManaContext(cards []map[string]any, mana map[string]any) monteContext {
	m := monteContext{fetch: map[string]map[string]any{}}
	demand := analysisMap(analysisPath(mana, "requirements", "earlyPipDemand"))
	primaryDemand := 0
	for _, c := range strings.Fields("white blue black red green") {
		n := bracketInt(demand[c])
		if n > 0 {
			m.early = append(m.early, c)
			if n > primaryDemand {
				primaryDemand = n
				m.primary = c
			}
		}
	}
	for _, c := range cards {
		if c["section"] != "commander" {
			continue
		}
		p := analysisProfile(c)
		for _, color := range monteColorNames(p["colorIdentity"]) {
			if !wipeHas(m.commander, color) {
				m.commander = append(m.commander, color)
			}
		}
		if !m.hasCommander {
			m.hasCommander = true
			m.commanderValue = analysisFloat(p["manaValue"])
			m.commanderPips = manaPips(strings.ToUpper(deckString(p["manaCost"])))
		}
	}
	if len(m.commander) == 0 {
		for _, c := range strings.Fields("white blue black red green") {
			if analysisPath(mana, "requirements", "commanderCastability", c) != nil {
				m.commander = append(m.commander, c)
			}
		}
	}
	if len(m.early) == 0 {
		m.early = m.commander
	}
	if m.primary == "" && len(m.early) > 0 {
		m.primary = m.early[0]
	}
	switch list := analysisPath(mana, "fetchlands", "details").(type) {
	case []map[string]any:
		for _, d := range list {
			m.fetch[deckString(d["oracleId"])] = d
		}
	case []any:
		for _, v := range list {
			d := analysisMap(v)
			m.fetch[deckString(d["oracleId"])] = d
		}
	}
	return m
}
func monteFlags(c map[string]any, ctx monteContext) monteCard {
	p, m := analysisProfile(c), analysisMana(c)
	land := analysisLand(c) || analysisRole(c, "land")
	burst := analysisBool(m, "isBurstMana", "isRitual", "isOneShotMana") || analysisRole(c, "burst_mana", "ritual") || analysisSubrole(c, "one_shot_mana")
	reducer := m["isCostReducer"] == true || analysisRole(c, "cost_reducer")
	ramp := !reducer && !burst && (analysisBool(m, "isPermanentRamp", "isLandRamp", "isManaRock", "isManaDork") || analysisRole(c, "ramp") && analysisPath(p, "roleScores", "ramp", "repeatability") != "one_shot")
	fast := !reducer && (m["isFastMana"] == true || analysisRole(c, "fast_mana") || analysisFlag(c, "fast_mana") || analysisPath(p, "flags", "fastMana") == true)
	interaction := analysisRole(c, "spot_removal", "creature_removal", "artifact_removal", "enchantment_removal", "counterspell", "graveyard_hate") || analysisPath(p, "flags", "freeInteraction") == true
	draw := analysisRole(c, "draw", "card_selection")
	tutor := !land && !analysisBool(m, "isFetchland", "isLandRamp", "isLandTutor", "isLandSearchToBattlefield") && (analysisSubrole(c, "true_tutor") || analysisRole(c, "tutor") && !analysisSubrole(c, "land_tutor", "ramp_search", "opponent_tutor", "fetchland"))
	protection := analysisRole(c, "protection")
	win := analysisRole(c, "wincon") || analysisFlag(c, "compact_wincon")
	piece := analysisRole(c, "combo_piece") || analysisFlag(c, "compact_wincon", "mana_positive_combo_piece")
	development := ramp || fast || draw || tutor || win || piece || analysisRole(c, "enabler", "token_maker") || reducer
	mv := analysisFloat(p["manaValue"])
	colors := monteColorNames(m["producedManaColors"])
	if len(colors) == 0 {
		colors = monteColorNames(p["producedMana"])
	}
	if m["producesAnyColor"] == true {
		for _, color := range ctx.commander {
			if !wipeHas(colors, color) {
				colors = append(colors, color)
			}
		}
	}
	if m["producesColorless"] == true && !wipeHas(colors, "colorless") {
		colors = append(colors, "colorless")
	}
	pathway := ""
	for _, wanted := range ctx.early {
		if wipeHas(colors, wanted) {
			pathway = wanted
			break
		}
	}
	if pathway == "" {
		for _, color := range colors {
			if color != "colorless" {
				pathway = color
				break
			}
		}
	}
	f := ctx.fetch[deckString(c["oracleId"])]
	cycle := strings.ToLower(deckString(m["landCycleType"]))
	return monteCard{id: deckString(c["oracleId"]), cycle: cycle, colors: colors, types: analysisStrings(m["basicLandTypes"]), fetchColors: monteColorNames(f["effectiveColors"]), fetchUntapped: monteColorNames(f["untappedEffectiveColors"]), pathway: pathway, flags: map[string]bool{"land": land, "fetch": m["isFetchland"] == true, "validFetch": m["isFetchland"] == true && f != nil && f["dead"] == false, "colorless": m["producesColorless"] == true || wipeHas(colors, "colorless"), "tapped": m["entersTapped"] == true, "conditional": analysisBool(m, "entersTappedConditionally", "producedManaIsConditional"), "canUntap": m["canEnterUntapped"] == true, "permanentRamp": ramp, "manaRock": m["isManaRock"] == true, "manaDork": m["isManaDork"] == true, "fastMana": fast, "burstMana": burst, "costReducer": reducer, "earlyInteraction": interaction, "drawOrSelection": draw, "trueTutor": tutor, "protection": protection, "wincon": win, "comboPiece": piece, "compactWincon": analysisFlag(c, "compact_wincon"), "earlyPlay": !land && mv <= 2 && (development || interaction || protection), "highManaValue": !land && mv >= 5, "development": development, "reactive": interaction || protection}}
}

// Reset the permutation for each draw to preserve the seeded shuffle sequence.
func monteDraw(library []monteCard, order []int, out []monteCard, r *monteRandom) []monteCard {
	for i := range order {
		order[i] = i
	}
	for i := len(order) - 1; i > 0; i-- {
		j := r.bounded(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	out = out[:min(len(out), len(order))]
	for i := range out {
		out[i] = library[order[len(order)-1-i]]
	}
	return out
}

var monteHandFlags = strings.Fields("permanentRamp fastMana burstMana earlyInteraction drawOrSelection trueTutor protection wincon comboPiece compactWincon earlyPlay highManaValue development reactive")

func monteHand(hand []monteCard, plans [][]string) map[string]int {
	stats := map[string]int{}
	seen := map[string]bool{}
	for _, c := range hand {
		seen[c.id] = true
		for _, k := range monteHandFlags {
			if c.flags[k] {
				stats[k]++
			}
		}
		if c.flags["land"] {
			stats["lands"]++
		}
		if c.flags["earlyInteraction"] || c.flags["protection"] {
			stats["interaction"]++
		}
	}
	for _, p := range plans {
		if len(p) == 2 && seen[p[0]] && seen[p[1]] {
			stats["completeTwoCardCombo"] = 1
			break
		}
	}
	return stats
}
func monteLandDelayed(c monteCard, turn int, typed bool) bool {
	if c.flags["tapped"] || member(c.cycle, "triome|surveil_land|temple|gain_land|bounce_land") {
		return turn <= 1
	}
	if c.cycle == "slowland" {
		return turn <= 2
	}
	if c.cycle == "checkland" {
		return !typed && turn <= 2
	}
	return c.flags["conditional"] && !c.flags["canUntap"] && turn <= 2
}
func monteHasColors(colors map[string]bool, required []string) bool {
	for _, c := range required {
		if !colors[c] {
			return false
		}
	}
	return true
}
func monteMana(hand []monteCard, turn int, ctx monteContext) map[string]any {
	lands, tapped, pressure, conditional, untapped, ramp, fast := 0, 0, 0, 0, 0, 0, 0
	typed := false
	colors, raw := map[string]bool{}, map[string]bool{}
	nonFilter, validFetch, deadFetch, fastland, slowland, painland, pathway, filterProblem := false, false, false, false, false, false, false, false
	filters := []monteCard{}
	add := func(set map[string]bool, list []string) {
		for _, c := range list {
			if c != "colorless" {
				set[c] = true
			}
		}
	}
	for _, c := range hand {
		if c.flags["land"] {
			lands++
			typed = typed || len(c.types) > 0
		}
	}
	for _, c := range hand {
		f := c.flags
		if f["land"] {
			delayed := monteLandDelayed(c, turn, typed)
			if delayed {
				tapped++
			}
			if f["tapped"] || f["conditional"] || member(c.cycle, "triome|surveil_land|temple|gain_land|bounce_land|slowland|checkland") {
				pressure++
			}
			if f["conditional"] {
				conditional++
			}
			if f["fetch"] {
				if f["validFetch"] {
					validFetch = true
					list := c.fetchColors
					if turn == 1 {
						list = c.fetchUntapped
					}
					add(colors, list)
					add(raw, c.fetchUntapped)
				} else {
					deadFetch = true
				}
				continue
			}
			if c.cycle == "filterland" {
				filters = append(filters, c)
				continue
			}
			if c.cycle == "pathway" {
				if c.pathway != "" && !delayed {
					colors[c.pathway], raw[c.pathway], nonFilter = true, true, true
				}
				pathway = len(c.colors) > 1 && !monteHasColors(colors, ctx.early)
				continue
			}
			if !delayed {
				add(colors, c.colors)
				add(raw, c.colors)
				nonFilter = nonFilter || len(c.colors) > 0 || f["colorless"]
				untapped++
			}
			fastland = fastland || c.cycle == "fastland" && turn <= 2 && !delayed
			slowland = slowland || c.cycle == "slowland" && turn <= 2
			painland = painland || c.cycle == "painland" && !delayed
			continue
		}
		if f["costReducer"] || f["burstMana"] {
			continue
		}
		if f["fastMana"] {
			fast++
		}
		if f["permanentRamp"] {
			ramp++
		}
		if turn >= 3 && (f["manaRock"] || f["manaDork"]) {
			add(colors, c.colors)
		}
	}
	for _, c := range filters {
		if !nonFilter {
			filterProblem = true
			continue
		}
		if !monteLandDelayed(c, turn, typed) {
			add(colors, c.colors)
		}
	}
	heavy := lands >= 2 && pressure+conditional >= max(2, (lands+1)/2)
	primary := ctx.primary == "" || colors[ctx.primary]
	allEarly := monteHasColors(colors, ctx.early)
	return map[string]any{"lands": lands, "colors": colors, "tappedLands": tapped, "hasAtLeastOneUntappedSource": untapped > 0 || len(raw) > 0, "hasCommanderColors": monteHasColors(colors, ctx.commander), "hasPrimaryColor": primary, "hasAllEarlyColors": allEarly, "tappedLandHeavy": heavy, "keepableMana": lands >= 2 && lands <= 4 && !heavy && len(raw) > 0 && primary && allEarly, "fetchlandWithValidTarget": validFetch, "fetchlandWithoutTarget": deadFetch, "fastlandEarlyAccess": fastland, "slowlandEarlyDelay": slowland, "painlandEarlyAccess": painland, "pathwayColorChoicePressure": pathway, "filterlandNeedsInput": filterProblem, "totalMana": min(lands, turn) + ramp + fast}
}
func monteKeep(s map[string]int, m map[string]any) map[string]bool {
	few, many, noEarly, heavy := s["lands"] <= 1, s["lands"] >= 5, s["earlyPlay"] < 1, s["highManaValue"] > 2
	support := s["permanentRamp"]+s["drawOrSelection"]+s["earlyInteraction"]+s["trueTutor"] > 0
	reactive := s["reactive"] > 0 && s["development"] == 0
	mana := m["hasPrimaryColor"] == true && m["hasAllEarlyColors"] == true && m["tappedLandHeavy"] != true && m["hasAtLeastOneUntappedSource"] == true
	return map[string]bool{"keepable": !few && !many && !noEarly && !heavy && support && !reactive && mana, "tooFewLands": few, "tooManyLands": many, "noEarlyPlay": noEarly, "tooTopHeavy": heavy}
}
func monteRates(counts map[string]int, runs int, suffix bool) map[string]any {
	out := map[string]any{}
	for k, n := range counts {
		if suffix {
			k += "Rate"
		}
		out[k] = math.Round(float64(n)*10000/float64(runs)) / 10000
	}
	return out
}
func montePrefix(hand []monteCard, count int) []monteCard { return hand[:min(count, len(hand))] }
func simulateDeckConsistency(cards []map[string]any, combos, options map[string]any) (map[string]any, []any) {
	runs := 10000
	if options["runs"] != nil {
		runs = max(1, bracketInt(options["runs"]))
	}
	seed := deckString(options["seed"])
	if seed == "" {
		seed = "commanderzone-consistency"
	}
	version := deckString(options["monteCarloVersion"])
	if version == "" {
		version = "monte-carlo-v3"
	}
	ctx := monteManaContext(cards, analysisMap(options["mana"]))
	library := []monteCard{}
	for _, c := range cards {
		if c["section"] == "commander" {
			continue
		}
		flag := monteFlags(c, ctx)
		for i := 0; i < analysisQuantity(c); i++ {
			library = append(library, flag)
		}
	}
	plans := [][]string{}
	for _, v := range analysisList(combos["complete"]) {
		ids := analysisStrings(analysisMap(v)["requiredOracleIds"])
		if len(ids) >= 2 && len(ids) <= 3 {
			plans = append(plans, ids)
		}
	}
	result := map[string]any{"simulationRuns": runs, "monteCarloVersion": version, "method": "monte_carlo", "scope": "opening_hand_and_card_access", "disclaimer": "This simulates hands and card access, not match win rate."}
	color := map[string]map[string]int{}
	for _, turn := range []string{"turn1", "turn2", "turn3"} {
		color[turn] = manaCounts("white blue black red green allCommanderColors")
	}
	curve := manaCounts("canCastOnCurve missingColor missingManaValue tappedOutDelay")
	if len(library) == 0 {
		result["openingHand"], result["keepRule"], result["mulligan"], result["byTurn"] = []any{}, []any{}, []any{}, map[string]any{"turn3": []any{}, "turn5": []any{}}
		result["colorAccess"] = map[string]any{"turn1": monteRates(color["turn1"], runs, false), "turn2": monteRates(color["turn2"], runs, false), "turn3": monteRates(color["turn3"], runs, false), "commanderCurve": monteRates(curve, runs, true)}
		return result, []any{}
	}
	opening := manaCounts("keepableHand zeroOrOneLand twoToFourLands fivePlusLands permanentRampInOpening fastManaInOpening burstManaInOpening earlyInteractionInOpening drawOrSelectionInOpening trueTutorInOpening earlyPlayInOpening anyComboPieceInOpening completeTwoCardComboInOpening keepableMana hasTwoLands hasThreeLands hasAtLeastOneUntappedSource hasCommanderColors hasPrimaryColor hasAllEarlyColors tappedLandHeavy fetchlandWithValidTarget fetchlandWithoutTarget fastlandEarlyAccess slowlandEarlyDelay painlandEarlyAccess pathwayColorChoicePressure filterlandNeedsInput")
	failures := manaCounts("failedByTooFewLands failedByTooManyLands failedByNoEarlyPlay failedByTooTopHeavy")
	turn3 := manaCounts("permanentRampSeen earlyInteractionSeen drawOrSelectionSeen trueTutorSeen protectionSeen winconSeen comboPieceSeen")
	turn5 := manaCounts("permanentRampSeen interactionSeen trueTutorSeen winconSeen comboPieceSeen completeTwoCardComboSeen comboPlusProtectionSeen compactWinconSeen")
	kept := [3]int{}
	mulligans := 0
	r := newMonteRandom(seed)
	inc := func(m map[string]int, k string, on bool) {
		if on {
			m[k]++
		}
	}
	order := make([]int, len(library))
	// Mulligans must leave the opening sequence intact for the later turns.
	var draws [11]monteCard
	var redraw [7]monteCard
	for i := 0; i < runs; i++ {
		seq := monteDraw(library, order, draws[:], r)
		hand := montePrefix(seq, 7)
		s := monteHand(hand, plans)
		m := monteMana(hand, 2, ctx)
		keep := monteKeep(s, m)
		inc(opening, "keepableHand", keep["keepable"])
		inc(opening, "zeroOrOneLand", s["lands"] <= 1)
		inc(opening, "twoToFourLands", s["lands"] >= 2 && s["lands"] <= 4)
		inc(opening, "fivePlusLands", s["lands"] >= 5)
		for _, k := range strings.Fields("permanentRamp fastMana burstMana earlyInteraction drawOrSelection trueTutor earlyPlay") {
			inc(opening, k+"InOpening", s[k] > 0)
		}
		for _, k := range []string{"TooFewLands", "TooManyLands", "NoEarlyPlay", "TooTopHeavy"} {
			inc(failures, "failedBy"+k, keep[strings.ToLower(k[:1])+k[1:]])
		}
		inc(opening, "anyComboPieceInOpening", s["comboPiece"] > 0)
		inc(opening, "completeTwoCardComboInOpening", s["completeTwoCardCombo"] > 0)
		inc(opening, "hasTwoLands", m["lands"] == 2)
		inc(opening, "hasThreeLands", m["lands"] == 3)
		for _, k := range strings.Fields("keepableMana hasAtLeastOneUntappedSource hasCommanderColors hasPrimaryColor hasAllEarlyColors tappedLandHeavy fetchlandWithValidTarget fetchlandWithoutTarget fastlandEarlyAccess slowlandEarlyDelay painlandEarlyAccess pathwayColorChoicePressure filterlandNeedsInput") {
			inc(opening, k, m[k] == true)
		}
		if keep["keepable"] {
			kept[0]++
		} else {
			success := false
			for attempt := 1; attempt <= 2; attempt++ {
				h := monteDraw(library, order, redraw[:], r)
				if monteKeep(monteHand(h, plans), monteMana(h, 2, ctx))["keepable"] {
					kept[attempt]++
					mulligans += attempt
					success = true
					break
				}
			}
			if !success {
				mulligans += 3
			}
		}
		s3, s5 := monteHand(montePrefix(seq, 9), plans), monteHand(seq, plans)
		for _, k := range strings.Fields("permanentRamp earlyInteraction drawOrSelection trueTutor protection wincon comboPiece") {
			inc(turn3, k+"Seen", s3[k] > 0)
		}
		for _, k := range strings.Fields("permanentRamp interaction trueTutor wincon comboPiece") {
			inc(turn5, k+"Seen", s5[k] > 0)
		}
		inc(turn5, "completeTwoCardComboSeen", s5["completeTwoCardCombo"] > 0)
		inc(turn5, "comboPlusProtectionSeen", s5["completeTwoCardCombo"] > 0 && s5["protection"] > 0)
		inc(turn5, "compactWinconSeen", s5["compactWincon"] > 0)
		for j, turn := range []string{"turn1", "turn2", "turn3"} {
			stats := monteMana(montePrefix(seq, 7+j), j+1, ctx)
			colors := stats["colors"].(map[string]bool)
			for _, c := range strings.Fields("white blue black red green") {
				inc(color[turn], c, colors[c])
			}
			inc(color[turn], "allCommanderColors", monteHasColors(colors, ctx.commander))
		}
		if ctx.hasCommander {
			turn := max(1, min(5, int(math.Ceil(ctx.commanderValue))))
			stats := monteMana(montePrefix(seq, 7+turn-1), turn, ctx)
			next := monteMana(montePrefix(seq, 7+turn), min(5, turn+1), ctx)
			required := []string{}
			for c, n := range ctx.commanderPips {
				if n > 0 {
					required = append(required, c)
				}
			}
			hasColors := monteHasColors(stats["colors"].(map[string]bool), required)
			hasMana := bracketInt(stats["totalMana"]) >= int(math.Ceil(ctx.commanderValue))
			if hasColors && hasMana {
				curve["canCastOnCurve"]++
			} else {
				inc(curve, "missingColor", !hasColors)
				inc(curve, "missingManaValue", !hasMana)
				inc(curve, "tappedOutDelay", bracketInt(stats["tappedLands"]) > 0 && monteHasColors(next["colors"].(map[string]bool), required) && bracketInt(next["totalMana"]) >= int(math.Ceil(ctx.commanderValue)))
			}
		}
	}
	result["assumptions"] = []string{"Opening hand is seven cards.", "By-turn access assumes no draw on turn 1; turn 3 sees opening hand plus 2 draws, and turn 5 sees opening hand plus 4 draws.", "Combo access checks direct pieces only for complete 2-card and 3-card combos already detected locally.", "Mulligans resample seven-card hands and do not model perfect bottom decisions.", "Shuffle and draw order use the same backend library operations as gameplay."}
	result["openingHand"] = monteRates(opening, runs, true)
	rules := monteRates(failures, runs, true)
	rules["description"] = "Keepable means 2-4 lands, at least one early play, at least one development or interaction signal, at most two cards with mana value 5+, and not only reactive cards."
	result["keepRule"] = rules
	result["mulligan"] = monteRates(map[string]int{"keepableAt7Rate": kept[0], "keepableBy6Rate": kept[0] + kept[1], "keepableBy5Rate": kept[0] + kept[1] + kept[2], "averageMulligansNeeded": mulligans}, runs, false)
	t5 := monteRates(turn5, runs, true)
	delete(t5, "compactWinconSeenRate")
	result["byTurn"] = map[string]any{"turn3": monteRates(turn3, runs, true), "turn5": t5}
	result["comboAccess"] = monteRates(map[string]int{"anyComboPieceInOpeningRate": opening["anyComboPieceInOpening"], "anyComboPieceByTurn5Rate": turn5["comboPieceSeen"], "completeTwoCardComboInOpeningRate": opening["completeTwoCardComboInOpening"], "completeTwoCardComboByTurn5Rate": turn5["completeTwoCardComboSeen"], "compactWinconSeenByTurn5Rate": turn5["compactWinconSeen"], "comboPlusProtectionSeenRate": turn5["comboPlusProtectionSeen"]}, runs, false)
	result["colorAccess"] = map[string]any{"turn1": monteRates(color["turn1"], runs, false), "turn2": monteRates(color["turn2"], runs, false), "turn3": monteRates(color["turn3"], runs, false), "commanderCurve": monteRates(curve, runs, true)}
	return result, monteIssues(result, options)
}
func monteIssues(result, options map[string]any) []any {
	issues := []any{}
	o, m, t, c, curve := analysisMap(result["openingHand"]), analysisMap(result["mulligan"]), analysisMap(analysisPath(result, "byTurn", "turn3")), analysisMap(result["comboAccess"]), analysisMap(analysisPath(result, "colorAccess", "commanderCurve"))
	add := func(v any, threshold float64, less, on bool, code, message string) {
		n := analysisFloat(v)
		if on && (less && n < threshold || !less && n > threshold) {
			issues = append(issues, map[string]any{"code": code, "severity": "warning", "message": fmt.Sprintf(message, n*100)})
		}
	}
	add(o["keepableHandRate"], .60, true, true, "low_keepable_hand_rate", "Opening hand simulation estimates a %.1f%% keepable hand rate.")
	add(o["keepableManaRate"], .60, true, true, "low_early_color_access", "Opening hand simulation estimates a %.1f%% keepable mana rate.")
	add(o["hasPrimaryColorRate"], .70, true, true, "weak_primary_color_sources", "Opening hand simulation estimates %.1f%% access to the primary color.")
	add(curve["canCastOnCurveRate"], .55, true, true, "low_commander_castability", "Commander curve simulation estimates %.1f%% on-curve castability.")
	add(m["keepableBy6Rate"], .75, true, true, "high_mulligan_pressure", "Opening hand simulation estimates only %.1f%% keepable hands by a mulligan to 6.")
	for _, rule := range []struct {
		k, code, message string
		threshold        float64
	}{{"zeroOrOneLandRate", "too_many_low_land_openers", "Opening hand simulation estimates %.1f%% zero-or-one-land hands.", .30}, {"fivePlusLandsRate", "too_many_flooded_openers", "Opening hand simulation estimates %.1f%% five-plus-land hands.", .20}, {"tappedLandHeavyRate", "mana_base_too_slow", "Opening hand simulation estimates %.1f%% tapped-land-heavy hands.", .25}, {"slowlandEarlyDelayRate", "too_many_slow_lands", "Opening hand simulation estimates %.1f%% hands delayed by slowlands.", .25}, {"fetchlandWithoutTargetRate", "fetchlands_without_targets", "Opening hand simulation estimates %.1f%% hands with dead fetchlands.", 0}, {"filterlandNeedsInputRate", "filterlands_need_input_sources", "Opening hand simulation estimates %.1f%% hands where filterlands need input sources.", .10}, {"pathwayColorChoicePressureRate", "pathways_create_color_choice_pressure", "Opening hand simulation estimates %.1f%% pathway color choice pressure.", .20}} {
		add(o[rule.k], rule.threshold, false, true, rule.code, rule.message)
	}
	add(o["earlyPlayInOpeningRate"], .55, true, true, "low_early_development", "Opening hand simulation estimates %.1f%% hands with an early play.")
	add(o["earlyInteractionInOpeningRate"], .30, true, options["wantsEarlyInteraction"] == true, "low_early_interaction", "Opening hand simulation estimates %.1f%% hands with early interaction.")
	add(t["permanentRampSeenRate"], .35, true, true, "ramp_not_seen_early", "Card access simulation estimates %.1f%% access to permanent ramp by turn 3.")
	add(c["completeTwoCardComboByTurn5Rate"], .15, true, options["comboDeckLikely"] == true, "low_combo_access", "Card access simulation estimates %.1f%% access to a complete two-card combo by turn 5.")
	return issues
}
