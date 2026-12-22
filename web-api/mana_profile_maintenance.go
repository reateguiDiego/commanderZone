package main

import "strings"

type manaLandCycle struct {
	kind, family, speed, fixing, condition string
	risks, synergies                       []string
}

var manaBasicTypes = []string{"Plains", "Island", "Swamp", "Mountain", "Forest"}

func manaNullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func manaUniqueAppend(values []string, extra ...string) []string {
	for _, value := range extra {
		if !analysisHas(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func classifyManaLand(name, typeLine, text string, land, basic, mdfc, fetch, legendary bool, fixing string) manaLandCycle {
	c := manaLandCycle{kind: "other", speed: "unknown", fixing: "unknown", risks: []string{}, synergies: []string{}}
	has := func(s string) bool { return strings.Contains(text, s) }
	tapped := maintenanceMatch(`enters? (the battlefield )?tapped\b`, text)
	if !land {
		return c
	}
	switch {
	case basic:
		c.kind, c.family, c.speed, c.fixing = "basic", "Basic land", "always_untapped", maintenancePick(name == "wastes", "colorless", "mono_color")
	case fetch:
		c.kind, c.family, c.speed, c.fixing = "fetchland", manaFetchFamilies[name], "depends_on_target", "fetch_based"
		if c.family == "" {
			c.family = "Fetchland"
		}
	case namedManaLandCycles[name].kind != "":
		c = namedManaLandCycles[name]
		c.risks = append([]string{}, c.risks...)
		c.synergies = append([]string{}, c.synergies...)
	case strings.Contains(name, "pathway //"):
		c.kind, c.speed, c.fixing = "pathway", "always_untapped", "modal_choice"
		c.risks = append(c.risks, "modal_color_choice")
	case mdfc:
		c.kind, c.fixing = "mdfc_land", fixing
		c.speed = "depends_on_target"
		if has("pay 3 life") {
			c.speed = "untapped_with_life_payment"
		} else if has("enters the battlefield tapped") {
			c.speed = "always_tapped"
		}
	case strings.Contains(typeLine, "artifact land"):
		c.kind, c.speed, c.fixing = "artifact_land", "always_untapped", fixing
		c.synergies = append(c.synergies, "enables_artifact_synergy")
	case strings.Contains(typeLine, "snow land"):
		c.kind, c.speed, c.fixing = "snow_land", "always_untapped", fixing
		c.synergies = append(c.synergies, "enables_snow_synergy")
	case strings.Contains(typeLine, "gate"):
		c.kind, c.speed, c.fixing = "gate", "always_tapped", fixing
		c.risks = append(c.risks, "always_tapped")
		c.synergies = append(c.synergies, "enables_gate_synergy")
	case strings.Contains(name, "triome") || member(name, "spara's headquarters|raffine's tower|xander's lounge|ziatora's proving ground|jetmir's garden"):
		c.kind, c.family, c.speed, c.fixing = "triome", maintenancePick(strings.Contains(name, "triome"), "Ikoria triome", "New Capenna triome"), "always_tapped", "tri_color"
		c.risks = append(c.risks, "always_tapped")
		c.synergies = append(c.synergies, "fetchable", "enables_checklands", "enables_domain")
		if has("cycling") {
			c.synergies = append(c.synergies, "cycling_upside")
		}
	case member(name, "meticulous archive|undercity sewers") || has("surveil 1"):
		c.kind, c.family, c.speed, c.fixing = "surveil_land", "Murders at Karlov Manor surveil land", "always_tapped", "dual_color"
		c.risks = append(c.risks, "always_tapped")
		c.synergies = append(c.synergies, "fetchable", "enables_checklands", "enables_domain", "surveil_upside")
	case strings.HasPrefix(name, "temple of "):
		c.kind, c.speed, c.fixing = "temple", "always_tapped", fixing
		c.risks = append(c.risks, "always_tapped")
		c.synergies = append(c.synergies, "scry_upside")
	case has("you gain 1 life") && tapped:
		c.kind, c.speed, c.fixing = "gain_land", "always_tapped", fixing
		c.risks = append(c.risks, "always_tapped")
	case has("return a land you control to its owner's hand"):
		c.kind, c.speed, c.fixing = maintenancePick(has("lair enters"), "lair", "bounce_land"), "always_tapped", fixing
		c.risks = append(c.risks, "bounce_land_tempo_loss")
	case has("cycling"):
		c.kind, c.speed, c.fixing = "cycling_land", maintenancePick(tapped, "always_tapped", "unknown"), fixing
		c.synergies = append(c.synergies, "cycling_upside")
	case strings.HasPrefix(name, "vivid "):
		c.kind, c.speed, c.fixing = "vivid_land", "always_tapped", "conditional_any_color"
		c.risks = append(c.risks, "always_tapped", "conditional_only")
	case strings.HasPrefix(name, "tainted "):
		c.kind, c.speed, c.fixing, c.condition = "tainted_land", "conditional_untapped", "conditional_dual", "requires_swamp"
		c.risks = append(c.risks, "requires_swamp")
	case has("storage counter"):
		c.kind, c.speed, c.fixing = "storage_land", "delayed", "delayed"
		c.risks = append(c.risks, "delayed")
	case has("depletion counter"):
		c.kind, c.speed, c.fixing = "depletion_land", "conditional_untapped", "temporary"
		c.risks = append(c.risks, "one_shot")
	case legendary && has("channel"):
		c.kind, c.speed, c.fixing = "channel_land", "always_untapped", fixing
		c.synergies = append(c.synergies, "spell_channel")
	case legendary:
		c.kind, c.speed, c.fixing = "legendary_land", "always_untapped", fixing
		c.risks = append(c.risks, "legendary_conflict")
	default:
		c.kind, c.speed, c.fixing = maintenancePick(fixing == "colorless", "colorless_utility_land", "utility_land"), maintenancePick(tapped, "always_tapped", "unknown"), fixing
		if fixing == "colorless" {
			c.risks = append(c.risks, "colorless_pressure")
		}
	}
	if c.condition == "" {
		c.condition = map[string]string{"shockland": "life_payment", "fastland": "early_land_count", "slowland": "late_land_count", "checkland": "requires_basic_types", "battle_land": "requires_basic_count", "bond_land": "requires_multiple_opponents", "reveal_land": "requires_reveal", "filterland": "requires_existing_source"}[c.kind]
	}
	return c
}

func manaProfile(row map[string]any) map[string]any {
	text := strings.ToLower(deckString(row["oracle_text"]))
	typeLine := strings.ToLower(deckString(row["type_line"]))
	name := deckString(row["normalized_name"])
	has := func(s string) bool { return strings.Contains(text, s) }
	match := func(s string) bool { return maintenanceMatch(s, text) }
	named := func(s string) bool { return member(name, s) }
	landFlag := row["is_land"] == true
	land := landFlag || strings.Contains(typeLine, "land")
	mdfc := strings.Contains(typeLine, "//") && strings.Contains(typeLine, "land")
	legendary := row["is_legendary"] == true
	spell := row["is_instant"] == true || row["is_sorcery"] == true
	types, fetchTypes, colors := []string{}, []string{}, []string{}
	for _, t := range manaBasicTypes {
		pattern := `\b` + strings.ToLower(t) + `\b`
		if maintenanceMatch(pattern, typeLine) {
			types = append(types, t)
		}
		if match(pattern) {
			fetchTypes = append(fetchTypes, t)
		}
	}
	if match(`search your library for (a |an |up to one |up to two |any number of )?basic land cards?`) {
		fetchTypes = append([]string{}, manaBasicTypes...)
	}
	colored := 0
	for _, c := range analysisStrings(row["produced_mana"]) {
		c = strings.ToUpper(c)
		if member(c, "W|U|B|R|G|C") && !analysisHas(colors, c) {
			colors = append(colors, c)
			if c != "C" {
				colored++
			}
		}
	}
	fixing := map[int]string{0: "unknown", 1: "mono_color", 2: "dual_color", 3: "tri_color", 4: "unknown", 5: "five_color"}[colored]
	if colored == 0 && analysisHas(colors, "C") {
		fixing = "colorless"
	}
	basic := landFlag && (strings.Contains(typeLine, "basic land") || named("plains|island|swamp|mountain|forest|wastes")) && (len(types) <= 1 || name == "wastes")
	fetch := land && (manaFetchFamilies[name] != "" || len(fetchTypes) > 0 && has("search your library") && has("onto the battlefield") && has("sacrifice"))
	search := has("search your library") && match(`search your library for (a |an |up to one |up to two |any number of )?(basic land|basic [a-z ]*land|land|plains|island|swamp|mountain|forest|desert|gate|locus|cave) cards?`)
	searchBattlefield := !fetch && search && has("onto the battlefield")
	searchHand := !fetch && search && (has("put it into your hand") || has("put that card into your hand") || has("put them into your hand"))
	tutor := !fetch && !searchBattlefield && search
	flexible := search && (match(`search your library for (a |an |up to one |up to two |any number of )?(basic land|land) cards?`) || len(fetchTypes) >= 2)
	direct := match(`(^|[.:]\s+|,\s+|;\s+)\badd(s)?\b[^.]*?(\{[wubrgc]\}|mana)`) || match(`\b(add|adds)\b[^.]*?\b(one|two|three|four|five|six|seven|eight|nine|ten|x)\b[^.]*?\bmana\b`)
	oneShot := named("black lotus|lion's eye diamond|lotus petal|turnabout|high tide|culling the weak|dark ritual|cabal ritual|seething song|rite of flame|pyretic ritual|desperate ritual|mana geyser|jeska's will") || spell && direct || match(`\bsacrifice this (artifact|creature|land): add\b`)
	reducer := !land && (match(`\bcosts?\b[^.]*\bless\b[^.]*\bto cast\b`) || named("goblin electromancer|foundry inspector|urza's incubator|cloud key|ruby medallion|jet medallion"))
	cycle := classifyManaLand(name, typeLine, text, land, basic, mdfc, fetch, legendary, fixing)
	life := has("pay 1 life") || has("pay 2 life") || has("you lose 1 life")
	sacrifice := has("sacrifice")
	input := cycle.kind == "filterland" || direct && (match(`\{[wubrgc]\}[^.]*\badd(s)?\b`) || has("filter"))
	opponent := has("opponent") && (has("could produce") || has("opponents"))
	existing := input || cycle.kind == "filterland"
	rock := !land && row["is_artifact"] == true && direct && !oneShot
	dork := !land && row["is_creature"] == true && direct && !oneShot && !has("treasure")
	ritual := oneShot && (spell || has("sacrifice this"))
	burst := oneShot || ritual
	ramp := searchBattlefield && !land
	fast := !landFlag && named("sol ring|mana crypt|mox diamond|chrome mox|mox opal|lotus petal|lion's eye diamond|black lotus")
	colorFixing := colored > 1 || !member(cycle.fixing, "mono_color|colorless|unknown") || fetch || flexible
	category := "other"
	switch {
	case fetch:
		category = "fetchland"
	case land:
		switch {
		case member(cycle.kind, "shockland|original_dual|battle_land|checkland|fastland|slowland|painland|filterland|bond_land|reveal_land|canopy_land"):
			category = "dual_land"
		case member(cycle.kind, "triome|lair"):
			category = "triome"
		case cycle.kind == "colorless_utility_land":
			category = cycle.kind
		case strings.Contains(cycle.kind, "utility"):
			category = "utility_land"
		default:
			category = "land"
		}
	case rock:
		category = "mana_rock"
	case dork:
		category = "mana_dork"
	case ritual:
		category = "ritual"
	case ramp:
		category = "land_ramp"
	case tutor:
		category = "land_tutor"
	case searchBattlefield:
		category = "ramp_search"
	case reducer:
		category = "cost_reducer"
	case has("treasure"):
		category = "treasure_creator"
	case has("additional land"):
		category = "extra_land_drop"
	case input:
		category = "mana_filter"
	}
	if life {
		cycle.risks = manaUniqueAppend(cycle.risks, "life_payment")
	}
	if opponent {
		cycle.risks = manaUniqueAppend(cycle.risks, "requires_opponent_colors")
	}
	if existing {
		cycle.risks = manaUniqueAppend(cycle.risks, "requires_existing_source")
	}
	if fetch {
		cycle.risks = manaUniqueAppend(cycle.risks, "no_mana_ability")
		cycle.synergies = manaUniqueAppend(cycle.synergies, "enables_landfall", "enables_graveyard_land_synergy")
	}
	if len(types) > 0 {
		cycle.synergies = manaUniqueAppend(cycle.synergies, "fetchable", "enables_checklands", "enables_domain")
	}
	tapped := cycle.speed == "always_tapped" || match(`enters? (the battlefield )?tapped\b`) && !has("unless") && !has("you may pay")
	conditionalTapped := strings.HasPrefix(cycle.speed, "conditional_") || member(cycle.speed, "untapped_early|untapped_late|untapped_with_life_payment")
	untapped := member(cycle.speed, "always_untapped|optional_tapped|untapped_with_life_payment|untapped_early|untapped_late|conditional_untapped")
	conditionalMana := member(cycle.kind, "checkland|filterland|battle_land|bond_land|reveal_land|slowland|fastland|tainted_land|storage_land") || has("only if") || has("spend this mana only") || has("mana of any color that a land an opponent controls could produce")
	manaCondition := map[string]string{"filterland": "requires_input_mana", "checkland": "requires_basic_types", "battle_land": "requires_basic_count", "bond_land": "requires_multiple_opponents", "reveal_land": "requires_reveal"}[cycle.kind]
	if manaCondition == "" && has("opponent") {
		manaCondition = "requires_opponent_colors"
	}
	status := "not_mana_relevant"
	if category != "other" || land || len(colors) > 0 {
		status = "classified"
	} else if match(`\badd(s)?\b.*\bmana\b`) || has("could produce") || has("costs") || has("search your library") || has("treasure") || has("additional land") {
		status = "unknown"
	}
	var delayed, timing any
	if cycle.speed == "untapped_late" {
		delayed = 3
	}
	if fetch {
		timing = maintenancePick(land, "instant_speed", "sorcery_speed")
	}
	p := project(row, "oracle_id name type_line oracle_text")
	for k, v := range map[string]any{
		"is_land": land, "is_mdfc_land": mdfc, "is_basic_land": basic, "is_nonbasic_land": land && !basic, "is_fetchland": fetch, "is_typed_land": len(types) > 0, "basic_land_types": types, "is_utility_land": land && category == "utility_land", "is_colorless_utility_land": land && category == "colorless_utility_land", "is_legendary_land": land && legendary,
		"produced_mana_colors": colors, "produces_colorless": analysisHas(colors, "C"), "produces_any_color": colored >= 5 || has("mana of any color"), "produces_commander_identity": land || len(colors) > 0, "produced_mana_is_conditional": conditionalMana, "produced_mana_condition_type": manaNullable(manaCondition),
		"requires_input_mana": input, "requires_tap": land || has("{t}"), "requires_life_payment": life, "requires_sacrifice": sacrifice, "requires_creature_type_choice": has("choose a creature type"), "requires_opponent_mana": opponent, "requires_existing_source": existing, "is_repeatable_mana": (land || rock || dork) && !oneShot, "is_one_shot_mana": oneShot,
		"enters_tapped": tapped, "enters_tapped_conditionally": conditionalTapped, "can_enter_untapped": untapped, "untapped_condition_type": manaNullable(cycle.condition), "delayed_until_turn": delayed, "usable_turn_one": !fetch && (untapped || !land) && !input, "usable_turn_two": !fetch && (untapped || !tapped),
		"mana_source_category": category, "land_cycle_type": cycle.kind, "land_cycle_family": manaNullable(cycle.family), "land_speed_profile": cycle.speed, "land_fixing_profile": cycle.fixing, "land_risk_profile": cycle.risks, "land_synergy_profile": cycle.synergies,
		"is_permanent_ramp": (rock || dork || ramp) && !burst, "is_fast_mana": fast, "is_burst_mana": burst, "is_ritual": ritual, "is_mana_rock": rock, "is_mana_dork": dork, "is_land_ramp": ramp, "is_land_search_to_hand": searchHand, "is_land_search_to_battlefield": searchBattlefield, "is_land_tutor": tutor, "is_fetchland_fixing": fetch, "is_color_fixing": colorFixing, "is_cost_reducer": reducer, "is_treasure_related": has("treasure"), "is_landfall_enabler": fetch || has("landfall"), "is_domain_support": len(types) > 0 || cycle.fixing == "fetch_based", "is_graveyard_land_synergy": fetch || has("land card from your graveyard"), "fetchable_land_types": fetchTypes,
		"can_fetch_basic": fetch && (len(fetchTypes) == len(manaBasicTypes) || has("basic land")), "can_fetch_typed_nonbasic": fetch && len(fetchTypes) > 0 && !has("basic land"), "fetch_puts_onto_battlefield": fetch && has("onto the battlefield"), "fetch_requires_sacrifice": fetch && sacrifice, "fetch_life_payment": fetch && life, "fetch_timing": timing, "fetch_enters_untapped_itself": false, "classification_status": status, "needs_manual_review": status == "unknown",
	} {
		p[k] = v
	}
	return p
}
