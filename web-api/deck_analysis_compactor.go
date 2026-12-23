package main

import (
	"encoding/json"
	"strings"
)

// compactAdvancedAnalysis keeps the persisted representation compatible with existing clients.
func compactAdvancedAnalysis(result map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var compact map[string]any
	if err = json.Unmarshal(raw, &compact); err != nil {
		return nil, err
	}
	catalog := map[string]any{}
	addCatalog := func(ref map[string]any) {
		id, name := strings.TrimSpace(deckString(ref["oracleId"])), strings.TrimSpace(deckString(ref["name"]))
		if id == "" || name == "" {
			return
		}
		entry := map[string]any{"oracleId": id, "name": name}
		if image := strings.TrimSpace(deckString(ref["imageUrl"])); image != "" {
			entry["imageUrl"] = image
		}
		catalog[id] = entry
	}
	reference := func(value any) map[string]any {
		ref := analysisMap(value)
		id := strings.TrimSpace(deckString(ref["oracleId"]))
		if id == "" {
			return nil
		}
		deckID := strings.TrimSpace(deckString(ref["deckCardId"]))
		if deckID == "" && strings.TrimSpace(deckString(ref["cardId"])) == "" {
			addCatalog(ref)
		}
		out := map[string]any{"oracleId": id}
		if deckID != "" {
			out["deckCardId"] = deckID
		}
		if metrics := analysisStrings(ref["matchedMetrics"]); len(metrics) > 0 {
			out["matchedMetrics"] = metrics
		}
		return out
	}
	ids := func(values any) []any {
		out := []any{}
		for _, value := range analysisList(values) {
			ref := reference(value)
			if ref == nil {
				continue
			}
			id := ref["deckCardId"]
			if id == nil {
				id = ref["oracleId"]
			}
			out = append(out, id)
		}
		return out
	}
	compactGroups := func(groups map[string]any) {
		for key, cards := range groups {
			groups[key] = ids(cards)
		}
	}
	metrics := analysisMap(compact["metrics"])
	compactGroups(analysisMap(metrics["roleCards"]))
	for _, buckets := range analysisMap(metrics["qualityCards"]) {
		compactGroups(analysisMap(buckets))
	}
	compactGroups(analysisMap(analysisPath(compact, "power", "signalCards")))
	for _, value := range analysisMap(compact["health"]) {
		section := analysisMap(value)
		if section["cards"] == nil {
			continue
		}
		cards := []any{}
		for _, v := range analysisList(section["cards"]) {
			if ref := reference(v); ref != nil {
				cards = append(cards, ref)
			}
		}
		section["cards"] = cards
	}
	for _, value := range analysisList(analysisPath(compact, "summary", "archetypeExplanations")) {
		item := analysisMap(value)
		delete(item, "score")
		if item["cards"] != nil {
			item["cards"] = ids(item["cards"])
		}
	}
	for _, value := range analysisList(analysisPath(compact, "archetypes", "scores")) {
		item := analysisMap(value)
		item["reasonKey"] = item["archetype"]
		delete(item, "score")
		delete(item, "evidence")
		if item["cards"] != nil {
			item["cards"] = ids(item["cards"])
		}
	}
	for _, value := range analysisList(analysisPath(compact, "typal", "types")) {
		item := analysisMap(value)
		for _, k := range []string{"creatureCards", "supportCards"} {
			if item[k] != nil {
				item[k] = ids(item[k])
			}
		}
	}
	for _, group := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		for _, value := range analysisList(analysisPath(compact, "combos", group)) {
			item := analysisMap(value)
			for _, k := range []string{"cards", "missingCards"} {
				if item[k] != nil {
					item[k] = ids(item[k])
				}
			}
		}
	}
	completers := []any{}
	for _, value := range analysisList(compact["topComboCompleters"]) {
		item := analysisMap(value)
		addCatalog(item)
		if id := deckString(item["oracleId"]); id != "" {
			completers = append(completers, map[string]any{"oracleId": id, "completesCombos": max(0, bracketInt(item["completesCombos"]))})
		}
	}
	compact["topComboCompleters"] = completers
	fetchlands := analysisMap(analysisPath(metrics, "mana", "fetchlands"))
	if fetchlands["details"] != nil {
		details := []any{}
		for _, value := range analysisList(fetchlands["details"]) {
			item := analysisMap(value)
			ref := reference(item)
			if ref == nil {
				continue
			}
			for _, k := range strings.Fields("quantity fetchableLandTypes effectiveColors untappedEffectiveColors tappedOnlyEffectiveColors dead") {
				if v, ok := item[k]; ok {
					ref[k] = v
				}
			}
			details = append(details, ref)
		}
		fetchlands["details"] = details
	}
	for _, value := range analysisList(compact["unmatchedCards"]) {
		delete(analysisMap(value), "cardId")
	}
	compact["cardCatalog"] = catalog
	if len(catalog) == 0 {
		compact["cardCatalog"] = []any{}
	}
	return compact, nil
}
