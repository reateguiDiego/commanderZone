package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

var auditWipe = regexp.MustCompile(`\b(destroy|exile) all (creatures|artifacts|enchantments|nonland permanents|permanents)\b`)
var auditExile = regexp.MustCompile(`\bexile the top ([a-z]+|\d+) cards? of your library\b`)

type semanticAuditRule struct {
	metric, severity, fix string
	matches               bool
}

func semanticAuditRules(row map[string]any) []semanticAuditRule {
	name := strings.ToLower(deckString(row["name"]))
	text := strings.ToLower(deckString(row["oracle_text"]))
	typeLine := strings.ToLower(deckString(row["type_line"]))
	has := func(keys ...string) bool { return analysisHas(row["roles"], keys...) }
	sub := func(keys ...string) bool { return analysisHas(row["subroles"], keys...) }
	contains := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(text, part) {
				return true
			}
		}
		return false
	}
	finisher := member(name, "craterhoof behemoth|finale of devastation|triumph of the hordes|overwhelming stampede|moonshaker cavalry|akroma's will|beastmaster ascension|shared animosity|kamahl, heart of krosa|pathbreaker ibex|blightsteel colossus")
	trueTutor := sub("true_tutor", "typed_tutor")
	return []semanticAuditRule{
		{"wincon_suspicious", "high", "manual_review: keep wincon only for explicit wins, clear combat finishers, compact combos, or Commander-scale drain finishers.", has("wincon") && !finisher && !member(name, "exsanguinate|torment of hailfire|debt to the deathless") && !contains("you win the game", "each opponent loses the game")},
		{"combat_finisher_suspicious", "high", "manual_review: downgrade small combat support to combat_support/infect_threat/extra_combat_engine.", has("combat_finisher") && !finisher && !(contains("additional combat phase") && strings.Contains(typeLine, "creature"))},
		{"blink_suspicious", "medium", "Remove blink subrole unless text has exile plus return to battlefield.", sub("blink", "blink_enabler") && !(contains("exile") && contains("return it to the battlefield", "return that card to the battlefield", "return those cards to the battlefield", "return them to the battlefield"))},
		{"sacrifice_outlet_self_only", "high", "Downgrade to self_sacrifice.", has("sacrifice_outlet") && contains("sacrifice this artifact:", "sacrifice this creature:", "sacrifice "+strings.TrimSpace(strings.SplitN(name, "//", 2)[0])+":")},
		{"sacrifice_outlet_one_shot", "high", "Downgrade to one_shot_sacrifice.", has("sacrifice_outlet") && (contains("as an additional cost to cast this spell, sacrifice") || member(name, "altar's reap|village rites|corrupted conviction|bone splinters|bone shards|burnt offering|culling the weak"))},
		{"tutor_suspicious", "high", "Downgrade to land_tutor, ramp_search, opponent_tutor, or manual_review.", has("tutor") && !trueTutor},
		{"tutor_draw_overlap", "medium", "Confirm whether this is true tutor or card selection/value only.", has("tutor") && has("draw", "card_selection") && !trueTutor},
		{"board_wipe_questionable", "high", "Downgrade to mass_bounce, pseudo_wipe, or conditional_wipe.", has("board_wipe") && !auditWipe.MatchString(text) && contains("return all attacking creatures", "return each nonland permanent", "return all creatures", "deals combat damage", "destroy each creature with")},
		{"removal_self_library_exile", "high", "Remove removal role when exile affects only own library.", has("spot_removal", "creature_removal") && (auditExile.MatchString(text) || contains("exile the top card of your library", "exile the top cards of your library", "exile cards from your library", "exile your library"))},
		{"ramp_permanent_suspicious", "medium", "Keep one_shot repeatability and do not set permanent_ramp.", has("ramp") && sub("permanent_ramp") && has("burst_mana", "ritual")},
		{"stax_tax_without_risk", "medium", "Add symmetrical_stax_risk condition when the effect can hurt the pilot.", has("stax", "tax", "graveyard_hate") && !analysisHas(row["condition_keys"], "symmetrical_stax_risk") && (contains("each player can't cast more than one spell", "activated abilities of artifacts can't be activated", "activated abilities of creatures can't be activated", "nonbasic lands are mountains", "players can't untap more than one") || member(name, "collector ouphe|blood moon|rule of law|winter orb|rest in peace|grafdigger's cage"))},
	}
}

func semanticOverclassificationAudit(args []string) error {
	flags := flag.NewFlagSet("semantic-overclassification-audit", flag.ContinueOnError)
	top := flags.Int("top", 30, "Max reported findings")
	asJSON := flags.Bool("json", false, "JSON report")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *top < 0 {
		return errors.New("invalid arguments")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := readObjects(ctx, db, `SELECT to_jsonb(p) FROM (SELECT cap.oracle_id,cap.name,cap.roles,cap.subroles,cap.role_scores,cap.condition_keys,cap.power_flags,cap.archetype_weights,cop.oracle_text,cop.type_line,cop.layout FROM card_analysis_profile cap JOIN card_oracle_profile cop ON cop.oracle_id=cap.oracle_id WHERE cap.commander_legal AND cap.name NOT LIKE 'A-%' AND (cop.layout IS NULL OR cop.layout NOT IN ('alchemy','rebalanced','prepare')) ORDER BY cap.name) p`)
	if err != nil {
		return err
	}
	metrics := map[string]int{}
	findings := []map[string]any{}
	for _, rule := range semanticAuditRules(nil) {
		metrics[rule.metric] = 0
	}
	for _, row := range rows {
		for _, rule := range semanticAuditRules(row) {
			if !rule.matches {
				continue
			}
			metrics[rule.metric]++
			if len(findings) < *top {
				result := project(row, "oracle_id name roles subroles role_scores condition_keys power_flags archetype_weights")
				result["metric"] = rule.metric
				result["severity"] = rule.severity
				result["suggested_fix"] = rule.fix
				findings = append(findings, result)
			}
		}
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"scope": len(rows), "metrics": metrics, "top": findings})
	}
	fmt.Printf("Semantic overclassification audit. scope=%d\n", len(rows))
	for _, rule := range semanticAuditRules(nil) {
		fmt.Printf("- %s: %d\n", rule.metric, metrics[rule.metric])
	}
	for _, finding := range findings {
		fmt.Printf("- [%s/%s] %s (%s): %s\n", finding["severity"], finding["metric"], finding["name"], finding["oracle_id"], finding["suggested_fix"])
	}
	return nil
}
