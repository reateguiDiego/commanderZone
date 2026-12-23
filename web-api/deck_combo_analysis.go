package main

import (
	"context"
	"sort"
	"strings"
)

const comboDetailLimit = 20

func comboStrings(v any) []string { list := analysisStrings(v); sort.Strings(list); return list }
func comboColors(v any) map[string]bool {
	out := map[string]bool{}
	for _, color := range analysisStrings(v) {
		color = strings.ToUpper(color)
		if len(color) == 1 && strings.Contains("WUBRG", color) {
			out[color] = true
		}
	}
	return out
}
func comboDeckIdentity(cards []map[string]any) map[string]bool {
	commanders, all := map[string]bool{}, map[string]bool{}
	for _, card := range cards {
		for color := range comboColors(analysisProfile(card)["colorIdentity"]) {
			all[color] = true
			if card["section"] == "commander" {
				commanders[color] = true
			}
		}
	}
	if len(commanders) > 0 {
		return commanders
	}
	return all
}
func comboNullableInt(v any) any {
	if v == nil {
		return nil
	}
	return bracketInt(v)
}
func comboItem(row map[string]any) map[string]any {
	item := project(row, "combo_variant_id:comboVariantId external_id:externalId bracket_tag:bracketTag")
	for _, p := range []string{"required_oracle_ids:requiredOracleIds", "identity:identity", "required_card_identity:requiredCardIdentity", "features:features"} {
		k := strings.Split(p, ":")
		item[k[1]] = comboStrings(row[k[0]])
	}
	for _, p := range []string{"produces_win:producesWin", "produces_infinite_mana:producesInfiniteMana", "produces_infinite_damage:producesInfiniteDamage", "produces_infinite_tokens:producesInfiniteTokens", "produces_mill:producesMill", "produces_lock:producesLock", "requires_commander:requiresCommander", "requires_template:requiresTemplate"} {
		k := strings.Split(p, ":")
		item[k[1]] = row[k[0]] == true
	}
	for _, p := range []string{"combo_power_score:comboPowerScore", "combo_complexity_score:comboComplexityScore", "popularity:popularity"} {
		k := strings.Split(p, ":")
		item[k[1]] = comboNullableInt(row[k[0]])
	}
	item["comboSize"] = max(0, bracketInt(row["combo_size"]))
	item["lethalLoop"] = false
	for _, f := range item["features"].([]string) {
		if f == "lethal_loop" {
			item["lethalLoop"] = true
		}
	}
	item["producesWinLike"] = analysisBool(item, "producesWin", "lethalLoop", "producesInfiniteDamage", "producesInfiniteTokens", "producesMill", "producesLock")
	return item
}
func sortAnalysisCombos(items []map[string]any) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a["producesWinLike"] != b["producesWinLike"] {
			return a["producesWinLike"] == true
		}
		complexity := func(m map[string]any) int {
			if m["comboComplexityScore"] == nil {
				return 999
			}
			return bracketInt(m["comboComplexityScore"])
		}
		left := []int{bracketInt(a["comboSize"]), -bracketInt(a["comboPowerScore"]), complexity(a), -bracketInt(a["popularity"])}
		right := []int{bracketInt(b["comboSize"]), -bracketInt(b["comboPowerScore"]), complexity(b), -bracketInt(b["popularity"])}
		for k, n := range left {
			if n != right[k] {
				return n < right[k]
			}
		}
		return phpStringCompare(deckString(a["externalId"]), deckString(b["externalId"])) < 0
	})
}
func comboReference(card map[string]any) map[string]any {
	r := project(card, "deckCardId cardId scryfallId oracleId name imageUrl imageUris cardFaces quantity section")
	r["imageUris"] = phpArray(r["imageUris"])
	r["cardFaces"] = analysisList(r["cardFaces"])
	return r
}
func emptyComboReference(id string) map[string]any {
	return map[string]any{"oracleId": id, "scryfallId": nil, "name": id, "imageUrl": nil, "imageUris": []any{}, "cardFaces": []any{}}
}
func comboReferenceImages(v any, list bool) any {
	m := analysisMap(v)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		switch x := m[k].(type) {
		case map[string]any:
			if !list {
				return phpArray(x)
			}
			return []any{}
		case []any:
			if list {
				out := []any{}
				for _, f := range x {
					if _, ok := f.(map[string]any); ok {
						out = append(out, f)
					}
				}
				return out
			}
			return x
		}
	}
	return []any{}
}
func comboReferences(ctx context.Context, q queryer, ids []string, cards []map[string]any) (map[string]map[string]any, error) {
	refs := map[string]map[string]any{}
	for _, c := range cards {
		if id := deckString(c["oracleId"]); id != "" && deckString(c["name"]) != "" {
			refs[id] = comboReference(c)
		}
	}
	missing := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		if refs[id] == nil && !seen[id] {
			seen[id] = true
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return refs, nil
	}
	rows, err := readObjects(ctx, q, `WITH missing AS (SELECT unnest($1::varchar[]) oracle_id) SELECT to_jsonb(r) FROM (SELECT m.oracle_id,min(c.scryfall_id) scryfall_id,coalesce(o.name,p.name,min(c.name)) name,min(coalesce(nullif(c.image_uris::jsonb->>'normal',''),nullif(c.image_uris::jsonb->>'large',''),nullif(c.image_uris::jsonb->>'small',''),nullif(c.image_uris::jsonb->>'png',''),nullif(c.image_uris::jsonb->>'border_crop',''),nullif(c.image_uris::jsonb->>'art_crop',''))) image_url,coalesce(jsonb_object_agg(c.id,c.image_uris::jsonb) FILTER(WHERE c.id IS NOT NULL),'{}'::jsonb) image_uris_by_card,coalesce(jsonb_object_agg(c.id,c.card_faces::jsonb) FILTER(WHERE c.id IS NOT NULL),'{}'::jsonb) card_faces_by_card FROM missing m LEFT JOIN card_oracle_profile o ON o.oracle_id=m.oracle_id LEFT JOIN card_analysis_profile p ON p.oracle_id=m.oracle_id LEFT JOIN card c ON c.oracle_id=m.oracle_id GROUP BY m.oracle_id,o.name,p.name) r`, missing)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		id := deckString(row["oracle_id"])
		if id == "" || spellString(row["name"]) == nil {
			continue
		}
		refs[id] = map[string]any{"oracleId": id, "scryfallId": spellString(row["scryfall_id"]), "name": spellString(row["name"]), "imageUrl": spellString(row["image_url"]), "imageUris": comboReferenceImages(row["image_uris_by_card"], false), "cardFaces": comboReferenceImages(row["card_faces_by_card"], true)}
	}
	return refs, nil
}
func detectDeckCombos(ctx context.Context, q queryer, cards []map[string]any) (map[string]any, []map[string]any, error) {
	result := map[string]any{}
	for _, key := range strings.Fields("completeCount partialOneMissingCount partialTwoMissingCount winLikeCount infiniteManaCount infiniteDamageCount infiniteTokensCount lethalLoopCount commanderRequiredCount templateRequiredCount") {
		result[key] = 0
	}
	for _, key := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		result[key] = []any{}
	}
	ids := []string{}
	present, commanders := map[string]bool{}, map[string]bool{}
	for _, c := range cards {
		id := strings.TrimSpace(deckString(c["oracleId"]))
		if id == "" {
			continue
		}
		if !present[id] {
			present[id] = true
			ids = append(ids, id)
		}
		if c["section"] == "commander" {
			commanders[id] = true
		}
	}
	if len(ids) == 0 {
		return result, []map[string]any{}, nil
	}
	colors := comboDeckIdentity(cards)
	rows, err := readObjects(ctx, q, `SELECT to_jsonb(p)||jsonb_build_object('required_card_identity',coalesce((SELECT jsonb_agg(DISTINCT color.value) FROM jsonb_array_elements_text(p.required_oracle_ids) required(oracle_id) LEFT JOIN card_analysis_profile ap ON ap.oracle_id=required.oracle_id LEFT JOIN card_oracle_profile op ON op.oracle_id=required.oracle_id CROSS JOIN LATERAL jsonb_array_elements_text(coalesce(ap.color_identity::jsonb,op.color_identity::jsonb,(SELECT c.color_identity::jsonb FROM card c WHERE c.oracle_id=required.oracle_id AND c.color_identity IS NOT NULL LIMIT 1),'[]'::jsonb)) color(value)),'[]'::jsonb)) FROM combo_analysis_profile p WHERE jsonb_typeof(p.required_oracle_ids)='array' AND jsonb_exists_any(p.required_oracle_ids,$1::text[])`, ids)
	if err != nil {
		return nil, nil, err
	}
	groups := map[string][]map[string]any{"complete": {}, "partialOneMissing": {}, "partialTwoMissing": {}}
	for _, row := range rows {
		item := comboItem(row)
		required := item["requiredOracleIds"].([]string)
		if deckString(item["comboVariantId"]) == "" || deckString(item["externalId"]) == "" || bracketInt(item["comboSize"]) <= 0 || len(required) == 0 {
			continue
		}
		fits := true
		for _, key := range []string{"identity", "requiredCardIdentity"} {
			for _, color := range item[key].([]string) {
				color = strings.ToUpper(color)
				if len(color) == 1 && strings.Contains("WUBRG", color) && !colors[color] {
					fits = false
				}
			}
		}
		if !fits {
			continue
		}
		missing := []string{}
		hasCommander := len(commanders) == 0
		for _, id := range required {
			if !present[id] {
				missing = append(missing, id)
			}
			hasCommander = hasCommander || commanders[id]
		}
		item["missingOracleIds"] = missing
		if len(missing) == 0 {
			if hasCommander {
				groups["complete"] = append(groups["complete"], item)
			}
			continue
		}
		if item["requiresTemplate"] == true && bracketInt(item["comboSize"]) > 4 {
			continue
		}
		if len(missing) == 1 {
			groups["partialOneMissing"] = append(groups["partialOneMissing"], item)
		} else if len(missing) == 2 {
			groups["partialTwoMissing"] = append(groups["partialTwoMissing"], item)
		}
	}
	frequency := map[string]int{}
	for _, c := range groups["partialOneMissing"] {
		frequency[c["missingOracleIds"].([]string)[0]]++
	}
	referenceIDs := []string{}
	for id := range frequency {
		referenceIDs = append(referenceIDs, id)
	}
	for _, key := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		items := groups[key]
		sortAnalysisCombos(items)
		result[key+"Count"] = len(items)
		for _, c := range items[:min(comboDetailLimit, len(items))] {
			referenceIDs = append(referenceIDs, c["requiredOracleIds"].([]string)...)
		}
		groups[key] = items
	}
	refs, err := comboReferences(ctx, q, referenceIDs, cards)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range groups["complete"] {
		for _, pair := range []string{"producesWinLike:winLikeCount", "producesInfiniteMana:infiniteManaCount", "producesInfiniteDamage:infiniteDamageCount", "producesInfiniteTokens:infiniteTokensCount", "lethalLoop:lethalLoopCount", "requiresCommander:commanderRequiredCount", "requiresTemplate:templateRequiredCount"} {
			k := strings.Split(pair, ":")
			if c[k[0]] == true {
				result[k[1]] = bracketInt(result[k[1]]) + 1
			}
		}
	}
	for _, key := range []string{"complete", "partialOneMissing", "partialTwoMissing"} {
		details := []any{}
		for _, c := range groups[key][:min(comboDetailLimit, len(groups[key]))] {
			delete(c, "popularity")
			presentCards, missingCards := []any{}, []any{}
			for _, id := range c["requiredOracleIds"].([]string) {
				ref := refs[id]
				if ref == nil {
					ref = emptyComboReference(id)
				}
				if present[id] {
					presentCards = append(presentCards, ref)
				} else {
					missingCards = append(missingCards, ref)
				}
			}
			c["cards"], c["missingCards"] = presentCards, missingCards
			details = append(details, c)
		}
		result[key] = details
	}
	top := []map[string]any{}
	for id, count := range frequency {
		ref := refs[id]
		if ref == nil {
			ref = emptyComboReference(id)
		}
		item := project(ref, "oracleId name scryfallId imageUrl imageUris cardFaces")
		item["completesCombos"] = count
		top = append(top, item)
	}
	sort.Slice(top, func(i, j int) bool {
		a, b := top[i], top[j]
		if a["completesCombos"] != b["completesCombos"] {
			return bracketInt(a["completesCombos"]) > bracketInt(b["completesCombos"])
		}
		if cmp := phpStringCompare(deckString(a["name"]), deckString(b["name"])); cmp != 0 {
			return cmp < 0
		}
		return deckString(a["oracleId"]) < deckString(b["oracleId"])
	})
	return result, top[:min(comboDetailLimit, len(top))], nil
}
