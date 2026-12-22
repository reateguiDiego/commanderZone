package main

import "testing"

func TestCompactAdvancedAnalysisReferences(t *testing.T) {
	own := map[string]any{"oracleId": "oracle-own", "deckCardId": "deck-card", "name": "Own"}
	missing := map[string]any{"oracleId": "oracle-missing", "name": "Missing", "imageUrl": "image"}
	result := map[string]any{"metrics": map[string]any{"roleCards": map[string][]map[string]any{"draw": {own}}}, "combos": map[string]any{"partialOneMissing": []any{map[string]any{"cards": []any{own}, "missingCards": []any{missing}}}}, "topComboCompleters": []any{map[string]any{"oracleId": "oracle-missing", "name": "Missing", "imageUrl": "image", "completesCombos": 2}}}
	compact, err := compactAdvancedAnalysis(result)
	if err != nil {
		t.Fatal(err)
	}
	if cards := analysisStrings(analysisPath(compact, "metrics", "roleCards", "draw")); len(cards) != 1 || cards[0] != "deck-card" {
		t.Fatalf("unexpected role references: %v", cards)
	}
	catalog := analysisMap(compact["cardCatalog"])
	if len(catalog) != 1 || analysisMap(catalog["oracle-missing"])["name"] != "Missing" {
		t.Fatalf("unexpected catalog: %v", catalog)
	}
}
