package main

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

func semanticManualMatch(names []string, name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	front := strings.TrimSpace(strings.SplitN(name, "//", 2)[0])
	return analysisHas(names, name, front)
}

type semanticCondition struct {
	key         string
	role        any
	count       any
	description string
}

var semanticConditionDefinitions = []semanticCondition{
	{"requires_commander_on_battlefield", nil, nil, "Works best when the commander is on the battlefield."},
	{"requires_low_curve", nil, nil, "Needs a low average mana value to reduce self-damage risk."},
	{"requires_artifact_density", "artifact", 10, "Needs enough artifacts to be reliable."},
	{"requires_enchantment_density", "enchantment", 10, "Needs enough enchantments to be reliable."},
	{"requires_creature_density", "creature", 10, "Needs enough creatures to be reliable."},
	{"requires_small_creatures_or_tokens", "creature", 8, "Needs small creatures or tokens to convert into value."},
	{"requires_token_makers", "token_maker", 8, "Needs enough token makers to be reliable."},
	{"requires_graveyard_targets", "reanimation", 8, "Needs meaningful graveyard targets."},
	{"requires_discard_outlets", "discard", nil, "Needs discard outlets to set up graveyard lines."},
	{"requires_sacrifice_outlets", "sacrifice_outlet", nil, "Needs sacrifice outlets to convert board state into value."},
	{"requires_life_total_support", nil, nil, "Needs life total support."},
	{"requires_spell_density", "instant", 18, "Needs enough instants and sorceries."},
	{"requires_instant_density", "instant", 10, "Needs enough instant-speed cards."},
	{"requires_equipment_or_auras", nil, nil, "Needs enough equipment or auras."},
	{"requires_swamp_density", nil, 8, "Needs enough Swamps or swamp-type lands."},
	{"requires_legendary_permanents", nil, 8, "Needs enough legendary permanents."},
	{"requires_combo_plan", "combo_piece", 1, "Needs a clear combo plan to justify the slot."},
	{"symmetrical_stax_risk", nil, nil, "May also restrict the pilot deck and needs deck construction support."},
}

func semanticConditions(row map[string]any) []semanticCondition {
	text := strings.ToLower(deckString(row["oracle_text"]))
	name := deckString(row["name"])
	normalized := deckString(row["normalized_name"])
	has := func(s string) bool { return strings.Contains(text, s) }
	anyText := func(values ...string) bool {
		for _, v := range values {
			if has(v) {
				return true
			}
		}
		return false
	}
	named := func(s string) bool { return member(normalized, s) }
	token := maintenanceMatch(`\b(create|creates|created)\b.*\btokens?\b`, text) || has("populate") || named("bitterblossom|ophiomancer|krenko, mob boss|avenger of zendikar|scute swarm|chatterfang, squirrel general")
	aristocrats := named("blood artist|zulaport cutthroat|bastion of remembrance|cruel celebrant|mayhem devil|mirkwood bats|pitiless plunderer")
	if !aristocrats {
		if anyText("whenever you create or sacrifice a token", "whenever you sacrifice", "whenever a player sacrifices") {
			aristocrats = anyText("loses", "deals", "create", "draw")
		} else if maintenanceMatch(`\b(whenever|whenever one or more)\b.*\b(creature|creatures)\b.*\bdies\b`, text) || has("whenever another creature dies") {
			aristocrats = anyText("loses", "lose life", "gain life", "draw") || token
		}
	}
	reanimation := anyText("from your graveyard to the battlefield", "from a graveyard to the battlefield", "from any graveyard to the battlefield", "from a graveyard onto the battlefield", "from your graveyard onto the battlefield", "enchant creature card in a graveyard", "return enchanted creature card to the battlefield")
	graveyard := anyText("discard a card", "surveil", "mill yourself") || has("put the top") && has("into your graveyard")
	stax := anyText("players can't cast spells from anywhere other than their hands", "opponents can't cast spells from anywhere other than their hands", "each player can't cast more than one spell each turn", "can't cast more than one noncreature spell each turn", "can't cast additional nonartifact spells", "each player can cast no more than one spell each turn", "activated abilities of artifacts can't be activated", "activated abilities of creatures can't be activated", "activated abilities of creatures your opponents control can't be activated", "can't draw more than one card", "if an opponent would search", "nonbasic lands are mountains", "nonbasic lands don't untap", "players can't untap more than one") || has("creatures entering") && has("don't cause abilities to trigger") || named("drannith magistrate|rule of law|archon of emeria|eidolon of rhetoric|deafening silence|ethersworn canonist|winter orb|static orb|tangle wire|smokestack|stasis|back to basics|blood moon|magus of the moon|collector ouphe|linvala, keeper of silence|null rod|stony silence|cursed totem|aven mindcensor|opposition agent|hushbringer|hushwing gryff|tocatli honor guard|containment priest|grafdigger's cage|rest in peace|leyline of the void|dauthi voidwalker|notion thief|narset, parter of veils|spirit of the labyrinth|stranglehold|root maze|blind obedience|lavinia, azorius renegade|gaddock teeg|torpor orb")
	tax := anyText("costs {1} more to cast", "cost {1} more to cast", "cost less than three mana to cast costs three mana", "attacks you or a planeswalker you control, pay", "unless its controller pays") || named("thalia, guardian of thraben|grand arbiter augustin iv|sphere of resistance|thorn of amethyst|trinisphere|vryn wingmare|damping sphere")
	hate := anyText("exile target card from a graveyard", "cards in graveyards can't", "graveyards can't") || has("exile all cards from") && has("graveyard") || named("rest in peace|grafdigger's cage|leyline of the void|dauthi voidwalker")
	symmetrical := (stax || tax || hate) && (named("arcane laboratory|archon of emeria|back to basics|blood moon|collector ouphe|deafening silence|eidolon of rhetoric|rule of law|stasis|static orb|trinisphere|winter orb|null rod|stony silence|cursed totem|rest in peace|grafdigger's cage") || anyText("each player can't cast more than one spell", "each player can cast no more than one spell", "activated abilities of artifacts can't be activated", "activated abilities of creatures can't be activated", "nonbasic lands are mountains", "nonbasic lands don't untap", "players can't untap more than one", "graveyards can't", "cards in graveyards can't"))
	detected := map[string]bool{
		"requires_commander_on_battlefield": anyText("if you control your commander", "if you control a commander"),
		"requires_artifact_density":         has("metalcraft"),
		"requires_enchantment_density":      anyText("enchantment you control", "enchantments you control"),
		"requires_creature_density":         has("creatures you control") && has("whenever"),
		"requires_sacrifice_outlets":        aristocrats,
		"requires_token_makers":             anyText("whenever a creature enters", "whenever one or more creatures enter"),
		"requires_discard_outlets":          reanimation,
		"requires_graveyard_targets":        graveyard || has("discard a card") && !has("opponent"),
		"requires_life_total_support":       anyText("pay life", "you lose life", "life total"),
		"requires_spell_density":            anyText("magecraft", "storm", "instant and sorcery spells"),
		"requires_instant_density":          anyText("whenever you cast an instant", "instant card"),
		"requires_equipment_or_auras":       anyText("equipped creature", "enchanted creature", "equipment you control", "auras you control"),
		"symmetrical_stax_risk":             symmetrical,
	}
	result := []semanticCondition{}
	for _, condition := range semanticConditionDefinitions {
		if detected[condition.key] || semanticManualMatch(semanticManualConditions[condition.key], name) {
			result = append(result, condition)
		}
	}
	return result
}

func semanticPowerFlags(row map[string]any) map[string]int {
	flags := map[string]int{}
	if row["is_game_changer"] == true {
		flags["game_changer"] = 10
	}
	if row["semantic_fast_mana"] == true {
		flags["fast_mana"] = 8
	}
	for key, names := range semanticManualPowerFlags {
		if semanticManualMatch(names, deckString(row["name"])) {
			flags[key] = 8
			if key == "cedh_staple" {
				flags[key] = 7
			}
		}
	}
	return flags
}

// Rebuild the condition and power-flag datasets independently while preserving manual entries.
func rebuildSemanticConditionsAndFlags(ctx context.Context, tx pgx.Tx) error {
	for _, statement := range []string{"DELETE FROM card_condition WHERE source <> 'manual'", "DELETE FROM card_power_flag WHERE source IN ('rule','scryfall_tag')"} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	cursor := ""
	for {
		rows, err := readObjects(ctx, tx, `SELECT to_jsonb(p)||jsonb_build_object('semantic_fast_mana',EXISTS(SELECT 1 FROM card_role r WHERE r.oracle_id=p.oracle_id AND r.role='fast_mana' AND r.active)) FROM (SELECT * FROM card_oracle_profile WHERE oracle_id::text>$1 ORDER BY oracle_id::text LIMIT 500) p ORDER BY oracle_id::text`, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		batch := &pgx.Batch{}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			for _, c := range semanticConditions(row) {
				id, err := deckUUID()
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO card_condition(id,oracle_id,condition_key,required_role,required_count,risk_if_unmet,description,source,updated_at) VALUES($1,$2,$3,$4,$5,'medium',$6,'rule',now()) ON CONFLICT(oracle_id,condition_key,source) DO UPDATE SET required_role=excluded.required_role,required_count=excluded.required_count,risk_if_unmet=excluded.risk_if_unmet,description=excluded.description,updated_at=now() WHERE card_condition.source<>'manual'`, id, cursor, c.key, c.role, c.count, c.description)
			}
			for key, weight := range semanticPowerFlags(row) {
				id, err := deckUUID()
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO card_power_flag(id,oracle_id,flag,source,weight,updated_at) VALUES($1,$2,$3,'rule',$4,now()) ON CONFLICT(oracle_id,flag) DO UPDATE SET source=excluded.source,weight=excluded.weight,updated_at=now() WHERE card_power_flag.source<>'manual'`, id, cursor, key, weight)
			}
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return touchAnalysisVersion(ctx, tx, "semantic")
}
