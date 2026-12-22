package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestAdvancedIssueDetectorPHPParity(t *testing.T) {
	raw, err := os.ReadFile("../backend/tests/Fixtures/advanced-issue-detector.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name                                                   string
		Metrics, Combos, Archetypes, Power, Consistency, Typal map[string]any
		Unmatched                                              []map[string]any
		Expected                                               []any
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range cases {
		t.Run(fixture.Name, func(t *testing.T) {
			actual := detectAdvancedIssues(fixture.Metrics, fixture.Combos, fixture.Archetypes, fixture.Power, fixture.Consistency, fixture.Unmatched, fixture.Typal, nil)
			encoded, err := json.Marshal(actual)
			if err != nil {
				t.Fatal(err)
			}
			var normalized []any
			if err = json.Unmarshal(encoded, &normalized); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(fixture.Expected, normalized) {
				expected, _ := json.MarshalIndent(fixture.Expected, "", "  ")
				got, _ := json.MarshalIndent(normalized, "", "  ")
				t.Fatalf("PHP mismatch\nexpected %s\nactual %s", expected, got)
			}
		})
	}
}
