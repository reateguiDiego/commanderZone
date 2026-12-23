package main

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

type semanticArchetypeSignal struct {
	weight   int
	evidence string
}

func semanticETBPayoff(row map[string]any) bool {
	text := strings.ToLower(deckString(row["oracle_text"]))
	return strings.Contains(text, "if a triggered ability") && strings.Contains(text, "entering") || strings.Contains(text, "triggers an additional time") || member(deckString(row["normalized_name"]), "panharmonicon|yarok, the desecrated|roaming throne|soulherder|brago, king eternal|displacer kitten")
}

func semanticArchetypes(row map[string]any, roles map[string]semanticRole) map[string]semanticArchetypeSignal {
	signals := map[string]semanticArchetypeSignal{}
	roleNames, subroles := map[string]bool{}, map[string]bool{}
	for _, r := range roles {
		roleNames[r.role] = true
		subroles[r.subrole] = true
	}
	hasRole := func(names ...string) bool {
		for _, name := range names {
			if roleNames[name] {
				return true
			}
		}
		return false
	}
	text := strings.ToLower(deckString(row["oracle_text"]))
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
	add := func(archetype string, weight int, evidence string) {
		signals[archetype] = semanticArchetypeSignal{weight, evidence}
	}
	if hasRole("reanimation", "recursion", "graveyard_hate") {
		add("reanimator", 4, "graveyard/reanimation role")
		add("graveyard", 5, "graveyard role")
	}
	if hasRole("enabler") && has("graveyard") {
		add("graveyard", 4, "graveyard enabler")
	}
	if hasRole("sacrifice_outlet", "payoff") {
		add("aristocrats", 5, "sacrifice/payoff role")
		add("sacrifice", 5, "sacrifice/payoff role")
	}
	if hasRole("token_maker") {
		add("tokens", 5, "token maker role")
	}
	if hasRole("counterspell", "board_wipe", "spot_removal") {
		add("control", 3, "interaction role")
	}
	if hasRole("combo_piece", "wincon", "tutor") {
		add("combo", 4, "combo/tutor/wincon role")
	}
	if hasRole("protection", "combat_finisher") || maintenanceMatch(`(?i)\b(equipment|aura)\b`, deckString(row["type_line"])) {
		add("voltron", 4, "protection/equipment/aura signal")
	}
	if subroles["combat_support"] || subroles["anthem"] || subroles["pump_effect"] || subroles["extra_combat_engine"] {
		add("voltron", 3, "combat support signal")
	}
	if anyText("whenever you cast an instant or sorcery", "whenever you cast or copy an instant or sorcery", "magecraft", "instant and sorcery spells you cast", "instant or sorcery spells you cast") ||
		(row["is_instant"] == true || row["is_sorcery"] == true || anyText("instant or sorcery", "instant and sorcery", "magecraft", "storm")) && hasRole("draw", "card_selection", "counterspell", "cost_reducer", "ritual", "token_maker", "payoff") {
		add("spellslinger", 4, "instant/sorcery utility role")
	}
	if row["is_artifact"] == true || anyText("artifact spells", "whenever you cast an artifact", "artifacts you control") || hasRole("cost_reducer") && has("artifact") {
		add("artifacts", 4, "artifact card type")
	}
	if row["is_enchantment"] == true && hasRole("draw", "payoff", "cost_reducer") || anyText("whenever you cast an enchantment", "whenever an enchantment enters", "enchantments you control") {
		add("enchantress", 4, "enchantment draw/payoff role")
	}
	if anyText("choose a creature type", "creatures of the chosen type") || has("creature type") && hasRole("cost_reducer") || match(`\bother [a-z]+s you control\b|\bwhenever you cast an? [a-z]+ spell\b`) {
		add("typal", 4, "cost reducer for chosen creature type")
	}
	if hasRole("stax", "tax") {
		add("stax", 5, "stax/tax role")
	}
	if hasRole("discard") {
		add("discard", 4, "discard role")
	}
	if anyText("gain control", "cast spells from opponents") || has("you may play") && has("exile") && has("opponent") {
		add("theft", 4, "theft text")
	}
	if hasRole("lifegain") || anyText("whenever you gain life", "you gain that much life", "you gain life, each opponent loses") || match(`\byou gain \d+ life\b`) {
		add("lifegain", 4, "lifegain role")
	}
	if match(`\bmills?\b`) || has("library into their graveyard") {
		add("mill", 4, "mill text")
	}
	if anyText("landfall", "whenever a land enters") {
		add("landfall", 5, "landfall text")
	}
	if has("choose a creature type") || match(`\b(creatures?|[a-z]+s) you control of the chosen type\b`) {
		add("typal", 4, "creature type text")
	}
	if has("exile") && anyText("return it to the battlefield", "return that card to the battlefield", "return those cards to the battlefield", "return them to the battlefield") || semanticETBPayoff(row) {
		add("blink", 5, "exile and return effect")
	}
	return signals
}

func rebuildSemanticArchetypes(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM card_archetype_signal WHERE source IN ('rule','scryfall_tag')`); err != nil {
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
			for archetype, signal := range semanticArchetypes(row, semanticRoles(row)) {
				id, err := deckUUID()
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO card_archetype_signal(id,oracle_id,archetype,weight,source,evidence,updated_at) VALUES($1,$2,$3,$4,'rule',$5,now()) ON CONFLICT(oracle_id,archetype) DO UPDATE SET weight=excluded.weight,source=excluded.source,evidence=excluded.evidence,updated_at=now() WHERE card_archetype_signal.source<>'manual'`, id, cursor, archetype, signal.weight, signal.evidence)
			}
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return touchAnalysisVersion(ctx, tx, "semantic")
}
