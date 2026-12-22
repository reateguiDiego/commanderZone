package main

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var manaColorNames = map[string]string{"W": "white", "U": "blue", "B": "black", "R": "red", "G": "green", "C": "colorless"}
var manaLandTypes = map[string]string{"plains": "W", "island": "U", "swamp": "B", "mountain": "R", "forest": "G"}

func manaCounts(keys string) map[string]int {
	m := map[string]int{}
	for _, k := range strings.Fields(keys) {
		m[k] = 0
	}
	return m
}
func manaColorCounts(colorless bool) map[string]int {
	m := manaCounts("white blue black red green")
	if colorless {
		m["colorless"] = 0
	}
	return m
}
func manaNames(colors []string) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, c := range colors {
		if n := manaColorNames[strings.ToUpper(strings.TrimSpace(c))]; n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	return names
}
func manaAddColors(bucket map[string]int, colors []string, q int) {
	for _, c := range manaNames(colors) {
		if _, ok := bucket[c]; ok {
			bucket[c] += q
		}
	}
}
func manaSourceColors(p map[string]any, identity []string, landSearch bool) []string {
	colors := analysisStrings(p["produced_mana_colors"])
	if landSearch {
		for _, t := range analysisStrings(p["fetchable_land_types"]) {
			if c := manaLandTypes[strings.ToLower(t)]; c != "" {
				colors = append(colors, c)
			}
		}
	}
	if p["produces_any_color"] == true {
		colors = append(colors, identity...)
	}
	out := []string{}
	seen := map[string]bool{}
	for _, c := range colors {
		if manaColorNames[c] != "" && !seen[c] {
			out = append(out, c)
			seen[c] = true
		}
	}
	return out
}
func manaCleanLand(p map[string]any) bool {
	return p["is_land"] == true && !analysisBool(p, "enters_tapped", "enters_tapped_conditionally", "is_fetchland")
}
func manaCleanSource(p map[string]any) bool {
	if p["is_land"] != true {
		return p["requires_input_mana"] != true
	}
	return manaCleanLand(p) || member(deckString(p["land_cycle_type"]), "fastland|painland")
}
func manaAvailableTurn(p map[string]any, turn int) bool {
	if p["is_fetchland"] == true {
		return false
	}
	if p["is_land"] != true {
		return !analysisBool(p, "requires_input_mana", "is_cost_reducer")
	}
	switch p["land_cycle_type"] {
	case "triome", "surveil_land", "temple", "gain_land", "bounce_land":
		return false
	case "slowland":
		return turn >= 3
	case "fastland":
		return turn <= 2
	}
	return manaCleanSource(p) || turn >= 3 && p["can_enter_untapped"] == true
}
func manaConditional(p map[string]any) bool {
	return p["produced_mana_is_conditional"] == true && (member(deckString(p["produced_mana_condition_type"]), "requires_input_mana|requires_opponent_colors") || analysisBool(p, "requires_input_mana", "requires_opponent_mana"))
}
func manaThreshold(n, good, warning int) string {
	if n >= good {
		return "good"
	}
	if n >= warning {
		return "warning"
	}
	return "critical"
}
func manaPressure(n, warning, critical float64) string {
	if n >= critical {
		return "critical"
	}
	if n >= warning {
		return "warning"
	}
	return "good"
}
func manaPips(cost string) map[string]int {
	pips := manaColorCounts(false)
	for _, m := range manaSymbols.FindAllStringSubmatch(cost, -1) {
		for _, c := range basicColors[:5] {
			pattern := regexp.MustCompile(`(^|[^A-Z])` + c + `([^A-Z]|$)`)
			if pattern.MatchString(m[1]) {
				pips[manaColorNames[c]]++
			}
		}
	}
	return pips
}
func manaFilter(m map[string]int, allowed map[string]bool, extra ...string) {
	for _, k := range extra {
		allowed[k] = true
	}
	for k := range m {
		if !allowed[k] {
			delete(m, k)
		}
	}
}
func manaJSONMap(m map[string]int) any {
	if len(m) == 0 {
		return []any{}
	}
	return m
}
func analyzeDeckMana(ctx context.Context, q queryer, cards []map[string]any) (map[string]any, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, c := range cards {
		id := deckString(c["oracleId"])
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(p) FROM card_mana_profile p WHERE oracle_id=ANY($1::varchar[])`, ids)
	if err != nil {
		return nil, err
	}
	profiles := map[string]map[string]any{}
	for _, p := range rows {
		profiles[deckString(p["oracle_id"])] = p
	}
	return analyzeManaProfiles(cards, profiles), nil
}
func analyzeManaProfiles(cards []map[string]any, profiles map[string]map[string]any) map[string]any {
	identitySet := comboDeckIdentity(cards)
	identity := []string{}
	for c := range identitySet {
		identity = append(identity, c)
	}
	sort.Strings(identity)
	hasCommander := false
	for _, c := range cards {
		hasCommander = hasCommander || c["section"] == "commander"
	}
	allowed := map[string]bool{}
	for _, c := range identity {
		allowed[manaColorNames[c]] = true
	}
	lands := manaCounts("total basic nonBasic fetchlands typedLands utilityLands colorlessUtilityLands tappedLands conditionallyTappedLands untappedLands mdfcLands")
	cycles := manaCounts("fetchland shockland triome surveil_land fastland slowland painland checkland filterland pathway battle_land bond_land bounce_land temple gain_land utility_land colorless_utility_land mdfc_land")
	sources, untapped := manaColorCounts(true), manaColorCounts(true)
	sources["anyColor"], sources["commanderColor"] = 0, 0
	early := map[string]map[string]int{"turn1": manaColorCounts(true), "turn2": manaColorCounts(true), "turn3": manaColorCounts(true)}
	ramp := manaCounts("permanentRamp landRamp manaRocks manaDorks fastMana burstMana rituals oneShotMana treasureSources costReducers")
	fixing := manaCounts("fetchlands rainbowSources conditionalFixing landRampFixing artifactFixing creatureFixing")
	effective, untappedEffective, tappedEffective := manaColorCounts(false), manaColorCounts(false), manaColorCounts(false)
	fetchCount, dead := 0, 0
	details := []map[string]any{}
	pip, earlyPip := manaColorCounts(false), manaColorCounts(false)
	commanderCost := map[string]any{}
	castability := map[string]any{}
	landProfiles := []map[string]any{}
	for _, c := range cards {
		p := profiles[deckString(c["oracleId"])]
		if p["is_land"] == true && p["is_fetchland"] != true {
			landProfiles = append(landProfiles, p)
		}
	}
	for _, c := range cards {
		p := profiles[deckString(c["oracleId"])]
		qty := analysisQuantity(c)
		a := analysisProfile(c)
		if analysisPath(a, "types", "land") != true {
			for k, n := range manaPips(deckString(a["manaCost"])) {
				pip[k] += n * qty
				if a["manaValue"] != nil && analysisFloat(a["manaValue"]) <= 3 {
					earlyPip[k] += n * qty
				}
			}
		}
		if p == nil {
			continue
		}
		cycle := deckString(p["land_cycle_type"])
		if p["is_land"] == true {
			lands["total"] += qty
			for _, pair := range strings.Fields("basic:is_basic_land nonBasic:is_nonbasic_land fetchlands:is_fetchland typedLands:is_typed_land utilityLands:is_utility_land colorlessUtilityLands:is_colorless_utility_land tappedLands:enters_tapped conditionallyTappedLands:enters_tapped_conditionally mdfcLands:is_mdfc_land") {
				k := strings.Split(pair, ":")
				if p[k[1]] == true {
					lands[k[0]] += qty
				}
			}
			if manaCleanLand(p) {
				lands["untappedLands"] += qty
			}
			if _, ok := cycles[cycle]; ok {
				cycles[cycle] += qty
			}
		}
		for _, pair := range strings.Fields("manaRocks:is_mana_rock manaDorks:is_mana_dork fastMana:is_fast_mana burstMana:is_burst_mana rituals:is_ritual oneShotMana:is_one_shot_mana treasureSources:is_treasure_related costReducers:is_cost_reducer") {
			k := strings.Split(pair, ":")
			if p[k[1]] == true {
				ramp[k[0]] += qty
			}
		}
		if p["is_land_ramp"] == true && p["is_fetchland"] != true {
			ramp["landRamp"] += qty
		}
		if p["is_permanent_ramp"] == true && !analysisBool(p, "is_ritual", "is_burst_mana") {
			ramp["permanentRamp"] += qty
		}
		covered := map[string]bool{}
		for _, color := range manaSourceColors(p, identity, true) {
			if identitySet[color] {
				covered[color] = true
			}
		}
		multi := len(identity) >= 2 && len(covered) >= 2
		all := map[string]bool{}
		for _, color := range manaSourceColors(p, identity, false) {
			if identitySet[color] {
				all[color] = true
			}
		}
		if len(identity) > 0 && len(all) == len(identity) && !manaConditional(p) {
			fixing["rainbowSources"] += qty
		}
		if multi {
			if p["is_fetchland"] == true {
				fixing["fetchlands"] += qty
			}
			if manaConditional(p) {
				fixing["conditionalFixing"] += qty
			}
			switch p["mana_source_category"] {
			case "land_ramp":
				if p["is_fetchland"] != true {
					fixing["landRampFixing"] += qty
				}
			case "mana_rock":
				fixing["artifactFixing"] += qty
			case "mana_dork":
				fixing["creatureFixing"] += qty
			}
		}
		if p["is_fetchland"] == true {
			continue
		}
		if analysisBool(p, "is_cost_reducer", "is_ritual") {
			continue
		}
		if cycle == "filterland" {
			if analysisHas(p["produced_mana_colors"], "C") {
				sources["colorless"] += qty
			}
			continue
		}
		colors := manaSourceColors(p, identity, true)
		manaAddColors(sources, colors, qty)
		if p["produces_any_color"] == true {
			sources["anyColor"] += qty
			sources["commanderColor"] += qty
		}
		if manaCleanSource(p) {
			manaAddColors(untapped, colors, qty)
		}
		for turn := 1; turn <= 3; turn++ {
			if manaAvailableTurn(p, turn) {
				manaAddColors(early["turn"+strconv.Itoa(turn)], colors, qty)
			}
		}
	}
	if len(identity) > 0 || hasCommander {
		for k := range pip {
			if !allowed[k] {
				delete(pip, k)
				delete(earlyPip, k)
			}
		}
	}
	intensity := map[string]float64{}
	totalPips := 0
	for _, n := range pip {
		totalPips += n
	}
	for k, n := range pip {
		intensity[k] = 0
		if totalPips > 0 {
			intensity[k] = math.Round(float64(n)*1000/float64(totalPips)) / 1000
		}
	}
	for _, c := range cards {
		p := profiles[deckString(c["oracleId"])]
		if p["is_fetchland"] != true {
			continue
		}
		qty := analysisQuantity(c)
		fetchCount += qty
		types := analysisStrings(p["fetchable_land_types"])
		matches := 0
		all, fast := []string{}, []string{}
		allSet, fastSet := map[string]bool{}, map[string]bool{}
		for _, target := range landProfiles {
			valid := false
			for _, t := range types {
				for _, tt := range analysisStrings(target["basic_land_types"]) {
					if strings.EqualFold(t, tt) {
						valid = true
					}
				}
			}
			if !valid {
				continue
			}
			matches++
			for _, color := range analysisStrings(target["produced_mana_colors"]) {
				if !allSet[color] {
					allSet[color] = true
					all = append(all, color)
				}
				if (manaCleanLand(target) || member(deckString(target["land_speed_profile"]), "always_untapped|untapped_with_life_payment|untapped_early|conditional_untapped")) && !fastSet[color] {
					fastSet[color] = true
					fast = append(fast, color)
				}
			}
		}
		slow := []string{}
		for _, color := range all {
			if !fastSet[color] {
				slow = append(slow, color)
			}
		}
		if matches == 0 {
			dead += qty
		}
		manaAddColors(effective, all, qty)
		manaAddColors(untappedEffective, fast, qty)
		manaAddColors(tappedEffective, slow, qty)
		manaAddColors(sources, all, qty)
		manaAddColors(untapped, fast, qty)
		manaAddColors(early["turn1"], fast, qty)
		manaAddColors(early["turn2"], all, qty)
		manaAddColors(early["turn3"], all, qty)
		ref := project(c, "oracleId cardId scryfallId name imageUrl imageUris cardFaces quantity")
		ref["quantity"] = qty
		ref["missingImage"] = c["imageUrl"] == nil && len(analysisMap(c["imageUris"])) == 0 && len(analysisList(c["cardFaces"])) == 0
		detail := map[string]any{}
		for k, v := range ref {
			detail[k] = v
		}
		detail["fetchland"] = ref
		for i, landType := range types {
			types[i] = strings.ToUpper(landType)
		}
		detail["fetchableLandTypes"] = types
		detail["effectiveColors"], detail["untappedEffectiveColors"], detail["tappedOnlyEffectiveColors"], detail["dead"] = manaNames(all), manaNames(fast), manaNames(slow), matches == 0
		details = append(details, detail)
	}
	cycleAnalysis := map[string]any{"typedLandDensity": 0.0, "fetchSynergyScore": "unknown", "checklandSupport": "unknown", "earlyUntappedAccess": "unknown", "tappedLandPressure": "unknown", "colorlessUtilityPressure": "unknown", "pathwayColorChoicePressure": "unknown", "filterlandInputPressure": "unknown", "bounceLandTempoPressure": "unknown"}
	if lands["total"] > 0 {
		total := float64(lands["total"])
		cycleAnalysis["typedLandDensity"] = math.Round(float64(lands["typedLands"])*1000/total) / 1000
		cycleAnalysis["tappedLandPressure"] = manaPressure(float64(lands["tappedLands"]+lands["conditionallyTappedLands"])/total, .22, .34)
		cycleAnalysis["colorlessUtilityPressure"] = manaPressure(float64(lands["colorlessUtilityLands"])/total, .12, .20)
	}
	if fetchCount > 0 {
		status := "good"
		if dead >= fetchCount {
			status = "critical"
		} else if dead > 0 {
			status = "warning"
		}
		cycleAnalysis["fetchSynergyScore"] = status
	}
	if n := cycles["checkland"]; n > 0 {
		cycleAnalysis["checklandSupport"] = manaThreshold(lands["typedLands"], max(4, n*2), max(2, n))
	}
	if len(identity) > 0 {
		n := 0
		for _, c := range identity {
			n += early["turn2"][manaColorNames[c]]
		}
		cycleAnalysis["earlyUntappedAccess"] = manaThreshold(n, len(identity)*6, len(identity)*4)
	}
	if n := cycles["pathway"]; n > 0 {
		status := "good"
		if n >= 4 && len(identity) >= 3 {
			status = "warning"
		}
		cycleAnalysis["pathwayColorChoicePressure"] = status
	}
	if n := cycles["filterland"]; n > 0 {
		status := "good"
		sum := 0
		for _, v := range untapped {
			sum += v
		}
		if n >= 3 && sum < len(identity)*6 {
			status = "warning"
		}
		cycleAnalysis["filterlandInputPressure"] = status
	}
	if n := cycles["bounce_land"]; n > 0 {
		status := "good"
		if n >= 3 {
			status = "critical"
		} else if n >= 2 {
			status = "warning"
		}
		cycleAnalysis["bounceLandTempoPressure"] = status
	}
	for _, c := range cards {
		if c["section"] != "commander" {
			continue
		}
		pips := manaPips(deckString(analysisProfile(c)["manaCost"]))
		commanderCost[deckString(c["name"])] = pips
		for color, n := range pips {
			if n <= 0 {
				continue
			}
			good, warning := 18, 14
			if n == 1 {
				good, warning = 8, 5
			} else if n == 2 {
				good, warning = 14, 10
			}
			castability[color] = map[string]any{"requiredPips": n, "sourceCount": sources[color], "untappedSourceCount": untapped[color], "earlySourceCount": early["turn3"][color], "status": manaThreshold(sources[color], good, warning)}
		}
	}
	if len(identity) > 0 || hasCommander {
		for _, bucket := range []map[string]int{effective, untappedEffective, tappedEffective} {
			for k := range bucket {
				if !allowed[k] {
					delete(bucket, k)
				}
			}
		}
		for _, d := range details {
			for _, k := range []string{"effectiveColors", "untappedEffectiveColors", "tappedOnlyEffectiveColors"} {
				out := []string{}
				for _, color := range d[k].([]string) {
					if allowed[color] {
						out = append(out, color)
					}
				}
				d[k] = out
			}
		}
		for _, bucket := range []map[string]int{untapped, early["turn1"], early["turn2"], early["turn3"]} {
			for k := range bucket {
				if !allowed[k] && k != "colorless" {
					delete(bucket, k)
				}
			}
		}
		for k := range sources {
			if !allowed[k] && !member(k, "colorless|anyColor|commanderColor") {
				delete(sources, k)
			}
		}
	}
	var cost, cast, ints any = commanderCost, castability, intensity
	if len(commanderCost) == 0 {
		cost = []any{}
	}
	if len(castability) == 0 {
		cast = []any{}
	}
	if len(intensity) == 0 {
		ints = []any{}
	}
	return map[string]any{"lands": lands, "landCycles": cycles, "sources": sources, "untappedSources": untapped, "earlySources": early, "ramp": ramp, "fixing": fixing, "fetchlands": map[string]any{"count": fetchCount, "deadFetchlands": dead, "effectiveColorSources": manaJSONMap(effective), "untappedEffectiveColorSources": manaJSONMap(untappedEffective), "tappedOnlyEffectiveColorSources": manaJSONMap(tappedEffective), "details": details}, "landCycleAnalysis": cycleAnalysis, "requirements": map[string]any{"pipDemand": manaJSONMap(pip), "earlyPipDemand": manaJSONMap(earlyPip), "colorIntensity": ints, "commanderCost": cost, "commanderCastability": cast}}
}
