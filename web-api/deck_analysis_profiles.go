package main

import (
	"context"
	"strings"
)

func analysisMap(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case map[string]int:
		out := map[string]any{}
		for k, n := range m {
			out[k] = n
		}
		return out
	case map[string]map[string]int:
		out := map[string]any{}
		for k, n := range m {
			out[k] = n
		}
		return out
	}
	return nil
}
func analysisList(v any) []any {
	if strings, ok := v.([]string); ok {
		out := make([]any, len(strings))
		for i, s := range strings {
			out[i] = s
		}
		return out
	}
	if maps, ok := v.([]map[string]any); ok {
		out := make([]any, len(maps))
		for i, m := range maps {
			out[i] = m
		}
		return out
	}
	l, _ := v.([]any)
	if l == nil {
		return []any{}
	}
	return l
}
func analysisStrings(v any) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, x := range analysisList(v) {
		s := strings.TrimSpace(deckString(x))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
func analysisHas(v any, keys ...string) bool {
	for _, x := range analysisStrings(v) {
		for _, key := range keys {
			if strings.EqualFold(x, key) {
				return true
			}
		}
	}
	return false
}
func analysisBool(m map[string]any, keys ...string) bool {
	for _, key := range keys {
		if m[key] == true {
			return true
		}
	}
	return false
}
func analysisPath(m map[string]any, keys ...string) any {
	var v any = m
	for _, k := range keys {
		v = analysisMap(v)[k]
	}
	return v
}
func analysisFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	return 0
}
func analysisProfile(c map[string]any) map[string]any { return analysisMap(c["analysisProfile"]) }
func analysisMana(c map[string]any) map[string]any    { return analysisMap(c["manaProfile"]) }
func analysisQuantity(c map[string]any) int           { return max(1, bracketInt(c["quantity"])) }
func analysisReference(c map[string]any) map[string]any {
	return project(c, "deckCardId cardId scryfallId oracleId name imageUrl quantity section")
}
func analysisRole(c map[string]any, roles ...string) bool {
	return analysisHas(analysisProfile(c)["roles"], roles...)
}
func analysisSubrole(c map[string]any, roles ...string) bool {
	return analysisHas(analysisProfile(c)["subroles"], roles...)
}
func analysisFlag(c map[string]any, flags ...string) bool {
	return analysisHas(analysisProfile(c)["powerFlags"], flags...)
}
func analysisLand(c map[string]any) bool {
	return analysisPath(analysisProfile(c), "types", "land") == true || analysisMana(c)["isLand"] == true
}
func analysisName(c map[string]any) string {
	return strings.ToLower(strings.TrimSpace(deckString(c["name"])))
}
func uniqueAnalysisRefs(refs []map[string]any) []map[string]any {
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, c := range refs {
		k := deckString(c["oracleId"])
		if k == "" {
			k = deckString(c["deckCardId"])
		}
		if k == "" {
			k = deckString(c["name"])
		}
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}
func resolveAnalysisCards(ctx context.Context, q queryer, id string) ([]map[string]any, []map[string]any, error) {
	rows, err := readObjects(ctx, q, `SELECT jsonb_build_object('line',to_jsonb(dc),'card',to_jsonb(c),'profile',to_jsonb(p),'mana',to_jsonb(m)) FROM deck_card dc LEFT JOIN card c ON c.id=dc.card_id LEFT JOIN card_analysis_profile p ON p.oracle_id=c.oracle_id LEFT JOIN card_mana_profile m ON m.oracle_id=c.oracle_id WHERE dc.deck_id=$1 AND dc.section IN ('main','commander') ORDER BY dc.section,c.name,dc.id`, id)
	if err != nil {
		return nil, nil, err
	}
	resolved, unmatched := []map[string]any{}, []map[string]any{}
	for _, r := range rows {
		line, c, p, m := analysisMap(r["line"]), analysisMap(r["card"]), analysisMap(r["profile"]), analysisMap(r["mana"])
		image := firstAnalysisImage(c["image_uris"])
		var imageURL any
		if image != "" {
			imageURL = image
		}
		base := map[string]any{"deckCardId": line["id"], "cardId": c["id"], "name": spellString(c["name"]), "imageUrl": imageURL, "quantity": max(1, bracketInt(line["quantity"])), "section": line["section"]}
		reason := ""
		if c == nil {
			reason = "missing_card"
		} else if spellString(c["oracle_id"]) == nil {
			reason = "missing_oracle_id"
		} else if p == nil {
			reason = "missing_analysis_profile"
		}
		if reason != "" {
			base["reason"] = reason
			unmatched = append(unmatched, base)
			continue
		}
		base["scryfallId"], base["oracleId"] = c["scryfall_id"], c["oracle_id"]
		if base["name"] == nil {
			base["name"] = "Unknown card"
		}
		base["imageUris"], base["cardFaces"] = phpArray(c["image_uris"]), analysisList(c["card_faces"])
		profile := project(p, "name mana_cost:manaCost mana_value:manaValue type_line:typeLine colors color_identity:colorIdentity produced_mana:producedMana keywords commander_legal:commanderLegal commander_banned:commanderBanned can_be_commander:canBeCommander edhrec_rank:edhrecRank is_game_changer:isGameChanger roles subroles role_scores:roleScores condition_keys:conditionKeys archetype_weights:archetypeWeights power_flags:powerFlags analysis_hash:analysisHash")
		types := map[string]any{}
		for _, t := range strings.Fields("land creature artifact enchantment instant sorcery planeswalker battle legendary") {
			types[t] = p["is_"+t] == true
		}
		profile["types"] = types
		profile["flags"] = project(p, "is_fast_mana:fastMana is_free_interaction:freeInteraction is_efficient_tutor:efficientTutor is_cedh_staple:cedhStaple")
		for _, k := range strings.Fields("colors colorIdentity producedMana keywords roles subroles conditionKeys powerFlags") {
			profile[k] = analysisList(profile[k])
		}
		for _, k := range []string{"roleScores", "archetypeWeights"} {
			profile[k] = phpArray(profile[k])
		}
		base["analysisProfile"] = profile
		var mana any = []any{}
		if m != nil {
			mana = project(m, "mana_source_category:manaSourceCategory land_cycle_type:landCycleType land_speed_profile:landSpeedProfile is_land:isLand is_basic_land:isBasicLand is_typed_land:isTypedLand basic_land_types:basicLandTypes is_colorless_utility_land:isColorlessUtilityLand is_fetchland:isFetchland is_land_tutor:isLandTutor is_land_ramp:isLandRamp is_land_search_to_hand:isLandSearchToHand is_land_search_to_battlefield:isLandSearchToBattlefield is_mana_rock:isManaRock is_mana_dork:isManaDork is_fast_mana:isFastMana is_burst_mana:isBurstMana is_ritual:isRitual is_one_shot_mana:isOneShotMana is_permanent_ramp:isPermanentRamp is_cost_reducer:isCostReducer is_color_fixing:isColorFixing is_treasure_related:isTreasureRelated produces_colorless:producesColorless produces_any_color:producesAnyColor produced_mana_colors:producedManaColors produced_mana_is_conditional:producedManaIsConditional requires_input_mana:requiresInputMana enters_tapped:entersTapped enters_tapped_conditionally:entersTappedConditionally can_enter_untapped:canEnterUntapped fetchable_land_types:fetchableLandTypes")
		}
		base["manaProfile"] = mana
		resolved = append(resolved, base)
	}
	return resolved, unmatched, nil
}
