// SPDX-License-Identifier: GPL-3.0-only
package stagegen

import (
	"blustone-game-server/internal/stages"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

const modesFile = "references/stage-evidence.json"
const tableFile = "config/balance/stage-balance.json"

type sample struct {
	Mode    string `json:"mode"`
	Stage   int    `json:"stage"`
	Power   int    `json:"power,omitempty"`
	Stair   int    `json:"stair,omitempty"`
	Balance int    `json:"balance,omitempty"`
	Source  string `json:"source"`
}

type estimates struct {
	Abyss  []int                    `json:"abyss"`
	Search map[string]stages.Search `json:"search"`
	Mirage struct {
		First         int `json:"first"`
		PerFloor      int `json:"per_floor"`
		PerStair      int `json:"per_stair"`
		FloorsPerRank int `json:"floors_per_rank"`
	} `json:"mirage"`
	Observations []sample `json:"observations"`
}

func (e *estimates) add(o sample) error {
	for _, v := range e.Observations {
		if v.Mode == o.Mode && v.Stage == o.Stage && v.Stair == o.Stair {
			if v.Power == o.Power && v.Balance == o.Balance {
				return nil
			}
			return fmt.Errorf("conflicting observation for %s stage %d stair %d, see %s", o.Mode, o.Stage, o.Stair, modesFile)
		}
	}
	e.Observations = append(e.Observations, o)
	return nil
}

// Preserve unobserved estimates unless an exact value would break the
// ordering within this map or floor. Never adjust an observation.
func pin(values []int, at, value int, fixed []bool) error {
	if at < 0 || at >= len(values) || fixed[at] || value <= 0 || value > math.MaxInt32 {
		return fmt.Errorf("invalid or duplicate observation")
	}
	values[at] = value
	fixed[at] = true
	for i, v := range values {
		next := v
		if i < at {
			next = min(v, value-(at-i))
		}
		if i > at {
			next = max(v, value+(i-at))
		}
		if fixed[i] && next != v {
			return fmt.Errorf("inconsistent progression")
		}
		values[i] = next
	}
	return nil
}

func (e estimates) build() (stages.Table, error) {
	t := stages.Table{Abyss: map[string][]int{}, Search: map[string]stages.Search{}}
	m := e.Mirage
	if len(e.Abyss) != 8 || min(m.First, m.PerStair, m.FloorsPerRank) < 1 || m.PerFloor < 0 || max(m.First, m.PerStair, m.PerFloor) > math.MaxInt32 {
		return t, fmt.Errorf("invalid stage estimates")
	}
	seen := map[string][]bool{}
	for _, id := range stages.Maps {
		t.Abyss[id] = slices.Clone(e.Abyss)
		seen[id] = make([]bool, len(e.Abyss))
	}
	for k, v := range e.Search {
		t.Search[k] = v
	}
	floors := make([][]bool, stages.Floors)
	for i := range stages.Floors {
		f := stages.Floor{Rank: min(5, 3+i/m.FloorsPerRank)}
		for j := range stages.Stairs(i + 1) {
			f.Balance = append(f.Balance, m.First+i*m.PerFloor+j*m.PerStair)
		}
		t.Mirage = append(t.Mirage, f)
		floors[i] = make([]bool, len(f.Balance))
	}
	if err := t.Validate(); err != nil {
		return t, err
	}
	searchSeen := map[int]bool{}
	for _, o := range e.Observations {
		if strings.TrimSpace(o.Source) == "" {
			return t, fmt.Errorf("missing source for %s", o.Mode)
		}
		if o.Mode == "mirage" {
			if o.Stage < 1 || o.Stage > stages.Floors || o.Power != 0 {
				return t, fmt.Errorf("expected Mirage floor, stair and balance")
			}
			if err := pin(t.Mirage[o.Stage-1].Balance, o.Stair-1, o.Balance, floors[o.Stage-1]); err != nil {
				return t, fmt.Errorf("floor %d stair %d: %w", o.Stage, o.Stair, err)
			}
			continue
		}
		if o.Balance != 0 || o.Stair != 0 || o.Power <= 0 {
			return t, fmt.Errorf("expected stage and power for %s", o.Mode)
		}
		if o.Mode == "search" {
			if o.Stage < 0 || o.Stage >= len(stages.Searches) || searchSeen[o.Stage] {
				return t, fmt.Errorf("invalid or duplicate search tier %d", o.Stage)
			}
			searchSeen[o.Stage] = true
			id := stages.Searches[o.Stage]
			r := t.Search[id]
			r.Power = o.Power
			t.Search[id] = r
		} else if err := pin(t.Abyss[o.Mode], o.Stage-1, o.Power, seen[o.Mode]); err != nil {
			return t, fmt.Errorf("%s stage %d: %w", o.Mode, o.Stage, err)
		}
	}
	return t, t.Validate()
}

// Keep one line per floor so a single observation produces a small diff.
func tableJSON(t stages.Table) []byte {
	var b bytes.Buffer
	b.WriteString("{\n")
	for _, part := range []struct {
		name  string
		value any
	}{{"abyss", t.Abyss}, {"search", t.Search}} {
		raw, _ := json.Marshal(part.value)
		fmt.Fprintf(&b, "  %q: %s,\n", part.name, raw)
	}
	b.WriteString("  \"mirage\": [\n")
	for i, f := range t.Mirage {
		if i > 0 {
			b.WriteString(",\n")
		}
		raw, _ := json.Marshal(f)
		fmt.Fprintf(&b, "    %s", raw)
	}
	b.WriteString("\n  ]\n}")
	return b.Bytes()
}
