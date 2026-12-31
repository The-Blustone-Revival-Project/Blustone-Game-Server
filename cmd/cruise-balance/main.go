// SPDX-License-Identifier: GPL-3.0-only
// Command cruise-balance rebuilds the shared Cruise power curve from observations.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"blustone-game-server/config/balance"
	"blustone-game-server/internal/world"
)

const (
	ledger = "references/cruise-power-evidence.json"
	output = "config/balance/cruise-power.json"
	last   = 500
)

type point struct {
	Stage int `json:"stage"`
	Power int `json:"power"`
}
type observation struct {
	point
	Source string `json:"source"`
}
type evidence struct {
	Opening      []int         `json:"provisional_opening"`
	Final        int           `json:"provisional_final_power"`
	Observations []observation `json:"observations"`
}
type curve struct {
	Opening    []int   `json:"opening"`
	Milestones []point `json:"milestones"`
}

func (e *evidence) add(o observation) error {
	for _, old := range e.Observations {
		if old.Stage == o.Stage {
			if old.Power == o.Power {
				return nil
			}
			return fmt.Errorf("stage %d already recorded at %d (%s), review %s", o.Stage, old.Power, old.Source, ledger)
		}
	}
	e.Observations = append(e.Observations, o)
	return nil
}

func (e evidence) build() (curve, error) {
	var c curve
	if len(e.Opening) == 0 || len(e.Opening) >= last || len(e.Observations) == 0 || e.Final < last || e.Final > math.MaxInt32 {
		return c, fmt.Errorf("invalid provisional range or missing observations")
	}
	slices.SortFunc(e.Observations, func(a, b observation) int { return a.Stage - b.Stage })
	prev := point{}
	for _, o := range e.Observations {
		if o.Stage <= prev.Stage || o.Stage > last || o.Power < o.Stage || o.Power > math.MaxInt32-(last-o.Stage) || o.Power-prev.Power < o.Stage-prev.Stage || strings.TrimSpace(o.Source) == "" {
			return c, fmt.Errorf("invalid or conflicting observation at stage %d after stage %d", o.Stage, prev.Stage)
		}
		if o.Stage > len(e.Opening) {
			c.Milestones = append(c.Milestones, o.point)
		}
		prev = o.point
	}
	// Keep each opening estimate as close as possible to its old value while
	// leaving at least one point per stage up to the next confirmed value.
	c.Opening = slices.Clone(e.Opening)
	low, next := 0, 0
	for i, p := range c.Opening {
		if p <= 0 || p > math.MaxInt32 || i > 0 && p <= e.Opening[i-1] {
			return c, fmt.Errorf("invalid provisional stage %d", i+1)
		}
		stage := i + 1
		high := math.MaxInt32 - (last - stage)
		if next < len(e.Observations) {
			o := e.Observations[next]
			high = o.Power - (o.Stage - stage)
			if o.Stage == stage {
				p = o.Power
				next++
			}
		}
		low = min(high, max(low+1, p))
		c.Opening[i] = low
	}
	if prev.Stage < last {
		end := max(e.Final, prev.Power+(last-prev.Stage), low+(last-len(c.Opening)))
		c.Milestones = append(c.Milestones, point{last, end})
	}
	return c, nil
}

// Validate the candidate using the actual server startup path without a player store.
func validate(data []byte) error {
	dir, err := os.MkdirTemp("", "cruise-balance-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err = os.CopyFS(dir, balance.Defaults); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, filepath.Base(output)), data, 0644); err != nil {
		return err
	}
	if err = os.Setenv("WORLD_BALANCE_DIR", dir); err != nil {
		return err
	}
	var server world.Server
	return server.Load("references/contracts.snapshot.json", ".local/reference")
}

func save(path string, data []byte, check bool) error {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var a, b bytes.Buffer
	if json.Compact(&a, old) == nil && json.Compact(&b, data) == nil && bytes.Equal(a.Bytes(), b.Bytes()) {
		return nil
	}
	if check {
		return fmt.Errorf("%s is stale, run go run ./cmd/cruise-balance", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".cruise-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Chmod(f.Name(), 0644); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func run() error {
	var o observation
	flag.IntVar(&o.Stage, "stage", 0, "observed area number (1-500)")
	flag.IntVar(&o.Power, "power", 0, "combined opponent strength")
	flag.StringVar(&o.Source, "source", "", "evidence description")
	check := flag.Bool("check", false, "validate without writing")
	flag.Parse()
	add := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name != "check" {
			add = true
		}
	})
	if flag.NArg() != 0 || add && (*check || o.Stage <= 0 || o.Power <= 0 || strings.TrimSpace(o.Source) == "") {
		return fmt.Errorf("use -stage, -power and -source together, or -check alone")
	}
	raw, err := os.ReadFile(ledger)
	if err != nil {
		return err
	}
	var e evidence
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) {
		return fmt.Errorf("invalid JSON in %s", ledger)
	}
	if err = dec.Decode(&e); err != nil {
		return err
	}
	if add {
		if err = e.add(o); err != nil {
			return err
		}
	}
	c, err := e.build()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err = validate(data); err != nil {
		return fmt.Errorf("validate using local game references: %w", err)
	}
	if add {
		updated, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			return err
		}
		if err = save(ledger, updated, false); err != nil {
			return err
		}
	}
	if err = save(output, data, *check); err != nil {
		return err
	}
	fmt.Printf("Verified %d stages against %d observations. Final team power %d.\n", last, len(e.Observations), c.Milestones[len(c.Milestones)-1].Power)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
