package main

import (
	"reflect"
	"testing"
)

func TestCardStrategyPath(t *testing.T) {
	for _, path := range []string{"/cards/card-id/strategy", "/cards/card-id/strategy/"} {
		if !cardStrategyPath(path) || !cardReadPath(path) {
			t.Errorf("expected %q to be a card strategy read route", path)
		}
	}
	for _, path := range []string{"/cards/strategy", "/cards/card-id/printings", "/decks/card-id/strategy"} {
		if cardStrategyPath(path) {
			t.Errorf("expected %q not to be a card strategy route", path)
		}
	}
}

func TestCardStrategySignalsArePrioritizedAndUnique(t *testing.T) {
	roles := []any{"draw", "ramp", "fast_mana", "spot_removal", "combo_piece", "land"}
	want := []string{"ramp", "draw", "interaction", "combos"}
	if got := cardStrategySignals(roles); !reflect.DeepEqual(got, want) {
		t.Fatalf("cardStrategySignals() = %v, want %v", got, want)
	}
}

func TestCardStrategySignalsIgnoreUnknownRoles(t *testing.T) {
	if got := cardStrategySignals([]any{"land", "lifegain", "unknown"}); len(got) != 0 {
		t.Fatalf("cardStrategySignals() = %v, want no signals", got)
	}
}
