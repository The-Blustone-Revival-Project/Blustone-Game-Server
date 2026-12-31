// SPDX-License-Identifier: GPL-3.0-only
// Package stagegen rebuilds encounter settings from observations.
package stagegen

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
	Opening      []int         `json:"-"`
	Final        int           `json:"-"`
	Observations []observation `json:"observations"`
}
type curve struct {
	PreserveTutorial bool    `json:"preserve_tutorial_stats,omitempty"`
	Opening          []int   `json:"opening"`
	Milestones       []point `json:"milestones"`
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
func validate(data, extra []byte, destination string, check bool) error {
	dir, err := os.MkdirTemp("", "cruise-balance-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files, err := balance.Defaults.ReadDir(".")
	if err != nil {
		return err
	}
	missing := map[string][]byte{}
	for _, file := range files {
		name := file.Name()
		if name == filepath.Base(output) || name == filepath.Base(tableFile) {
			continue
		}
		path := filepath.Join(destination, name)
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) && !check {
			raw, err = balance.Defaults.ReadFile(name)
			missing[path] = raw
		}
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, name), raw, 0644); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dir, filepath.Base(output)), data, 0644); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, filepath.Base(tableFile)), extra, 0644); err != nil {
		return err
	}
	// Always validate the candidate file, even in a shell configured for Test.
	if selected, ok := os.LookupEnv("WORLD_CRUISE_PROFILE"); ok {
		defer os.Setenv("WORLD_CRUISE_PROFILE", selected)
		if err = os.Unsetenv("WORLD_CRUISE_PROFILE"); err != nil {
			return err
		}
	}
	old, had := os.LookupEnv("WORLD_BALANCE_DIR")
	defer func() {
		if had {
			_ = os.Setenv("WORLD_BALANCE_DIR", old)
		} else {
			_ = os.Unsetenv("WORLD_BALANCE_DIR")
		}
	}()
	if err = os.Setenv("WORLD_BALANCE_DIR", dir); err != nil {
		return err
	}
	var server world.Server
	if err = server.Load("references/contracts.snapshot.json", ".local/reference"); err != nil {
		return err
	}
	if !check {
		if err = os.MkdirAll(destination, 0755); err != nil {
			return err
		}
		for path, raw := range missing {
			if err = os.WriteFile(path, raw, 0644); err != nil {
				return err
			}
		}
	}
	return nil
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
		return fmt.Errorf("%s is stale, rebuild the selected profile", path)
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

func load(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !json.Valid(raw) {
		return fmt.Errorf("invalid JSON in %s", path)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func run() error {
	var o sample
	flag.StringVar(&o.Mode, "mode", "cruise", "cruise, Z900 through Z904, search or mirage")
	flag.IntVar(&o.Stage, "stage", -1, "stage, search tier (0 for tutorial), or Mirage floor")
	flag.IntVar(&o.Stair, "stair", 0, "Mirage stair number")
	flag.IntVar(&o.Balance, "balance", 0, "Mirage stair balance")
	flag.IntVar(&o.Power, "power", 0, "opponent team power")
	flag.StringVar(&o.Source, "source", "", "evidence description")
	check := flag.Bool("check", false, "validate without writing")
	name := flag.String("profile", "classic", "stage profile name")
	initProfile := flag.Bool("init", false, "create an independent profile from Classic")
	flag.Parse()
	add := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name != "check" && f.Name != "profile" && f.Name != "init" {
			add = true
		}
	})
	if flag.NArg() != 0 || add && (*check || o.Stage < 0 || strings.TrimSpace(o.Source) == "") {
		return fmt.Errorf("provide stage, source and either power or Mirage stair and balance, or use -check alone")
	}
	if add {
		if *name != "classic" || *initProfile {
			return fmt.Errorf("observations belong to Classic only")
		}
		return record(o)
	}
	return generate(*name, *initProfile, *check)
}

func Main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
