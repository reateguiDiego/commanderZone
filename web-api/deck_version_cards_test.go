package main

import (
	"reflect"
	"testing"
)

func TestVersionDiffAndUndo(t *testing.T) {
	before := []versionCard{{"a", "main", 2}, {"b", "commander", 1}}
	after := []versionCard{{"a", "sideboard", 2}, {"b", "commander", 2}, {"c", "main", 1}}
	diff := versionDiff(before, after)
	if len(diff) != 4 {
		t.Fatalf("unexpected diff: %+v", diff)
	}
	restored, err := undoVersionChanges(after, []versionChange{{ID: "change", Cards: diff}}, "change")
	if err != nil || !reflect.DeepEqual(restored, before) {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	if _, err = undoVersionChanges(before, []versionChange{{ID: "change", Cards: diff}}, "change"); err == nil {
		t.Fatal("expected a conflicting history to be rejected")
	}
	if len(versionDiff(before, before)) != 0 {
		t.Fatal("unchanged cards should not produce history")
	}
}

func TestVersionRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		match        bool
	}{
		{"GET", "/decks/d/versions", true},
		{"POST", "/decks/d/versions/v/activate", true},
		{"POST", "/decks/d/versions/v/changes/c/restore", true},
		{"POST", "/decks/d/versions/v", false},
		{"GET", "/decks/d/versions/v/activate", false},
		{"GET", "/community/decks/d/versions", false},
	} {
		if got := deckVersionRoute(tc.method, tc.path); got != tc.match {
			t.Errorf("%s %s: got %v", tc.method, tc.path, got)
		}
	}
}
