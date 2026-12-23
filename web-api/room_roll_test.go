package main

import "testing"

func TestRoomTurnTieBreaks(t *testing.T) {
	cases := []struct {
		name  string
		rolls [][]int
		want  []bool
	}{
		{"first rolls", [][]int{{}, {7}, {}}, []bool{true, false, true}},
		{"distinct", [][]int{{4}, {5}, {10}}, []bool{false, false, false}},
		{"two groups", [][]int{{4}, {5}, {5}, {10}, {10}}, []bool{false, true, true, true, true}},
		{"lagging", [][]int{{18}, {18, 12}}, []bool{true, false}},
		{"second round", [][]int{{4}, {5, 15}, {5, 12}, {10, 7}, {10, 7}}, []bool{false, false, false, true, true}},
		{"third round lag", [][]int{{4}, {5, 15}, {5, 12}, {10, 7, 2}, {10, 7}}, []bool{false, false, false, false, true}},
		{"resolved", [][]int{{4}, {5, 15}, {5, 12}, {10, 7, 2}, {10, 7, 19}}, []bool{false, false, false, false, false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for i, w := range c.want {
				if got := canRollTurn(c.rolls, i); got != w {
					t.Errorf("player %d: got %v want %v", i, got, w)
				}
			}
		})
	}
}
