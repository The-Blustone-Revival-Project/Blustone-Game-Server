// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

const (
	cavern          = "Z900" // first map, also the original single-map save
	abyssCount      = 5
	abyssStages     = 8
	maxAbyssEntries = 99

	abyssItemQuantity = 2 // provisional units per distinct material on victory
)

var abyssIDs = [abyssCount]string{cavern, "Z901", "Z902", "Z903", "Z904"}

func abyssStageID(area, slot int) string {
	return fmt.Sprintf("a_%02d_%02d", area+1, slot+1)
}

const abyssResetBenefit = "UPGRADE_NUMBER_ABYSS_RESET"
const maxAbyssBonus = 1

func abyssBonus(rank int) int {
	if rank >= 12 { // Guru 3, carried forward until better evidence is available.
		return maxAbyssBonus
	}
	return 0
}

type abyssPrice struct {
	Rupees int `json:"rupees"`
	Manda  int `json:"manda"`
}

func (m abyssRules) price(used int) abyssPrice {
	return m.prices[min(used, len(m.prices)-1)]
}

type abyssSetting struct {
	StageRupees []int        `json:"stage_rupees,omitempty"`
	Name        string       `json:"abyss"`
	Days        []string     `json:"days"`
	Fuel        int          `json:"fuel_cost"`
	Free        *int         `json:"free_entries"`
	Prices      []abyssPrice `json:"reset_prices"`
	Paid        *int         `json:"purchasable_entries"`
}

type abyssRules struct {
	payouts          [abyssStages]int
	days             [7]bool
	free, paid, fuel int
	prices           []abyssPrice
}

func (e *economy) configureAbysses(rows []abyssSetting) error {
	names := [abyssCount]string{"Cryogenic", "Electric", "Volcanic", "Golden", "Metron"}
	var seen [abyssCount]bool
	if len(rows) != abyssCount {
		return fmt.Errorf("abyss.json: expected one row per Abyss")
	}
	for _, r := range rows {
		i := slices.Index(names[:], r.Name)
		if i < 0 || seen[i] {
			return fmt.Errorf("abyss.json: unknown or repeated Abyss %q", r.Name)
		}
		seen[i] = true
		if r.Fuel < 1 || r.Fuel > 2147483647 {
			return fmt.Errorf("abyss.json: invalid fuel cost for %s", r.Name)
		}
		if len(r.Prices) == 0 || len(r.Prices) > maxAbyssEntries {
			return fmt.Errorf("abyss.json: invalid reset price count for %s", r.Name)
		}
		for _, price := range r.Prices {
			if price.Rupees < 1 || price.Rupees > 2147483647 || price.Manda < 1 || price.Manda > 2147483647 {
				return fmt.Errorf("abyss.json: invalid reset price for %s", r.Name)
			}
		}
		if r.Free == nil || r.Paid == nil || *r.Free < 0 || *r.Paid < 0 || *r.Free > maxAbyssEntries || *r.Paid > maxAbyssEntries || len(r.Days) == 0 {
			return fmt.Errorf("abyss.json: invalid daily limits or missing weekdays for %s", r.Name)
		}
		rules := abyssRules{free: *r.Free, paid: *r.Paid, prices: r.Prices, fuel: r.Fuel}
		if r.Name == "Golden" {
			if len(r.StageRupees) != abyssStages {
				return fmt.Errorf("abyss.json: Golden requires %d stage_rupees", abyssStages)
			}
			for slot, amount := range r.StageRupees {
				if amount < 1 || amount > 2147483647 {
					return fmt.Errorf("abyss.json: invalid Golden payout for stage %d", slot+1)
				}
				rules.payouts[slot] = amount
			}
		} else if r.StageRupees != nil {
			return fmt.Errorf("abyss.json: stage_rupees only applies to Golden")
		}
		for _, name := range r.Days {
			day := 0
			for day < 7 && time.Weekday(day).String() != name {
				day++
			}
			if day == 7 || rules.days[day] {
				return fmt.Errorf("abyss.json: invalid or repeated weekday %q for %s", name, r.Name)
			}
			rules.days[day] = true
		}
		e.abyss[i] = rules
	}
	return nil
}

type abyssMap struct {
	abyssRules
	stages [abyssStages]Stage
}

// Resolve the same tables we publish to the client. In particular, the
// selector's three icons, the stage's item list and the payout must agree.
func (s *Server) loadAbysses(world mapCatalog) error {
	type resetPrice struct {
		ID    string `json:"id"`
		Count int    `json:"cnt"`
		Kind  int    `json:"price_type"`
		Price int    `json:"price"`
	}
	var catalog struct {
		List []struct {
			ID     string `json:"id"`
			Area   string `json:"area_id"`
			Panel  string `json:"res_id"`
			Days   string `json:"valid_day"`
			Tries  int    `json:"try_cnt"`
			Resets int    `json:"reset_cnt"`
			First  string `json:"reward_id_1"`
			Second string `json:"reward_id_2"`
			Third  string `json:"reward_id_3"`
		} `json:"list"`
		Prices []resetPrice `json:"reset_price"`
	}
	if err := json.Unmarshal(s.refs["/reference/GetAbyss"], &catalog); err != nil {
		return err
	}
	if len(catalog.List) != abyssCount {
		return fmt.Errorf("expected %d Abyss maps", abyssCount)
	}
	// Stage contains only gameplay fields. Patch the raw client rows to retain
	// all other presentation data, including when using older local references.
	const path = "/reference/GetStage"
	var rows []json.RawMessage
	if err := json.Unmarshal(s.refs[path], &rows); err != nil || len(rows) != len(s.stages) {
		return fmt.Errorf("invalid stage reference for Abyss")
	}
	catalog.Prices = []resetPrice{}
	for i, id := range abyssIDs {
		area := world.Area[1+areaCount+i] // serial-zero tutorial and ordinary expedition maps
		if area.ID != id || area.Type != 3 || area.Serial != i || area.Background != fmt.Sprintf("ST90%dBG", i) {
			return fmt.Errorf("invalid Abyss layout for %s", id)
		}
		row := &catalog.List[i]
		if row.ID != id || row.Area != id || row.Panel == "" {
			return fmt.Errorf("inconsistent Abyss terms for %s", id)
		}
		m := abyssMap{abyssRules: s.balance.abyss[i]}
		var days []int
		for d, open := range m.days {
			if open {
				days = append(days, d)
			}
		}
		raw, _ := json.Marshal(days)
		row.Days, row.Tries, row.Resets = string(raw), m.free, m.paid
		for n := 1; m.paid > 0 && n <= m.paid+maxAbyssBonus; n++ {
			price := m.price(n - 1)
			catalog.Prices = append(catalog.Prices, resetPrice{id, n, 2, price.Rupees}, resetPrice{id, n, 1, price.Manda})
		}
		var items []string
		rupees := false
		for _, ref := range []string{row.First, row.Second, row.Third} {
			if _, ok := s.itemPrices[ref]; !ok {
				return fmt.Errorf("unknown Abyss reward %q for %s", ref, id)
			}
			if ref == "RP1" {
				rupees = true
			} else if !slices.Contains(items, ref) {
				items = append(items, ref)
			}
		}
		for slot := range m.stages {
			key := abyssStageID(i, slot)
			link := world.Stage[cruiseLinks+i*abyssStages+slot]
			if link.ID != key || link.Area != id || link.Serial != slot+1 {
				return fmt.Errorf("invalid Abyss link for %s", key)
			}
			pos := slices.IndexFunc(s.stages, func(st Stage) bool { return st.ID == key })
			if pos < stageCount || len(s.waves[key]) == 0 {
				return fmt.Errorf("missing Abyss stage or wave %s", key)
			}
			var rawStage map[string]json.RawMessage
			if err := json.Unmarshal(rows[pos], &rawStage); err != nil || rawStage == nil {
				return fmt.Errorf("invalid Abyss stage %s", key)
			}
			if rupees {
				s.stages[pos].Gold = m.payouts[slot]
				rawStage["gold"], _ = json.Marshal(m.payouts[slot])
			}
			rawStage["ap_cost"], _ = json.Marshal(m.fuel)
			rows[pos], _ = json.Marshal(rawStage)
			s.stages[pos].Cost = m.fuel
			stage := s.stages[pos]
			if stage.Cost <= 0 || stage.Gold != m.payouts[slot] || (stage.Gold > 0) != rupees || !slices.Equal(stage.Items, items) {
				return fmt.Errorf("inconsistent Abyss stage rewards for %s", key)
			}
			m.stages[slot] = stage
		}
		for tier := range 3 {
			chest := s.rewards.Chests[(areaCount+i)*3+tier]
			if chest.Area != id || chest.Count != 3*(tier+1) || chest.Gold < 0 || chest.Free < 0 {
				return fmt.Errorf("invalid Abyss chest for %s", id)
			}
		}
		s.abysses[i] = m
	}
	s.refs[path], _ = json.Marshal(rows)
	s.refs["/reference/GetAbyss"], _ = json.Marshal(catalog)
	return nil
}

func (m *abyssMap) slot(id string) int {
	return slices.IndexFunc(m.stages[:], func(st Stage) bool { return st.ID == id })
}
