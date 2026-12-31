// SPDX-License-Identifier: GPL-3.0-only
// Package stages defines the generated non-Cruise encounter settings.
package stages

import (
	"fmt"
	"math"
)

const Floors = 250

var Maps = []string{"Z900", "Z901", "Z902", "Z903", "Z904"}
var Searches = []string{"local_search_017", "s_01_01", "s_02_01", "s_03_01", "s_04_01"}

type Search struct {
	Power int                     `json:"power"`
	Waves []struct{ HP, Atk int } `json:"waves"`
}
type Floor struct {
	Rank    int   `json:"rank"`
	Balance []int `json:"balance"`
}
type Table struct {
	Abyss  map[string][]int  `json:"abyss"`
	Search map[string]Search `json:"search"`
	Mirage []Floor           `json:"mirage"`
}

func Stairs(floor int) int {
	if floor <= 20 {
		return 3
	}
	if floor <= 40 {
		return 6
	}
	return 9
}

func increasing(values []int) bool {
	prev := 0
	for _, v := range values {
		if v <= prev || v > math.MaxInt32 {
			return false
		}
		prev = v
	}
	return true
}

func (t Table) Validate() error {
	if len(t.Abyss) != len(Maps) || len(t.Search) != len(Searches) || len(t.Mirage) != Floors {
		return fmt.Errorf("incomplete stage table")
	}
	for _, id := range Maps {
		if len(t.Abyss[id]) != 8 || !increasing(t.Abyss[id]) {
			return fmt.Errorf("invalid Abyss progression %s", id)
		}
	}
	for i, id := range Searches {
		r := t.Search[id]
		count := 4
		if i == 0 {
			count = 2
		}
		if len(r.Waves) != count || r.Power <= 0 || r.Power > math.MaxInt32 {
			return fmt.Errorf("invalid Search tier %s", id)
		}
		for _, w := range r.Waves {
			if min(w.HP, w.Atk) < 1 || max(w.HP, w.Atk) > math.MaxInt32 {
				return fmt.Errorf("invalid Search wave %s", id)
			}
		}
	}
	for i, f := range t.Mirage {
		if len(f.Balance) != Stairs(i+1) || !increasing(f.Balance) || f.Rank < 3 || f.Rank > 5 {
			return fmt.Errorf("invalid Mirage floor %d", i+1)
		}
	}
	return nil
}
