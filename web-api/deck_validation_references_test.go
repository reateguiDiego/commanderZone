package main

import "testing"

func TestAttachValidationCardIDs(t *testing.T) {
	issues := []commanderIssue{
		{Code: "card.singleton_violation", Cards: []string{"Card"}},
		{Code: "commander.invalid", Cards: []string{"Card"}},
		{Code: "card.commander_banned", Cards: []string{"Card", "Card"}},
		{Code: "deck.size.invalid"},
	}
	cards := []validationCardReference{
		{ID: "main", Name: "Card", Section: "main"},
		{ID: "commander", Name: "Card", Section: "commander"},
	}
	attachValidationCardIDs(issues, cards)
	want := [][]string{{"main"}, {"commander"}, {"main", "commander"}, nil}
	for i, issue := range issues {
		if len(issue.DeckCardIDs) != len(want[i]) {
			t.Fatalf("issue %d: got %v, want %v", i, issue.DeckCardIDs, want[i])
		}
		for j, id := range issue.DeckCardIDs {
			if id != want[i][j] {
				t.Fatalf("issue %d: got %v, want %v", i, issue.DeckCardIDs, want[i])
			}
		}
	}
}
