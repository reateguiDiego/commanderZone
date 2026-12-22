package main

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var basicColors = []string{"W", "U", "B", "R", "G", "C"}
var basicTypes = []string{"creature", "instant", "sorcery", "artifact", "enchantment", "planeswalker", "battle", "land", "other"}
var basicLabels = []string{"Creatures", "Instants", "Sorceries", "Artifacts", "Enchantments", "Planeswalkers", "Battles", "Lands", "Other"}
var manaSymbols = regexp.MustCompile(`\{([^}]+)\}`)
var manaProduced = regexp.MustCompile(`(?i)add \{([WUBRGC])\}`)
var manaAny = regexp.MustCompile(`(?i)add one mana of any color|add .* mana .* any color|mana of any type`)

func basicType(c map[string]any) string {
	tokens := strings.Fields(strings.ToLower(deckString(c["type_line"])))
	for _, t := range []string{"land", "creature", "planeswalker", "artifact", "enchantment", "battle", "instant", "sorcery"} {
		for _, v := range tokens {
			if t == v {
				return t
			}
		}
	}
	return "other"
}
func basicManaValue(c map[string]any, t string) int {
	if t == "land" {
		return 0
	}
	if v, err := strconv.ParseFloat(deckString(c["mana_value"]), 64); err == nil {
		return int(math.Floor(v))
	}
	n := 0
	for _, m := range manaSymbols.FindAllStringSubmatch(deckString(c["mana_cost"]), -1) {
		symbol := strings.ToUpper(strings.TrimSpace(m[1]))
		if v, err := strconv.Atoi(symbol); err == nil {
			n += v
		} else if symbol != "X" {
			n++
		}
	}
	return n
}
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func percent(n, d int) float64 {
	if d <= 0 {
		return 0
	}
	return round2(float64(n) * 100 / float64(d))
}
func basicCombination(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	k = min(k, n-k)
	v := 1.0
	for i := 1; i <= k; i++ {
		v *= float64(n-k+i) / float64(i)
	}
	return v
}
func basicHypergeom(n, k, d, atLeast int) float64 {
	if n <= 0 || d <= 0 || k <= 0 {
		if atLeast <= 0 {
			return 1
		}
		return 0
	}
	d = min(d, n)
	if atLeast <= 0 {
		return 1
	}
	total := 0.0
	for x := atLeast; x <= min(k, d); x++ {
		if d-x <= n-k {
			total += basicCombination(k, x) * basicCombination(n-k, d-x) / basicCombination(n, d)
		}
	}
	return round2(max(0, min(1, total)) * 100)
}
func basicProduced(c map[string]any) ([]string, bool) {
	colors := map[string]bool{}
	if list, ok := c["produced_mana"].([]any); ok {
		for _, v := range list {
			colors[strings.ToUpper(deckString(v))] = true
		}
	}
	out := []string{}
	for _, color := range basicColors {
		if colors[color] {
			out = append(out, color)
		}
	}
	if len(out) > 0 {
		return out, false
	}
	typ := strings.ToLower(deckString(c["type_line"]))
	oracle := deckString(c["oracle_text"])
	for i, t := range []string{"plains", "island", "swamp", "mountain", "forest", "wastes"} {
		if strings.Contains(typ, t) {
			colors[basicColors[i]] = true
		}
	}
	for _, m := range manaProduced.FindAllStringSubmatch(oracle, -1) {
		colors[strings.ToUpper(m[1])] = true
	}
	if manaAny.MatchString(oracle) {
		for _, c := range basicColors[:5] {
			colors[c] = true
		}
	}
	for _, c := range basicColors {
		if colors[c] {
			out = append(out, c)
		}
	}
	return out, len(out) > 0
}
func basicStats(ctx context.Context, q queryer, id string, options map[string]any) (map[string]any, error) {
	rows, err := readObjects(ctx, q, `SELECT jsonb_build_object('quantity',dc.quantity,'section',dc.section,'card',to_jsonb(c)) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1`, id)
	if err != nil {
		return nil, err
	}
	sections := map[string]map[string]any{}
	buckets := []map[string]any{}
	for i := 0; i <= 7; i++ {
		buckets = append(buckets, map[string]any{"manaValue": i, "totalCards": 0, "permanents": 0, "spells": 0, "lands": 0, "cards": []map[string]any{}})
	}
	for i, t := range basicTypes {
		sections[t] = map[string]any{"key": t, "label": basicLabels[i], "count": 0, "cards": []map[string]any{}}
	}
	req, prod := map[string]map[string]any{}, map[string]map[string]any{}
	for _, c := range basicColors {
		req[c] = map[string]any{"color": c, "symbolCount": 0, "cardsRequiringColor": 0}
		prod[c] = map[string]any{"color": c, "sourceCount": 0, "symbolCount": 0, "landSourceCount": 0, "nonLandSourceCount": 0}
	}
	inc := func(m map[string]any, k string, n int) { m[k] = m[k].(int) + n }
	total, lands, main, commander, deckSize, totalColored, totalAll, sources, totalProduced, totalMana := 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	estimated, productionEstimated := false, false
	values, nonlands := []int{}, []int{}
	identity, commanderIdentity := map[string]bool{}, map[string]bool{}
	spellCounts := [8]int{}
	for _, row := range rows {
		c := row["card"].(map[string]any)
		qty := int(row["quantity"].(float64))
		section := deckString(row["section"])
		if section == "main" {
			main += qty
		}
		if section == "commander" {
			commander += qty
		}
		if section == "main" || section == "commander" {
			if list, ok := c["color_identity"].([]any); ok {
				for _, v := range list {
					identity[deckString(v)] = true
					if section == "commander" {
						commanderIdentity[deckString(v)] = true
					}
				}
			}
		}
		if section == "commander" && options["includeCommanderInAnalysis"] != true || section == "sideboard" && options["includeSideboard"] != true || section == "maybeboard" && options["includeMaybeboard"] != true {
			continue
		}
		typ := basicType(c)
		mv := basicManaValue(c, typ)
		bucket := min(max(mv, 0), 7)
		total += qty
		totalMana += mv * qty
		if section != "commander" {
			deckSize += qty
		}
		if typ == "land" {
			lands += qty
		} else {
			spellCounts[bucket] += qty
		}
		for i := 0; i < qty; i++ {
			values = append(values, mv)
			if typ != "land" {
				nonlands = append(nonlands, mv)
			}
		}
		permanent := member(typ, "creature|artifact|enchantment|planeswalker|battle|land")
		images, _ := c["image_uris"].(map[string]any)
		prices, _ := c["prices"].(map[string]any)
		var price any
		if v, e := strconv.ParseFloat(deckString(prices["eur"]), 64); e == nil {
			price = v
		}
		card := map[string]any{"id": c["scryfall_id"], "name": c["name"], "quantity": qty, "manaValue": mv, "typeLine": deckString(c["type_line"]), "imageUrl": trimmedScalar(images["normal"]), "priceEur": price}
		sectionCard := map[string]any{}
		for k, v := range card {
			sectionCard[k] = v
		}
		sectionCard["manaCost"] = c["mana_cost"]
		card["primaryType"] = typ
		card["isPermanent"] = permanent
		card["isLand"] = typ == "land"
		inc(sections[typ], "count", qty)
		sections[typ]["cards"] = append(sections[typ]["cards"].([]map[string]any), sectionCard)
		b := buckets[bucket]
		inc(b, "totalCards", qty)
		if typ == "land" {
			inc(b, "lands", qty)
		} else if permanent {
			inc(b, "permanents", qty)
		} else {
			inc(b, "spells", qty)
		}
		b["cards"] = append(b["cards"].([]map[string]any), card)
		if typ != "land" {
			counts := map[string]int{}
			for _, m := range manaSymbols.FindAllStringSubmatch(deckString(c["mana_cost"]), -1) {
				symbol := strings.ToUpper(strings.TrimSpace(m[1]))
				totalAll += qty
				if symbol == "C" {
					counts["C"]++
				}
				if strings.Contains(symbol, "/") {
					estimated = true
				}
				for _, color := range basicColors[:5] {
					for _, part := range strings.Split(symbol, "/") {
						if part == color {
							counts[color]++
							break
						}
					}
				}
			}
			for _, color := range basicColors {
				n := counts[color] * qty
				inc(req[color], "symbolCount", n)
				if color != "C" {
					totalColored += n
					if n > 0 {
						inc(req[color], "cardsRequiringColor", qty)
					}
				}
			}
		}
		if options["manaSourcesMode"] != "landsOnly" || typ == "land" {
			colors, est := basicProduced(c)
			productionEstimated = productionEstimated || est
			if len(colors) > 0 {
				sources += qty
			}
			for _, color := range colors {
				inc(prod[color], "sourceCount", qty)
				inc(prod[color], "symbolCount", qty)
				totalProduced += qty
				if typ == "land" {
					inc(prod[color], "landSourceCount", qty)
				} else {
					inc(prod[color], "nonLandSourceCount", qty)
				}
			}
		}
	}
	sortCards := func(m map[string]any) {
		cs := m["cards"].([]map[string]any)
		sort.SliceStable(cs, func(i, j int) bool {
			a, b := cs[i], cs[j]
			if a["manaValue"] != b["manaValue"] {
				return a["manaValue"].(int) < b["manaValue"].(int)
			}
			return phpStringCompare(deckString(a["name"]), deckString(b["name"])) < 0
		})
	}
	sectionList := []any{}
	for _, t := range basicTypes {
		sortCards(sections[t])
		sectionList = append(sectionList, sections[t])
	}
	for _, b := range buckets {
		sortCards(b)
	}
	balance := []any{}
	for _, color := range basicColors {
		r, p := req[color], prod[color]
		required := 0.0
		if color != "C" {
			required = percent(r["symbolCount"].(int), totalColored)
		}
		produced := percent(p["symbolCount"].(int), totalProduced)
		r["percentageOfColoredSymbols"] = required
		r["percentageOfAllSymbols"] = percent(r["symbolCount"].(int), totalAll)
		p["percentageOfAllProduction"] = produced
		p["percentageFromLands"] = percent(p["landSourceCount"].(int), p["sourceCount"].(int))
		delta := round2(produced - required)
		status := "balanced"
		if required == 0 && produced > 0 {
			status = "unused"
		} else if delta < -8 {
			status = "underproduced"
		} else if delta > 12 {
			status = "overproduced"
		}
		balance = append(balance, map[string]any{"color": color, "requiredPercentage": required, "producedPercentage": produced, "delta": delta, "status": status})
	}
	curve := []any{}
	for i := 1; i <= 7; i++ {
		draws := 7 + i
		if options["curvePlayabilityMode"] != "draw" {
			draws--
		}
		draws = min(deckSize, draws)
		spell, mana := basicHypergeom(deckSize, spellCounts[i], draws, 1), basicHypergeom(deckSize, lands, draws, i)
		curve = append(curve, map[string]any{"manaValue": i, "cardCountAtManaValue": spellCounts[i], "probabilityOfHavingSpellByTurn": spell, "probabilityOfHavingEnoughManaByTurn": mana, "probabilityOfPlayingOnCurve": round2(spell * mana / 100)})
	}
	avg := func(v []int) float64 {
		if len(v) == 0 {
			return 0
		}
		n := 0
		for _, x := range v {
			n += x
		}
		return round2(float64(n) / float64(len(v)))
	}
	median := func(v []int) float64 {
		if len(v) == 0 {
			return 0
		}
		sort.Ints(v)
		return round2(float64(v[(len(v)-1)/2]+v[len(v)/2]) / 2)
	}
	if commander > 0 {
		identity = commanderIdentity
	}
	colors := []string{}
	for _, c := range basicColors[:5] {
		if identity[c] {
			colors = append(colors, c)
		}
	}
	summary := map[string]any{"totalCards": total, "mainboardCards": main, "commanderCards": commander, "landCount": lands, "nonLandCount": total - lands, "averageManaValueWithLands": avg(values), "averageManaValueWithoutLands": avg(nonlands), "medianManaValueWithLands": median(values), "medianManaValueWithoutLands": median(nonlands), "totalManaValue": totalMana, "colorIdentity": colors}
	for _, t := range basicTypes[:7] {
		summary[t+"Count"] = sections[t]["count"]
	}
	return map[string]any{"summary": summary, "manaCurve": map[string]any{"buckets": buckets}, "typeBreakdown": map[string]any{"sections": sectionList}, "colorRequirement": map[string]any{"totalColoredSymbols": totalColored, "totalAllSymbols": totalAll, "estimated": estimated, "symbolsByColor": req}, "manaProduction": map[string]any{"totalManaSources": sources, "totalProducedSymbols": totalProduced, "estimated": productionEstimated, "productionByColor": prod}, "colorBalance": map[string]any{"colors": balance}, "curvePlayability": map[string]any{"disclaimer": "This is an approximate probability based on hypergeometric distribution and simplified mana source assumptions.", "buckets": curve}, "sections": sectionList, "options": options}, nil
}
