package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestMonteDrawPreservesSeededOrder(t *testing.T) {
	for _, size := range []int{0, 1, 6, 7, 10, 11, 64, 99} {
		library := make([]monteCard, size)
		for i := range library {
			library[i].id = strconv.Itoa(i)
		}
		order := make([]int, size)
		var opening [11]monteCard
		var mulligan [7]monteCard
		for _, seed := range []string{"forest", "island", "combo"} {
			rng, reference := newMonteRandom(seed), newMonteRandom(seed)
			for _, buffer := range [][]monteCard{opening[:], mulligan[:], mulligan[:], opening[:]} {
				shuffled := append([]monteCard(nil), library...)
				for i := len(shuffled) - 1; i > 0; i-- {
					j := reference.bounded(i + 1)
					shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
				}
				got := monteDraw(library, order, buffer, rng)
				if len(got) != min(size, len(buffer)) {
					t.Fatalf("size %d: unexpected draw length %d", size, len(got))
				}
				for i, card := range got {
					if card.id != shuffled[size-1-i].id {
						t.Fatalf("size %d seed %s: unexpected card at %d", size, seed, i)
					}
				}
			}
		}
	}
}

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
