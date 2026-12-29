// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"maps"
	"math/rand/v2"
)

type fishSpecies struct {
	ID, Name string
	Min      int `json:"min_cm"`
	Max      int `json:"max_cm"`
	Prices   []int
	Weight   int
}
type castDifficulty struct{ Initial, Gain, Drain, Burn, Silver, Gold int }
type fishingRules struct {
	Species   []fishSpecies
	Distances []castDifficulty
}

func (s *Server) publishFish(r fishingRules) error {
	bad := errors.New("invalid fishing configuration")
	if len(r.Species) == 0 || len(r.Distances) != 3 {
		return bad
	}
	f := &s.village.Fishing
	seen := map[string]bool{}
	var table map[string]json.RawMessage
	var items []json.RawMessage
	if s.itemPrices != nil {
		if json.Unmarshal(s.refs["/reference/GetItem"], &table) != nil || json.Unmarshal(table["item"], &items) != nil || len(f.Casts) != 3 {
			return bad
		}
	}
	f.Pools = nil
	f.Prices = nil
	for _, fish := range r.Species {
		id := fish.ID
		if id == "" || seen[id] || fish.Name == "" || fish.Min < 1 || fish.Max <= fish.Min || fish.Max > 10000 || fish.Weight < 1 || fish.Weight > 10000 || len(fish.Prices) != 3 {
			return bad
		}
		seen[id] = true
		for _, price := range fish.Prices {
			if price < 1 || price > 1000000 {
				return bad
			}
		}
		f.Prices = append(f.Prices, Object{"fish_id": id, "b_price": float64(fish.Prices[0]), "s_price": float64(fish.Prices[1]), "g_price": float64(fish.Prices[2])})
		f.Pools = append(f.Pools, Object{"fish_id": id, "lure_id": "LU003"})
		if s.itemPrices != nil {
			if _, dup := s.itemPrices[id]; dup {
				return bad
			}
			item, _ := json.Marshal(Object{"id": id, "name": fish.Name, "thumbnail_id": id, "rank": 1, "use_type": 17, "desc": "Ice Fishing", "sell_price": 0, "effect": "", "collect_qty": 0})
			items = append(items, item)
			s.itemPrices[id] = 0
		}
	}
	for i, d := range r.Distances {
		if d.Initial < 1 || d.Initial >= 100 || d.Gain < 1 || d.Gain > 100 || d.Drain < 1 || d.Burn < d.Drain || d.Burn > 100 || d.Silver < 0 || d.Gold < 0 || d.Gold > 100 || d.Silver > 100-d.Gold {
			return bad
		}
		if s.itemPrices == nil {
			continue
		}
		t := &f.Casts[i]
		if t.Place == "" || t.Lure != "LU003" || t.Distance != i+1 || t.Tuning["wait_time"] == nil || (t.Settlement != "sell" && t.Settlement != "keep") || len(t.Outcomes) != 1 || t.Outcomes[0].Fish != "LOCAL_PRACTICE_FISH" {
			return bad
		}
		t.Tuning = maps.Clone(t.Tuning)
		t.Tuning["init_val"], t.Tuning["max_val"], t.Tuning["inc_val"], t.Tuning["dec_val"], t.Tuning["dec_val_on_burn"] = d.Initial, 100, d.Gain, d.Drain, d.Burn
	}
	f.Rules = r
	if s.itemPrices != nil {
		for _, id := range []string{"LOCAL_PRACTICE_FISH", "LU003"} {
			if v, ok := s.itemPrices[id]; !ok || v != 0 {
				return bad
			}
		}
		table["item"], _ = json.Marshal(items)
		s.refs["/reference/GetItem"], _ = json.Marshal(table)
	}
	return nil
}

// Reserve the result with the log. Reconnecting cannot reroll a cast.
func (r fishingRules) draw(distance int, roll func(int) int) fishResult {
	total := 0
	for _, f := range r.Species {
		total += f.Weight
	}
	choice := roll(total)
	for _, f := range r.Species {
		choice -= f.Weight
		if choice >= 0 {
			continue
		}
		d := r.Distances[distance-1]
		grade := 1
		if n := roll(100); n < d.Gold {
			grade = 3
		} else if n < d.Gold+d.Silver {
			grade = 2
		}
		low, high := 100*f.Min, 100*f.Max
		span := (high - low) / 3
		start := low + (grade-1)*span
		if grade < 3 {
			high = start + span - 1
		}
		return fishResult{f.ID, grade, start + roll(high-start+1)}
	}
	panic("empty fishing pool")
}
func (r fishingRules) reserve(t castTerms) castTerms {
	t.Outcomes = []fishResult{r.draw(t.Distance, rand.IntN)}
	return t
}
