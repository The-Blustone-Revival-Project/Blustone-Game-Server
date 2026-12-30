// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"strings"
)

func awakenedAlias(id string) bool {
	base, step, ok := strings.Cut(id, "_")
	return ok && len(base) == 3 && step != "" && strings.Trim(base+step, "0123456789") == ""
}

// Awakening is an instance step on a base hunter. The resource export also
// contains NNN_step display aliases and synthetic one-trace items. Strip both
// before building any indexes (including owner supplies) or publishing refs.
// Keep the base card's complete stat array, including its awakened ranks.
func filterAwakenedAliases(name string, data []byte) ([]byte, error) {
	var items map[string]json.RawMessage
	if name == "GetItem" {
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, err
		}
		data = items["item"]
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	kept := rows[:0]
	for _, row := range rows {
		var key struct {
			ID      string
			UseType int `json:"use_type"`
			Effect  json.RawMessage
		}
		if err := json.Unmarshal(row, &key); err != nil {
			return nil, err
		}
		if items != nil {
			if key.UseType != 3 {
				kept = append(kept, row)
				continue
			}
			if err := json.Unmarshal(key.Effect, &key.ID); err != nil {
				return nil, err
			}
		}
		if awakenedAlias(key.ID) {
			continue
		}
		kept = append(kept, row)
	}
	raw, err := json.Marshal(kept)
	if err != nil || items == nil {
		return raw, err
	}
	items["item"] = raw
	return json.Marshal(items)
}

type startingStats struct{ HP, Atk, Def int }

type birthRule struct {
	Rank     int
	Fallback string
	LevelOne *startingStats `json:"level_one"`
	NextRank *startingStats `json:"next_rank"`
}

// The first ordinary stat row determines the base rank for both the client
// and readHunterStats. Keep lower historical rows last for existing saves.
func (s *Server) applyBirthRanks(rules map[string]birthRule) error {
	const path = "/reference/GetCard"
	raw, ok := s.refs[path]
	if !ok {
		return nil
	} // isolated balance validation without a catalog
	var cards []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cards); err != nil {
		return err
	}
	type curve struct {
		card     map[string]json.RawMessage
		ordinary [6]json.RawMessage
		awakened []json.RawMessage
	}
	needed := map[string]*curve{}
	for id, rule := range rules {
		if len(id) != 3 || rule.Rank < 1 || rule.Rank > 4 {
			return fmt.Errorf("invalid birth rank for %s", id)
		}
		needed[id] = nil
		if rule.Fallback != "" {
			needed[rule.Fallback] = nil
		}
	}
	for _, c := range cards {
		var id string
		if err := json.Unmarshal(c["id"], &id); err != nil {
			return err
		}
		if _, ok := needed[id]; !ok {
			continue
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(c["stat"], &rows); err != nil {
			return err
		}
		v := &curve{card: c}
		needed[id] = v
		for _, raw := range rows {
			var r struct {
				Rank int
				Step int `json:"awk_step"`
			}
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
			if r.Step != 0 {
				v.awakened = append(v.awakened, raw)
				continue
			}
			if r.Rank < 1 || r.Rank > 5 || v.ordinary[r.Rank] != nil {
				return fmt.Errorf("invalid stat rank for %s", id)
			}
			v.ordinary[r.Rank] = raw
		}
	}
	for id, v := range needed {
		if v == nil || v.ordinary[5] == nil {
			return fmt.Errorf("missing ordinary hunter %s", id)
		}
	}
	for id, rule := range rules {
		v := needed[id]
		var rows []json.RawMessage
		for rank := rule.Rank; rank <= 5; rank++ {
			row := v.ordinary[rank]
			if row == nil && rule.Fallback != "" {
				row = needed[rule.Fallback].ordinary[rank]
			}
			if row == nil {
				return fmt.Errorf("missing rank %d stats for %s", rank, id)
			}
			var base *startingStats
			switch rank {
			case rule.Rank:
				base = rule.LevelOne
			case rule.Rank + 1:
				base = rule.NextRank
			}
			if base != nil {
				var values Object
				if err := json.Unmarshal(row, &values); err != nil {
					return err
				}
				for key, n := range map[string]int{"hp": base.HP, "atk": base.Atk, "def": base.Def} {
					var growth int
					if _, err := fmt.Sscan(fmt.Sprint(values[key+"_up"]), &growth); err != nil || n <= growth || n > 100000 {
						return fmt.Errorf("invalid %s level one %s", id, key)
					}
					values[key] = fmt.Sprint(n - growth)
				}
				row, _ = json.Marshal(values)
			}
			rows = append(rows, row)
		}
		rows = append(rows, v.awakened...)
		for _, row := range v.ordinary[1:rule.Rank] {
			if row != nil {
				rows = append(rows, row)
			}
		}
		v.card["stat"], _ = json.Marshal(rows)
	}
	data, err := json.Marshal(cards)
	if err != nil {
		return err
	}
	s.refs[path] = data
	s.birth = map[string]int{}
	s.strength, err = readHunterStats(data, s.birth)
	return err
}
