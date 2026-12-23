package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestMonteCarloPHPFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/consistency-performance.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cards   []map[string]any `json:"cards"`
		Options map[string]any   `json:"options"`
		Result  map[string]any   `json:"result"`
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	actual, issues := simulateDeckConsistency(fixture.Cards, map[string]any{}, fixture.Options)
	out, _ := json.Marshal(map[string]any{"consistency": actual, "issues": issues})
	var normalized map[string]any
	json.Unmarshal(out, &normalized)
	if !reflect.DeepEqual(fixture.Result, normalized) {
		expected, _ := json.Marshal(fixture.Result)
		t.Fatalf("PHP fixture differs\nexpected %s\nactual %s", expected, out)
	}
}
