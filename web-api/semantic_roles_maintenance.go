package main

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

type semanticRole struct {
	role, subrole, source string
	confidence            float64
}

var semanticTagRoles = map[string][]string{
	"ramp": {"ramp"}, "mana-rock": {"ramp"}, "mana-dork": {"ramp"}, "ritual": {"burst_mana", "ritual"}, "cost-reduction": {"cost_reducer"}, "cost-reducer": {"cost_reducer"}, "card-draw": {"draw"}, "draw": {"draw"}, "card-advantage": {"draw"}, "card-selection": {"card_selection"}, "looting": {"card_selection"}, "loot": {"card_selection"}, "rummage": {"card_selection"}, "tutor": {"tutor"}, "removal": {"spot_removal"}, "creature-removal": {"creature_removal", "spot_removal"}, "artifact-removal": {"artifact_removal", "spot_removal"}, "enchantment-removal": {"enchantment_removal", "spot_removal"}, "board-wipe": {"board_wipe"}, "counterspell": {"counterspell"}, "protection": {"protection"}, "graveyard-hate": {"graveyard_hate"}, "recursion": {"recursion"}, "reanimation": {"reanimation"}, "reanimate": {"reanimation"}, "token-maker": {"token_maker"}, "sacrifice-outlet": {"sacrifice_outlet"}, "aristocrats": {"payoff"}, "stax": {"stax"}, "tax": {"tax"}, "extra-turn": {"extra_turn"}, "extra-combat": {"extra_combat"}, "win-condition": {"wincon"}, "combo-piece": {"combo_piece"},
}

func semanticRoles(row map[string]any) map[string]semanticRole {
	roles := map[string]semanticRole{}
	add := func(role, sub string, confidence float64, source string) {
		key := role + "|" + sub
		if old, ok := roles[key]; ok && old.source == "scryfall_tag" && old.confidence >= confidence {
			return
		}
		roles[key] = semanticRole{role, sub, source, confidence}
	}
	rule := func(role, sub string, confidence float64) { add(role, sub, confidence, "rule") }
	remove := func(names ...string) {
		for key, r := range roles {
			if analysisHas(names, r.role) {
				delete(roles, key)
			}
		}
	}
	hasRole := func(name string) bool {
		for _, r := range roles {
			if r.role == name {
				return true
			}
		}
		return false
	}
	text := strings.ToLower(deckString(row["oracle_text"]))
	name := deckString(row["normalized_name"])
	has := func(s string) bool { return strings.Contains(text, s) }
	anyText := func(values ...string) bool {
		for _, v := range values {
			if has(v) {
				return true
			}
		}
		return false
	}
	match := func(pattern string) bool { return maintenanceMatch(pattern, text) }
	named := func(names string) bool { return member(name, names) }
	land := row["is_land"] == true
	spell := row["is_instant"] == true || row["is_sorcery"] == true
	creature := row["is_creature"] == true
	produced := analysisList(row["produced_mana"])
	oneShot := named("black lotus|lion's eye diamond|lotus petal|turnabout|high tide|culling the weak|dark ritual|cabal ritual|seething song|rite of flame|pyretic ritual|desperate ritual|mana geyser|jeska's will") || match(`\bsacrifice this (artifact|creature|land): add\b|\bdiscard your hand, sacrifice this artifact: add\b`) || has("untap all lands") || match(`\buntap all tapped permanents\b.*\bland\b`) || spell && (len(produced) > 0 || match(`\badd(s)?\b.*\bmana\b|\badd\b.*\{[wubrgc]\}`))
	fixes := len(produced) > 1 || anyText("mana of any color", "add one mana of any")
	searchLand := match(`search your library for (a|an|up to one|up to two|any number of)? ?(basic land|basic [a-z ]*land|land|plains|island|swamp|mountain|forest|desert|gate|locus|cave) cards?|search your library for (a|an|up to one|up to two)? ?[a-z ]*(plains|island|swamp|mountain|forest) cards?`)
	fetch := land && (manaFetchFamilies[name] != "" || has("search your library") && searchLand && has("onto the battlefield") && has("sacrifice"))
	compact := named("demonic consultation|tainted pact|doomsday")
	tutor := ""
	switch {
	case compact:
		tutor = "true_tutor"
	case fetch || land && has("search your library"):
	case match(`\b(search|look through) target opponents?'?s? library\b`) || anyText("search target opponent's library", "search an opponent's library"):
		tutor = "opponent_tutor"
	case match(`\btarget opponents? searches? (their|his or her) library\b`):
	case named("demonic tutor|vampiric tutor|imperial seal|gamble|diabolic intent|grim tutor|personal tutor"):
		tutor = "true_tutor"
	case named("enlightened tutor|mystical tutor|worldly tutor|stoneforge mystic|fabricate|spellseeker|recruiter of the guard|eladamri's call"):
		tutor = "typed_tutor"
	case named("crop rotation|sylvan scrying|expedition map|elvish reclaimer|knight of the reliquary|weathered wayfarer|tolaria west"):
		tutor = "land_tutor"
	case named("rampant growth|cultivate|kodama's reach|farseek|nature's lore|three visits|cleansing wildfire|explosive vegetation|skyshroud claim"):
		tutor = "ramp_search"
	case named("bribery|acquire|praetor's grasp"):
		tutor = "opponent_tutor"
	case has("transmute"):
		tutor = "typed_tutor"
	case !has("search your library"):
	case searchLand:
		tutor = maintenancePick(match(`\bput (it|that card|them|one) onto the battlefield\b`) || has("onto the battlefield tapped"), "ramp_search", "land_tutor")
	case match(`search your library for (a|an|up to one|any number of)? ?(artifact|creature|enchantment|instant|sorcery|equipment|aura|legendary|planeswalker|battle) cards?`):
		tutor = "typed_tutor"
	default:
		tutor = "true_tutor"
	}
	for _, tag := range analysisStrings(row["tags"]) {
		for _, role := range semanticTagRoles[tag] {
			if role == "ramp" && oneShot {
				rule("burst_mana", "", .85)
				rule("ritual", "", .85)
			} else {
				add(role, "", 1, "scryfall_tag")
			}
		}
		if tag == "mana-rock" && fixes {
			add("mana_fixing", "", .9, "scryfall_tag")
		}
	}
	if land {
		rule("land", "", 1)
		if fetch {
			rule("enabler", "fetchland", .82)
			rule("mana_fixing", "fetchland", .72)
		}
	}
	if len(produced) > 0 && !land && !oneShot {
		rule("ramp", "", .75)
		if fixes {
			rule("mana_fixing", "", .75)
		}
	}
	if oneShot {
		rule("burst_mana", "", .85)
		rule("ritual", "", .85)
	}
	if spell && has("counter target") {
		rule("counterspell", "", .8)
	}
	if match(`\b(destroy|exile) target creature\b`) && !anyText("target creature you control", "target creature you own") {
		rule("creature_removal", "", .8)
		rule("spot_removal", "", .8)
	}
	wipe := analysisMap(row["wipe"])
	if wipe == nil {
		wipe = boardWipeProfile(row)
	}
	wipeType := deckString(wipe["board_wipe_type"])
	wipeKind := ""
	if wipe["is_board_wipe"] == true {
		c, p, n := wipe["is_creature_wipe"] == true, wipe["is_permanent_wipe"] == true, wipe["is_noncreature_wipe"] == true
		scopes := wipe["wipe_scope"]
		if (c || p) && !member(wipeType, "bounce_wipe|tuck_wipe|combat_only_wipe|pseudo_wipe|conditional_wipe") {
			rule("board_wipe", "", .82)
			if wipeType == "hard_creature_wipe" {
				rule("hard_board_wipe", "", .82)
			}
		}
		if wipeType == "bounce_wipe" {
			rule("mass_bounce", "", .74)
			rule("enabler", "mass_bounce", .7)
		}
		if wipe["is_pseudo_wipe"] == true || wipeType == "combat_only_wipe" {
			rule("pseudo_wipe", "", .72)
			rule("enabler", "pseudo_wipe", .7)
		}
		if member(wipeType, "conditional_wipe|modal_wipe") || analysisHas(scopes, "chosen_creature_type", "selected_mana_value", "selected_power", "selected_toughness", "controller_choice", "each_player_choice") {
			rule("conditional_wipe", "", .72)
			rule("enabler", "conditional_wipe", .7)
		}
		for _, pair := range [][2]string{{"artifacts", "artifact_wipe"}, {"enchantments", "enchantment_wipe"}, {"graveyards", "graveyard_wipe"}} {
			if analysisHas(scopes, pair[0]) {
				rule(pair[1], "", .78)
			}
		}
		if member(deckString(wipe["symmetry_profile"]), "one_sided|opponents_only|asymmetrical|controller_choice|creature_type_asymmetry") {
			rule("asymmetric_wipe", "", .74)
		}
		if wipe["has_modes"] == true {
			rule("modal_wipe", "", .76)
		}
		if wipe["has_alternative_mass_mode"] == true {
			rule("overloaded_wipe", "", .76)
		}
		if wipe["answers_indestructible"] == true {
			rule("answers_indestructible", "", .72)
		}
		if !c && n && !p {
			remove("board_wipe", "hard_board_wipe")
		}
		switch {
		case wipeType == "combat_only_wipe" || wipe["is_pseudo_wipe"] == true:
			wipeKind = "pseudo_wipe"
		case wipeType == "bounce_wipe" || analysisHas(wipe["wipe_method"], "bounce"):
			wipeKind = "mass_bounce"
		case wipeType == "conditional_wipe":
			wipeKind = "conditional_wipe"
		case c || p:
			wipeKind = "board_wipe"
		}
	}
	token := match(`\b(create|creates|created)\b.*\btokens?\b`) || has("populate") || named("bitterblossom|ophiomancer|krenko, mob boss|avenger of zendikar|scute swarm|chatterfang, squirrel general")
	if token {
		rule("token_maker", "", .8)
	}
	oneSac := named("altar's reap|village rites|corrupted conviction|bone splinters|bone shards|burnt offering|culling the weak") || has("as an additional cost to cast this spell, sacrifice") || match(`\bto cast this spell, sacrifice\b`) || spell && match(`\bsacrifice (a|another|an) (creature|artifact|permanent|token)\b`)
	front := strings.TrimSpace(strings.SplitN(strings.ToLower(deckString(row["name"])), "//", 2)[0])
	selfSac := named("abzan banner|aether spellbomb|armillary sphere|alseid of life's bounty|wayfarer's bauble|nihil spellbomb|tormod's crypt|lotus petal|lion's eye diamond|black lotus") || match(`\bsacrifice this (artifact|creature|enchantment|land):`) || front != "" && match(`\bsacrifice `+regexp.QuoteMeta(front)+":")
	if !oneSac && !selfSac && (match(`(^|[,{]\s*|\bpay [^.:]+,\s*)sacrifice (a|another|an|one or more|any number of) (creature|artifact|permanent|token|creatures|artifacts|permanents)([^.:]*)?:`) || named("goblin bombardment|viscera seer|carrion feeder|yawgmoth, thran physician|ashnod's altar|phyrexian altar|altar of dementia")) {
		rule("sacrifice_outlet", "", .8)
	}
	conditions := map[string]bool{}
	for _, c := range semanticConditions(row) {
		conditions[c.key] = true
	}
	if conditions["requires_sacrifice_outlets"] {
		rule("payoff", "", .8)
		rule("payoff", "aristocrats_payoff", .78)
	}
	if (anyText("whenever you sacrifice", "whenever a player sacrifices") || has("whenever one or more") && has("sacrific")) && (anyText("put a +1/+1 counter", "loses", "deals", "draw", "create", "add ") || match(`\bgets? \+[0-9x]+/\+[0-9x]+|\byou gain \d+ life\b`)) {
		rule("payoff", "", .72)
		rule("payoff", "sacrifice_payoff", .72)
	}
	if anyText("costs less to cast", "cost less to cast", "spells you cast cost", "creature spells you cast cost", "artifact spells you cast cost", "instant and sorcery spells you cast cost", "activated abilities") && match(`costs?\b[^.]*\bless`) || named("goblin electromancer|baral, chief of compliance|etherium sculptor|foundry inspector|herald's horn|urza's incubator|cloud key|semblance anvil|jhoira's familiar|enthusiastic mechanaut|mizzix of the izmagnus") {
		rule("cost_reducer", "", .8)
	}
	if !compact && (match(`\b(draw|draws|drew|drawn)\b`) || has("put that card into your hand") && has("look at the top")) {
		rule(maintenancePick(match(`\b(draw|draws) (a|one) card\b`), "card_selection", "draw"), "", .7)
	}
	if member(tutor, "true_tutor|typed_tutor") {
		rule("tutor", "", .8)
	}
	if conditions["requires_discard_outlets"] {
		rule("reanimation", "", .85)
	} else if anyText("from your graveyard to your hand", "from a graveyard to its owner's hand", "return target creature card from your graveyard") {
		rule("recursion", "", .8)
	}
	if match(`\b(target player|target opponent|each opponent|each player) discards?\b`) {
		rule("discard", "", .7)
	}
	if match(`\bwhenever (an|one or more) opponents? discards?\b`) {
		rule("payoff", "", .7)
		rule("payoff", "discard_payoff", .7)
	}
	if anyText("discard a card", "surveil", "mill yourself") || has("put the top") && has("into your graveyard") {
		rule("enabler", "", .7)
	}
	if anyText("exile target card from a graveyard", "cards in graveyards can't", "graveyards can't") || has("exile all cards from") && has("graveyard") || named("rest in peace|grafdigger's cage|leyline of the void|dauthi voidwalker") {
		rule("graveyard_hate", "", .75)
	}
	if anyText("costs {1} more to cast", "cost {1} more to cast", "cost less than three mana to cast costs three mana", "attacks you or a planeswalker you control, pay", "unless its controller pays") || named("thalia, guardian of thraben|grand arbiter augustin iv|sphere of resistance|thorn of amethyst|trinisphere|vryn wingmare|damping sphere") {
		rule("tax", "", .75)
	}
	stax := anyText("players can't cast spells from anywhere other than their hands", "opponents can't cast spells from anywhere other than their hands", "each player can't cast more than one spell each turn", "can't cast more than one noncreature spell each turn", "can't cast additional nonartifact spells", "each player can cast no more than one spell each turn", "activated abilities of artifacts can't be activated", "activated abilities of creatures can't be activated", "activated abilities of creatures your opponents control can't be activated", "can't draw more than one card", "if an opponent would search", "nonbasic lands are mountains", "nonbasic lands don't untap", "players can't untap more than one") || has("creatures entering") && has("don't cause abilities to trigger") || named("drannith magistrate|rule of law|archon of emeria|eidolon of rhetoric|deafening silence|ethersworn canonist|winter orb|static orb|tangle wire|smokestack|stasis|back to basics|blood moon|magus of the moon|collector ouphe|linvala, keeper of silence|null rod|stony silence|cursed totem|aven mindcensor|opposition agent|hushbringer|hushwing gryff|tocatli honor guard|containment priest|grafdigger's cage|rest in peace|leyline of the void|dauthi voidwalker|notion thief|narset, parter of veils|spirit of the labyrinth|stranglehold|root maze|blind obedience|lavinia, azorius renegade|gaddock teeg|torpor orb")
	if stax {
		rule("stax", "", .75)
		for sub, yes := range map[string]bool{"hatebear": creature, "artifact_hate": anyText("activated abilities of artifacts can't be activated", "artifacts can't"), "draw_hate": has("can't draw more than one card"), "search_hate": has("search") && anyText("library", "libraries"), "etb_hate": has("entering") && has("don't cause abilities to trigger")} {
			if yes {
				rule("stax", sub, .72)
			}
		}
	}
	if anyText("gain life", "gains life") || match(`\byou gain \d+ life\b`) {
		rule("lifegain", "", .65)
	}
	if anyText("hexproof", "indestructible", "phase out", "phases out", "regenerate", "protection from", "return it to the battlefield", "choose new targets", "spells your opponents cast", "can't cast spells this turn", "can't be countered", "counter target spell that targets") || named("deflecting swat|fierce guardianship|force of will|force of negation|flawless maneuver|deadly rollick|silence|orim's chant|grand abolisher|ranger-captain of eos|autumn's veil|veil of summer|misdirection|commandeer") {
		rule("protection", "", .75)
	}
	if has("exile") && anyText("return it to the battlefield", "return that card to the battlefield", "return those cards to the battlefield", "return them to the battlefield") {
		rule("enabler", "blink", .75)
		rule("enabler", "blink_enabler", .75)
	}
	if semanticETBPayoff(row) {
		rule("payoff", "etb", .75)
	}
	knownFinisher := named("craterhoof behemoth|finale of devastation|triumph of the hordes|overwhelming stampede|moonshaker cavalry|akroma's will|beastmaster ascension|shared animosity|kamahl, heart of krosa|pathbreaker ibex|blightsteel colossus")
	extra := anyText("additional combat phase", "extra combat phase", "attacks an additional combat")
	finisher := knownFinisher || creature && extra && anyText("whenever", "deals combat damage")
	win := knownFinisher || anyText("you win the game", "each opponent loses the game") || named("exsanguinate|torment of hailfire|debt to the deathless")
	if win {
		rule("wincon", "", .8)
	}
	if finisher {
		rule("combat_finisher", "", .8)
	}
	for sub, yes := range map[string]bool{
		"anthem":          match(`\b(non)?token creatures you control get \+|\bcreatures you control get \+|\bother creatures you control get \+|\b[a-z]+s you control get \+`),
		"lord_effect":     match(`\bother [a-z]+s you control get \+|\b[a-z]+ creatures you control get \+`) || has("creatures of the chosen type get +"),
		"pump_effect":     match(`\b(target|equipped|enchanted) creatures? (you control )?gets? \+|\bcreatures you control get \+|\bup to [a-z ]*target creatures?.*gets? \+`),
		"combat_trick":    spell && match(`\btarget creatures?.*gets? \+|\bcreatures you control get \+`) && has("until end of turn"),
		"evasion_support": match(`\bcreatures you control gain (flying|trample|menace|vigilance|first strike|double strike|lifelink|haste)|\b(target|equipped|enchanted) creatures?.*gains? (flying|trample|menace|vigilance|first strike|double strike|lifelink|haste)`) || has("can't be blocked") || match(`\bchoose (first strike|vigilance|lifelink|flying|trample|menace|haste|double strike)`) && has("creatures you control gain that ability"),
		"infect_threat":   match(`\binfect\b`) || has("poison counters"),
		"voltron_support": maintenanceMatch(`(?i)\b(equipment|aura)\b`, deckString(row["type_line"])),
	} {
		if yes {
			rule("enabler", sub, .68)
			if member(sub, "anthem|lord_effect|pump_effect|evasion_support|infect_threat") {
				rule("enabler", "combat_support", .68)
			}
		}
	}
	if extra {
		rule("enabler", "extra_combat_engine", .82)
		rule("extra_combat", "extra_combat_engine", .82)
		rule("combo_piece", "", .75)
	}
	power := func(key string) bool {
		return semanticManualMatch(semanticManualPowerFlags[key], deckString(row["name"]))
	}
	if power("compact_wincon") || power("mana_positive_combo_piece") || compact {
		rule("combo_piece", "", .9)
	}
	if relevance := deckString(row["combo_relevance"]); relevance != "" {
		confidence := .75
		if relevance == "strong" {
			confidence = .9
		}
		rule("combo_piece", "", confidence)
	}
	if power("fast_mana") {
		rule("fast_mana", "", 1)
		rule("ramp", "", 1)
	}
	if compact {
		remove("draw", "card_selection", "board_wipe")
	}
	if oneSac {
		remove("sacrifice_outlet")
		rule("enabler", "one_shot_sacrifice", .7)
	} else if selfSac {
		remove("sacrifice_outlet")
		rule("enabler", "self_sacrifice", .7)
	}
	if wipeKind != "board_wipe" {
		remove("board_wipe")
		if wipeKind != "" {
			rule("enabler", wipeKind, .68)
		}
	}
	switch tutor {
	case "true_tutor", "typed_tutor":
		if hasRole("tutor") {
			rule("tutor", tutor, .8)
		}
	case "land_tutor", "opponent_tutor":
		remove("tutor")
		rule("enabler", tutor, .7)
	case "ramp_search":
		remove("tutor")
		rule("ramp", "ramp_search", .72)
		if !land {
			rule("ramp", "land_ramp", .72)
		}
	default:
		remove("tutor")
	}
	if (anyText("exile the top card of your library", "exile the top cards of your library", "exile your library", "exile all cards from your library", "exile cards from your library") || match(`\bexile the top ([a-z]+|\d+) cards? of your library\b`)) && !(match(`\bexile target (creature|artifact|enchantment|permanent|spell|planeswalker|battle)\b|\bexile all (creatures|artifacts|enchantments|permanents|nonland permanents)\b`) || has("exile target card from a graveyard")) {
		remove("spot_removal", "creature_removal", "artifact_removal", "enchantment_removal", "board_wipe")
	}
	if !win {
		remove("wincon")
	}
	if !finisher {
		remove("combat_finisher")
	}
	if oneShot {
		for _, role := range []string{"burst_mana", "ritual", "ramp"} {
			if hasRole(role) {
				confidence := .85
				if role == "ramp" {
					confidence = .7
				}
				rule(role, "one_shot", confidence)
			}
		}
	} else if hasRole("ramp") && !land {
		rule("ramp", "permanent_ramp", .72)
	}
	return roles
}

const semanticRoleInputSQL = `SELECT to_jsonb(p)||jsonb_build_object('tags',(SELECT jsonb_agg(t.tag_slug ORDER BY t.tag_slug) FROM external_card_tag t WHERE t.oracle_id=p.oracle_id AND t.active AND t.source='scryfall_tagger'),'wipe',to_jsonb(w),'combo_relevance',(SELECT CASE WHEN bool_or(c.produces_win OR c.produces_infinite_mana OR c.produces_infinite_damage OR jsonb_exists(c.features,'lethal_loop') OR coalesce(c.combo_power_score,0)>=40) THEN 'strong' WHEN count(*)>0 THEN 'medium' END FROM combo_analysis_profile c WHERE c.required_oracle_ids ? p.oracle_id::text)) FROM (SELECT * FROM card_oracle_profile WHERE oracle_id::text>$1 ORDER BY oracle_id::text LIMIT 500) p LEFT JOIN card_board_wipe_profile w ON w.oracle_id=p.oracle_id ORDER BY p.oracle_id::text`

func rebuildSemanticRoles(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM card_role WHERE source IN ('rule','scryfall_tag')`); err != nil {
		return err
	}
	cursor := ""
	for {
		rows, err := readObjects(ctx, tx, semanticRoleInputSQL, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		batch := &pgx.Batch{}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			for _, r := range semanticRoles(row) {
				id, err := deckUUID()
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO card_role(id,oracle_id,role,subrole,confidence,source,active,created_at,updated_at) VALUES($1,$2,$3,nullif($4,''),$5,$6,true,now(),now()) ON CONFLICT(oracle_id,role,(coalesce(subrole,''))) WHERE active=true DO NOTHING`, id, cursor, r.role, r.subrole, r.confidence, r.source)
			}
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return touchAnalysisVersion(ctx, tx, "semantic")
}
