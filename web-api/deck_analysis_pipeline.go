package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// calculateBracketAnalysis uses the same legal-card scope for all bracket inputs.
func calculateBracketAnalysis(ctx context.Context, q queryer, id string) (map[string]any, error) {
	resolved, unmatched, err := resolveAnalysisCards(ctx, q, id)
	if err != nil {
		return nil, err
	}
	cards := make([]map[string]any, 0, len(resolved))
	for _, card := range resolved {
		if analysisLegal(card) {
			cards = append(cards, card)
		}
	}
	metrics := aggregateAnalysisRoles(cards, unmatched)
	mana, err := analyzeDeckMana(ctx, q, cards)
	if err != nil {
		return nil, err
	}
	metrics["mana"] = mana
	combos, _, err := detectDeckCombos(ctx, q, cards)
	if err != nil {
		return nil, err
	}
	archetypes, _ := archetypeAnalysis(metrics, cards, combos, map[string]any{})
	return detectBracketSignals(cards, metrics, combos, mana, archetypes), nil
}

// Capture all database inputs in one snapshot. The returned calculation only
// uses in-memory data and can run after the transaction releases its connection.
func prepareAdvancedAnalysis(ctx context.Context, q queryer, id string, fields map[string]any) (func() (map[string]any, error), error) {
	cards, unmatched, err := resolveAnalysisCards(ctx, q, id)
	if err != nil {
		return nil, err
	}
	metrics := aggregateAnalysisRoles(cards, unmatched)
	mana, err := analyzeDeckMana(ctx, q, cards)
	if err != nil {
		return nil, err
	}
	metrics["mana"] = mana
	combos, completers, err := detectDeckCombos(ctx, q, cards)
	if err != nil {
		return nil, err
	}
	typal := analyzeTypal(cards)
	archetypes, archetypeIssues := archetypeAnalysis(metrics, cards, combos, typal)
	wipes, err := analyzeDeckWipes(ctx, q, cards, archetypes)
	if err != nil {
		return nil, err
	}
	applyWipeMetrics(metrics, wipes)
	power := analyzePower(cards, combos)
	rules, err := loadAnalysisRules(ctx, q)
	if err != nil {
		return nil, err
	}
	return func() (map[string]any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		primary := deckString(archetypes["primary"])
		consistency, _ := simulateDeckConsistency(cards, combos, map[string]any{
			"runs": fields["monte_carlo_runs"], "seed": fields["monte_carlo_seed"], "monteCarloVersion": fields["monte_carlo_version"], "mana": mana,
			"wantsEarlyInteraction": primary == "control" || primary == "stax" || power["band"] == "high_power" || power["band"] == "cedh_like",
			"comboDeckLikely":       primary == "combo" || analysisHas(archetypes["secondary"], "combo") || bracketInt(combos["winLikeCount"]) > 0 || bracketInt(combos["partialOneMissingCount"]) >= 3,
		})
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		issues := detectAdvancedIssues(metrics, combos, archetypes, power, consistency, unmatched, typal, rules)
		issues = append(issues, archetypeIssues...)
		health := evaluateHealthWithRules(metrics, combos, consistency, issues, typal, rules)
		summary := advancedAnalysisSummary(metrics, archetypes, power, combos, consistency, typal, issues)
		delete(power, "band")
		delete(power, "confidence")
		return compactAdvancedAnalysis(map[string]any{"deckId": id, "analyzerVersion": fields["analyzer_version"], "analyzedAt": atom(time.Now()), "summary": summary, "metrics": metrics, "health": health, "consistency": consistency, "combos": combos, "topComboCompleters": completers, "archetypes": archetypes, "typal": typal, "power": power, "issues": issues, "unmatchedCards": unmatched})
	}, nil
}

func advancedAnalysisSummary(metrics, archetypes, power, combos, consistency, typal map[string]any, issues []any) map[string]any {
	primary := deckString(archetypes["primary"])
	secondary := analysisStrings(archetypes["secondary"])
	scores := analysisList(archetypes["scores"])
	explanations := []any{}
	for _, name := range append([]string{primary}, secondary...) {
		explanation := map[string]any{"archetype": name, "reasonKey": name, "score": 0, "cards": []any{}}
		for i, value := range scores {
			score := analysisMap(value)
			if score["archetype"] == name || name == "mixed" && i == 0 {
				explanation["score"] = score["score"]
				explanation["cards"] = score["cards"]
				break
			}
		}
		explanations = append(explanations, explanation)
	}
	roles := analysisMap(metrics["roles"])
	strengths, critical, warnings := []string{}, []string{}, []string{}
	if bracketInt(roles["permanentRamp"]) >= 10 {
		strengths = append(strengths, "Strong permanent ramp package.")
	}
	if bracketInt(roles["draw"]) >= 10 {
		strengths = append(strengths, "Strong card draw density.")
	}
	if bracketInt(roles["spotRemoval"])+bracketInt(roles["counterspells"])+bracketInt(roles["graveyardHate"]) >= 10 {
		strengths = append(strengths, "Good interaction coverage.")
	}
	if len(scores) > 0 && primary != "mixed" && (archetypes["confidence"] == "high" || archetypes["confidence"] == "medium") {
		strengths = append(strengths, fmt.Sprintf("%s plan detected with %s confidence.", strings.ReplaceAll(primary, "_", " "), archetypes["confidence"]))
	}
	if typal["detected"] == true && typal["primaryType"] != nil {
		strengths = append(strengths, fmt.Sprintf("%s tribal identity detected.", typal["primaryType"]))
	}
	if n := bracketInt(combos["winLikeCount"]); n > 0 {
		strengths = append(strengths, fmt.Sprintf("%d complete win-like combo lines detected.", n))
	}
	if analysisFloat(analysisPath(consistency, "openingHand", "keepableHandRate")) >= .75 {
		strengths = append(strengths, "Good keepable hand rate.")
	}
	if evidence := analysisStrings(power["evidence"]); len(evidence) > 0 {
		strengths = append(strengths, evidence[0])
	}
	warningMessages := map[string]string{"wipes_are_mostly_pseudo": "Your wipe count looks high, but most are pseudo-wipes.", "wipes_are_mostly_bounce": "Your wipe package leans on bounce and lacks hard reset coverage.", "no_indestructible_answer": "You have creature wipes, but none answer indestructible.", "too_many_symmetrical_wipes_for_creature_deck": "Your wipes collide with your creature-heavy plan.", "own_plan_collision_wipes": "Your wipes collide with your creature-heavy plan.", "modal_wipe_strength": "You have flexible modal wipes, which improves board control."}
	for _, item := range issues {
		issue := analysisMap(item)
		if issue["severity"] == "critical" {
			title := deckString(issue["title"])
			if title == "" {
				title = deckString(issue["message"])
			}
			critical = append(critical, title)
		}
		if message := warningMessages[deckString(issue["code"])]; message != "" {
			warnings = append(warnings, message)
		}
	}
	warnings = analysisStrings(warnings)
	return map[string]any{"status": "completed", "primaryArchetype": primary, "primaryTypalType": typal["primaryType"], "secondaryArchetypes": secondary, "archetypeConfidence": archetypes["confidence"], "archetypeExplanations": explanations, "mainStrengths": strengths[:min(4, len(strengths))], "mainWarnings": warnings[:min(4, len(warnings))], "criticalIssues": analysisStrings(critical)}
}
