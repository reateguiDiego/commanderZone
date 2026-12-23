package main

import (
	"regexp"
	"strings"
)

func boardWipeProfile(row map[string]any) map[string]any {
	text := strings.ToLower(deckString(row["oracle_text"]))
	name := strings.ToLower(strings.TrimSpace(deckString(row["normalized_name"])))
	contains := func(s string) bool { return strings.Contains(text, s) }
	match := func(s string) bool { return maintenanceMatch(s, text) }
	named := func(names string) bool { return member(name, names) }
	overload := contains("overload")
	modal := contains("choose one") || contains("choose two") || contains("•")
	methods, scopes := []string{}, []string{}
	add := func(list *[]string, condition bool, value string) {
		if condition && !analysisHas(*list, value) {
			*list = append(*list, value)
		}
	}
	add(&methods, match(`\b(destroy|destroyed|destroys)\b`), "destroy")
	if match(`\b(exile|exiles|exiled)\b`) {
		add(&methods, true, maintenancePick(named("farewell|bojuka bog|rest in peace") || contains("graveyard"), "graveyard_exile", "exile"))
		add(&methods, contains("graveyard"), "exile")
	}
	add(&methods, match(`\b(each player|each opponent|target player|that player|players?) sacrifices? (all|the rest|a|an|each)\b|\bsacrifices? the rest\b|\bsacrifices? all (creatures|permanents|nonland permanents)\b`), "sacrifice")
	add(&methods, match(`\breturn (all|each|target)\b`) || contains("owner's hand"), "bounce")
	add(&methods, contains("top or bottom of their library"), "tuck")
	add(&methods, match(`\b(shuffle|shuffles) (all|each|those|them|it).+into .+ librar`), "shuffle")
	add(&methods, match(`\bdeals? (x|\d+|that much) damage\b`), "damage")
	add(&methods, match(`\bgets? -x/-x\b|\bgets? -\d+/-\d+\b`), "minus_x_minus_x")
	add(&methods, match(`\bgets? [+-]?\d+/-\d+\b`), "reduce_power_toughness")
	add(&methods, contains("phase out"), "phase_out")
	add(&methods, contains("tap all") || contains("don't untap"), "tap_freeze")
	add(&methods, contains("chooses") && contains("destroy the rest") || contains("sacrifices the rest"), "choose_and_keep")
	add(&scopes, contains("nonland permanent"), "nonland_permanents")
	add(&scopes, contains("all permanents") || match(`\b(destroy|exile|return|sacrifice|sacrifices) each permanent\b`), "all_permanents")
	add(&scopes, contains("colored permanent") || contains("one or more colors"), "colored_permanents")
	add(&scopes, match(`\b(all|each|target|attacking|blocking|tapped) creatures?\b|\b(destroy|exile|return|sacrifice|sacrifices).{0,80}\bcreatures\b`) || contains("creatures you") || contains("creatures with") || contains("creatures without") || contains("creature cards") || contains("creature type") || contains("artifact, creature, and enchantment") || contains("dragon creatures"), "creatures")
	for _, kind := range []string{"artifact", "enchantment"} {
		add(&scopes, match(`\b(all|each|target) `+kind+`s?\b`) || contains("artifacts and enchantments") || contains("artifact, creature, and enchantment"), kind+"s")
	}
	for _, entry := range [][2]string{{"planeswalker", "planeswalkers"}, {"battle", "battles"}, {"graveyard", "graveyards"}, {"token", "tokens"}, {"attacking creature", "attacking_creatures"}, {"tapped creature", "tapped_creatures"}, {"creatures with flying", "flying_creatures"}} {
		add(&scopes, contains(entry[0]), entry[1])
	}
	add(&scopes, contains("creatures without flying") || contains("nonflying"), "nonflying_creatures")
	add(&scopes, contains("creature type") || contains("dragon creatures"), "chosen_creature_type")
	add(&scopes, contains("mana value") || contains("mana cost"), "selected_mana_value")
	add(&scopes, contains("power "), "selected_power")
	add(&scopes, contains("toughness "), "selected_toughness")
	add(&scopes, contains("you don't control") || contains("opponents control") || contains("each opponent"), "opponents_only")
	add(&scopes, contains("each opponent"), "each_opponent")
	add(&scopes, contains("each player"), "all_players")
	add(&scopes, contains("you choose") || contains("your choice"), "controller_choice")
	add(&scopes, contains("each player chooses"), "each_player_choice")
	m := func(keys ...string) bool { return analysisHas(methods, keys...) }
	s := func(keys ...string) bool { return analysisHas(scopes, keys...) }
	target := match(`\btarget\b`)
	mass := named("wrath of god|damnation|day of judgment|supreme verdict|vanquish the horde|farewell|austere command|toxic deluge|blasphemous act|living death|all is dust|the meathook massacre|in garruk's wake|ruinous ultimatum|kindred dominance|hour of revelation|nevinyrral's disk|bane of progress|cleansing nova|merciless eviction|cyclonic rift|evacuation|aetherize|aetherspouts|winds of abandon|damn|vandalblast|mizzium mortars|crux of fate|plague wind|tragic arrogance|single combat|divine reckoning|oblivion stone|pernicious deed|settle the wreckage|final judgment|sunfall|black sun's zenith|chain reaction|starstorm|whelming wave|engineered explosives") || overload && target && s("creatures", "artifacts", "nonland_permanents") || match(`\b(destroy|exile) all (creatures|artifacts|enchantments|nonland permanents|permanents)\b|\b(destroy|exile) each (creature|artifact|enchantment|nonland permanent|permanent)\b|\breturn (all|each) (creatures|nonland permanents|permanents)\b|\breturn (all|each) attacking creatures?\b|\bdeals? (x|\d+|that much) damage to each creature\b|\beach creature gets? -x/-x\b|\beach player sacrifices all\b|\b(destroy|sacrifice|sacrifices) the rest\b`) || contains("destroy each nonland permanent without a fate counter") || contains("destroy each artifact, creature, and enchantment with mana value")
	instant, sorcery := row["is_instant"] == true, row["is_sorcery"] == true
	activated := !instant && !sorcery && contains(":") && mass
	combat := s("attacking_creatures") || contains("for each attacking creature")
	selected := s("selected_mana_value", "selected_power", "selected_toughness")
	pseudo := combat || selected
	creature := s("creatures", "attacking_creatures", "tapped_creatures", "flying_creatures", "nonflying_creatures", "chosen_creature_type")
	noncreature := s("artifacts", "enchantments", "planeswalkers", "battles", "graveyards")
	permanent := s("nonland_permanents", "all_permanents", "colored_permanents")
	spot := overload && target && mass
	kind := "other"
	if mass {
		switch {
		case combat:
			kind = "combat_only_wipe"
		case contains("whenever") && contains("deals combat damage") && s("creatures"):
			kind = "conditional_wipe"
		case activated:
			kind = "repeatable_wipe"
		case modal:
			kind = "modal_wipe"
		case selected:
			kind = "conditional_wipe"
		case pseudo:
			kind = "pseudo_wipe"
		case m("tuck", "shuffle"):
			kind = "tuck_wipe"
		case m("bounce"):
			kind = "bounce_wipe"
		case m("sacrifice"):
			kind = "sacrifice_wipe"
		case m("minus_x_minus_x"):
			kind = "minus_x_minus_x_wipe"
		case m("damage"):
			kind = "damage_wipe"
		case m("exile") && s("creatures"):
			kind = "exile_creature_wipe"
		case s("all_permanents"):
			kind = "destroy_all_permanents"
		case s("nonland_permanents"):
			kind = "nonland_permanent_wipe"
		case s("graveyards") && !s("creatures", "artifacts", "enchantments", "nonland_permanents"):
			kind = "graveyard_wipe"
		case s("artifacts") && s("enchantments") && !s("creatures"):
			kind = "artifact_enchantment_wipe"
		case s("artifacts") && !s("creatures"):
			kind = "artifact_wipe"
		case s("enchantments") && !s("creatures"):
			kind = "enchantment_wipe"
		case s("chosen_creature_type"):
			kind = "conditional_wipe"
		case m("destroy") && s("creatures"):
			kind = "hard_creature_wipe"
		}
	}
	symmetry := "symmetrical"
	switch {
	case s("each_player_choice"):
		symmetry = "each_player_chooses"
	case s("controller_choice"):
		symmetry = "controller_choice"
	case s("chosen_creature_type"):
		symmetry = "creature_type_asymmetry"
	case contains("opponents control"):
		symmetry = "opponents_only"
	case contains("you don't control"):
		symmetry = "one_sided"
	case contains("for each player"):
		symmetry = "semi_asymmetrical"
	case contains("choose") || contains("except"):
		symmetry = "asymmetrical"
	}
	oneSided := member(symmetry, "one_sided|opponents_only")
	var choices, alt, altCost, reductionCondition any
	switch {
	case contains("choose one or more"):
		choices = strings.Count(text, "•")
	case contains("choose two"):
		choices = 2
	case contains("choose one"):
		choices = 1
	}
	if overload {
		alt = "overload"
		if result := regexp.MustCompile(`overload ([^(]+)\(`).FindStringSubmatch(text); len(result) > 1 {
			altCost = strings.TrimSpace(result[1])
		}
	}
	reduction := named("vanquish the horde|blasphemous act") || contains("costs {1} less") || contains("costs 1 less")
	if reduction {
		reductionCondition = maintenancePick(contains("for each creature"), "for_each_creature", "board_state")
	}
	cost := row["mana_value"]
	if name == "blasphemous act" {
		cost = 1
	}
	if name == "vanquish the horde" {
		cost = 2
	}
	x := contains("{x}") || match(`\bx\b`) && contains("-x/-x")
	base, massMode := "none", "other"
	if spot {
		switch {
		case m("bounce"):
			base = "bounce"
		case m("damage"):
			base = "damage"
		case s("creatures", "artifacts", "enchantments", "nonland_permanents"):
			base = "spot_removal"
		}
	}
	switch {
	case kind == "bounce_wipe" || m("bounce"):
		massMode = "mass_bounce"
	case kind == "damage_wipe" || m("damage"):
		massMode = "damage_wipe"
	case s("artifacts") && !s("creatures"):
		massMode = "artifact_wipe"
	case strings.HasSuffix(kind, "_wipe") || strings.Contains(kind, "permanent"):
		massMode = "board_wipe"
	}
	compensation := "none"
	switch {
	case contains("searches their library for a basic land") || contains("onto the battlefield tapped"):
		compensation = "ramps_opponents"
	case contains("draw") && (contains("opponent") || contains("player")):
		compensation = "gives_cards"
	case contains("create") && contains("token"):
		compensation = "gives_tokens"
	case contains("return all creature cards") || contains("from their graveyard"):
		compensation = "symmetrical_rebuild"
	}
	mv := bracketInt(row["mana_value"])
	band := "playable"
	switch {
	case named("cyclonic rift|farewell|toxic deluge"):
		band = "premium"
	case oneSided || row["mana_value"] != nil && mv <= 4:
		band = "strong"
	case member(kind, "combat_only_wipe|artifact_wipe|enchantment_wipe|graveyard_wipe"):
		band = "narrow"
	case row["mana_value"] != nil && mv >= 7:
		band = "risky"
	case kind == "other":
		band = "unknown"
	}
	indestructible := m("exile", "graveyard_exile", "sacrifice", "minus_x_minus_x", "bounce", "tuck", "shuffle")
	bypass := mass && (!target || match(`\b(all|each|rest)\b`) || spot)
	p := project(row, "oracle_id name type_line oracle_text mana_value colors color_identity")
	p["colors"] = analysisList(p["colors"])
	p["color_identity"] = analysisList(p["color_identity"])
	for k, v := range map[string]any{
		"is_board_wipe": mass, "is_creature_wipe": creature, "is_noncreature_wipe": noncreature, "is_permanent_wipe": permanent, "is_pseudo_wipe": pseudo, "is_mass_removal": mass, "is_spot_removal_with_mass_mode": spot, "board_wipe_type": kind, "wipe_method": methods, "wipe_scope": scopes, "symmetry_profile": symmetry,
		"is_instant_speed": instant, "is_sorcery_speed": sorcery, "is_permanent_activated": activated, "is_triggered_wipe": !instant && !sorcery && (contains("when ") || contains("whenever ")) && mass, "is_repeatable": activated && !contains("sacrifice this"), "is_delayed": activated || contains("at the beginning of the next") || contains("fate counter"),
		"printed_mana_value": row["mana_value"], "effective_cost_min": cost, "has_cost_reduction": reduction, "cost_reduction_condition": reductionCondition, "is_scalable": x || named("toxic deluge|vanquish the horde|blasphemous act|chain reaction") || contains("for each") || contains("costs {1} less"), "x_spell": x, "has_modes": modal, "modal_choices_count": choices, "has_alternative_mass_mode": spot, "alternative_cost_type": alt, "alternative_mass_cost": altCost, "base_mode_type": base, "mass_mode_type": massMode,
		"answers_indestructible": indestructible, "answers_regeneration": indestructible || contains("can't be regenerated"), "gets_around_hexproof_shroud": bypass, "gets_around_ward": bypass, "exiles_graveyards": m("graveyard_exile") || s("graveyards"), "prevents_rebuild": m("graveyard_exile") || compensation == "none" && m("exile"), "prevents_graveyard_recursion": m("graveyard_exile") || m("exile") && creature, "leaves_own_board": oneSided, "protects_own_board": oneSided,
		"can_be_built_around": symmetry != "symmetrical" || s("chosen_creature_type") || m("graveyard_exile") || contains("from their graveyard"), "harms_own_board": mass && !oneSided, "rebuild_advantage": oneSided || symmetry == "controller_choice" || compensation == "symmetrical_rebuild" || contains("return all creature cards"), "opponent_compensation": compensation, "commander_playability_band": band, "high_power_viable": named("cyclonic rift|toxic deluge|farewell|fire covenant|damn|winds of abandon") || row["mana_value"] != nil && mv <= 4 && !member(kind, "combat_only_wipe|graveyard_wipe"), "cedh_viable": named("cyclonic rift|toxic deluge|fire covenant"), "token_deck_risk": creature && !oneSided, "creature_deck_risk": creature && !oneSided, "artifact_deck_risk": s("artifacts") && !oneSided, "enchantment_deck_risk": s("enchantments") && !oneSided, "graveyard_deck_risk": s("graveyards"), "needs_manual_review": !mass && match(`\b(all|each|the rest)\b`) && match(`\b(destroy|exile|return|sacrifice|damage|gets? -|phase out|tap)\b`) && match(`\b(creatures?|artifacts?|enchantments?|permanents?|planeswalkers?|graveyards?|tokens?)\b`),
	} {
		p[k] = v
	}
	return p
}
