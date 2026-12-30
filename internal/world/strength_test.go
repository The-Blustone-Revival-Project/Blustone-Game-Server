// SPDX-License-Identifier: GPL-3.0-only
package world

import "testing"

// Independent level-one inventory screenshot, lowest observed value per portrait.
func TestHunterPowerBenchmarks(t *testing.T) {
	s := server(t, ":memory:")
	p := Player{skillRules: s.training.hunters}
	for id, want := range map[string]int{"017": 622, "024": 1574, "021": 1475, "022": 1288, "013": 1275} {
		c := Card{Ref: id, Rank: s.birth[id]}
		p.unlockSkills(&c, nil)
		_, shown := s.strength.project(c, "")
		if shown != want {
			t.Errorf("%s got %d want %d", id, shown, want)
		}
	}
}

func TestTeddyBomberStartingStats(t *testing.T) {
	s := server(t, ":memory:")
	p := Player{skillRules: s.training.hunters}
	c := Card{Ref: "025", Rank: 2}
	p.unlockSkills(&c, nil)
	view, shown := s.strength.project(c, "")
	if view["hp"] != "349" || view["atk"] != "428" || view["def"] != "289" || c.Skills != [5]int{1, 1} {
		t.Errorf("Teddy Bomber HP/ATK/DEF %v/%v/%v, skills %v", view["hp"], view["atk"], view["def"], c.Skills)
	}
	// Current projection. The original displayed 1297 with unknown secondary stats.
	if shown != 1251 {
		t.Errorf("Teddy Bomber projected power %d, want 1251", shown)
	}
}

func TestHunterPowerAfterPromotion(t *testing.T) {
	s := server(t, ":memory:")
	p := Player{skillRules: s.training.hunters}
	for _, id := range []string{"017", "019"} {
		previous := 0
		for rank := 1; rank <= 5; rank++ {
			c := Card{Ref: id, Rank: rank}
			p.unlockSkills(&c, nil)
			_, power := s.strength.project(c, "")
			if power <= previous {
				t.Errorf("%s power did not increase at rank %d", id, rank)
			}
			previous = power
		}
	}
}
