// SPDX-License-Identifier: GPL-3.0-only
package world

import "testing"

func TestSkillCombatPower(t *testing.T) {
	// Attack indicator 1080, defense indicator 400. Before skills the
	// resulting strength is sqrt(1080 * 400) - 335 = 322.267...
	stats := hunterStats{{"test", 5}: {base: map[string]float32{"hp": 900, "atk": 100, "def": 100}}}
	for _, tc := range []struct {
		levels [5]int
		want   int
	}{
		{[5]int{}, 332}, // First skill defaults to level one.
		{[5]int{4}, 362},
		{[5]int{1, 1}, 342},
		{[5]int{1, 0, 1}, 347},
		{[5]int{1, 0, 0, 1}, 352},
		{[5]int{1, 0, 0, 0, 1}, 357},
		{[5]int{20, 20, 20, 20, 20}, 1922},
	} {
		data, got := stats.project(Card{Ref: "test", Rank: 5, Skills: tc.levels}, "")
		if got != tc.want || data["cp"] != tc.want {
			t.Errorf("skills %v: strength %d, cp %v, want %d", tc.levels, got, data["cp"], tc.want)
		}
	}
}
