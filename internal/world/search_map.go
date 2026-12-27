// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
)

type searchNode struct {
	Card string `json:"card_id"`
	Area string `json:"area_id"`
}

// The exporter supplies a wider catalog for recruitment and trace exchange.
// Project just the ordinary map once at startup. Leave event_ref untouched.
func (s *Server) loadSearchMap() error {
	var catalog struct {
		Ref    []Object        `json:"ref"`
		Events json.RawMessage `json:"event_ref"`
	}
	if err := json.Unmarshal(s.village.Explore, &catalog); err != nil {
		return err
	}
	byCard := make(map[string]Object, len(catalog.Ref))
	for _, row := range catalog.Ref {
		card, _ := row["target_card_id"].(string)
		if card == "" || byCard[card] != nil {
			return fmt.Errorf("missing or duplicate Search card %q", card)
		}
		byCard[card] = row
	}
	route := s.balance.searchRoute
	if len(route) != 30 {
		return fmt.Errorf("hunter-search.json: expected 30 positions, got %d", len(route))
	}
	targets := make(map[string]bool, len(route))
	pairs := make(map[string]string, len(route))
	previous := ""
	catalog.Ref = make([]Object, 0, len(route))
	for i, node := range route {
		card := node.Card
		if len(node.Area) != 4 || node.Area <= previous || node.Area < areaID(0) || node.Area > areaID(areaCount-1) {
			return fmt.Errorf("hunter-search.json: expected ascending cruise areas, got %q at position %d", node.Area, i+1)
		}
		previous = node.Area
		row := byCard[card]
		id, _ := row["id"].(string)
		offer, ok := s.searches[id]
		if !ok || id == "" || targets[id] || offer.CardID != card || (i == 0 && id != guideSearch) {
			return fmt.Errorf("missing or duplicate Search reference for card %q", card)
		}
		if row["target_stage_id"] != offer.Stage || row["cost"] != float64(offer.Cost) || row["max_play_cnt"] != float64(offer.Limit) {
			return fmt.Errorf("invalid Search target %q at position %d", card, i+1)
		}
		targets[id] = true
		pairs[node.Area] = id
		row["serial"] = i + 1
		catalog.Ref = append(catalog.Ref, row)
	}
	explore, err := json.Marshal(catalog)
	if err != nil {
		return err
	}
	if err := s.linkSearchAreas(pairs); err != nil {
		return err
	}
	s.village.Explore = explore
	s.searchTargets = targets
	return nil
}

// The list looks up each GetRef id through GetArea.explore_id. The client
// skips unpaired entries even when the map shows their portraits.
// loadMaps has validated the cruise order. Leave tutorial and abyss rows intact.
func (s *Server) linkSearchAreas(pairs map[string]string) error {
	const path = "/reference/GetArea"
	var data map[string]json.RawMessage
	if err := json.Unmarshal(s.refs[path], &data); err != nil {
		return err
	}
	var areas []map[string]json.RawMessage
	if err := json.Unmarshal(data["area"], &areas); err != nil {
		return err
	}
	if len(areas) <= areaCount {
		return fmt.Errorf("missing cruise areas for hunter search")
	}
	linked := 0
	for i, area := range areas[1 : areaCount+1] {
		id := pairs[areaID(i)]
		if id != "" {
			linked++
		}
		area["explore_id"], _ = json.Marshal(id)
	}
	if linked != len(pairs) {
		return fmt.Errorf("hunter-search.json: unknown cruise area")
	}
	raw, err := json.Marshal(areas)
	if err != nil {
		return err
	}
	data["area"] = raw
	result, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.refs[path] = result
	return nil
}
