package main

import "testing"

func TestSemanticQuality(t *testing.T) {
	tests := []struct {
		name          string
		mana          any
		flags         []string
		text          string
		role, quality string
		score         int
	}{
		{"Sol Ring", 1, []string{"fast_mana", "ramp"}, "", "ramp", "premium", 95},
		{"Demonic Tutor", 2, []string{"tutor"}, "", "tutor", "premium", 95},
		{"Rhystic Study", 3, []string{"draw"}, "", "draw", "premium", 95},
		{"Cancel", 3, []string{"counterspell"}, "Counter target spell.", "counterspell", "medium", 62},
		{"Wrath of God", 4, []string{"board_wipe"}, "Destroy all creatures.", "board_wipe", "good", 78},
		{"Thassa's Oracle", 2, []string{"combo_piece"}, "", "combo_piece", "premium", 88},
		{"Unknown", nil, []string{"enabler"}, "", "enabler", "medium", 66},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			q := semanticQualities(map[string]any{"name": c.name, "mana_value": c.mana, "oracle_text": c.text}, c.flags, nil)[c.role]
			if q.quality != c.quality || q.score != c.score {
				t.Fatalf("got %+v", q)
			}
		})
	}
}
