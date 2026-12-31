// SPDX-License-Identifier: GPL-3.0-only
package stagegen

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"blustone-game-server/internal/stages"
)

const profiles = "config/stage-profiles"

type profile struct {
	Cruise     curve      `json:"cruise"`
	Modes      *estimates `json:"modes,omitempty"`
	CruiseOnly bool       `json:"cruise_only,omitempty"`
}

func validSample(o sample) bool {
	if strings.TrimSpace(o.Source) == "" {
		return false
	}
	if o.Mode == "mirage" {
		return o.Stage >= 1 && o.Stage <= stages.Floors && o.Stair >= 1 && o.Stair <= stages.Stairs(o.Stage) && o.Power == 0 && o.Balance > 0 && o.Balance <= math.MaxInt32
	}
	if o.Power < 1 || o.Power > math.MaxInt32 || o.Stair != 0 || o.Balance != 0 {
		return false
	}
	switch o.Mode {
	case "cruise":
		return o.Stage >= 1 && o.Stage <= last
	case "search":
		return o.Stage >= 0 && o.Stage < len(stages.Searches)
	default:
		return slices.Contains(stages.Maps, o.Mode) && o.Stage >= 1 && o.Stage <= 8
	}
}

// Recording facts never reads a tuning profile or publishes an encounter.
func record(o sample) error {
	if !validSample(o) {
		return fmt.Errorf("invalid observation for %s stage %d", o.Mode, o.Stage)
	}
	var e evidence
	var m modeLedger
	path, src := ledger, any(&e)
	if o.Mode == "cruise" {
		if err := load(path, &e); err != nil {
			return err
		}
		if err := e.add(observation{point{o.Stage, o.Power}, o.Source}); err != nil {
			return err
		}
	} else {
		path, src = modesFile, &m
		if err := load(path, &m); err != nil {
			return err
		}
		if err := m.add(o); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return err
	}
	if err = save(path, raw, false); err != nil {
		return err
	}
	fmt.Printf("Recorded in %s. Stage tables unchanged.\n", path)
	return nil
}

// Classic is the only profile that incorporates historical observations.
func classic(root string) (profile, error) {
	var p profile
	var e evidence
	var m modeLedger
	if err := load(filepath.Join(root, profiles, "classic.json"), &p); err != nil {
		return p, err
	}
	if err := load(filepath.Join(root, ledger), &e); err != nil {
		return p, err
	}
	if err := load(filepath.Join(root, modesFile), &m); err != nil {
		return p, err
	}
	if p.CruiseOnly || p.Modes == nil {
		return p, fmt.Errorf("Classic requires all modes")
	}
	if len(p.Cruise.Milestones) != 1 || p.Cruise.Milestones[0].Stage != last {
		return p, fmt.Errorf("Classic needs one provisional end point at stage %d", last)
	}
	e.Opening = p.Cruise.Opening
	e.Final = p.Cruise.Milestones[0].Power
	c, err := e.build()
	if err != nil {
		return p, err
	}
	p.Cruise = c
	for _, o := range m.Observations {
		if o.Mode == "cruise" || !validSample(o) {
			return p, fmt.Errorf("invalid observation in %s", modesFile)
		}
		o.Source = ""
		p.Modes.Overrides = append(p.Modes.Overrides, o)
	}
	return p, nil
}

func generate(name string, initProfile, check bool) error {
	if !regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$").MatchString(name) {
		return fmt.Errorf("use a lowercase profile name without paths")
	}
	path := filepath.Join(profiles, name+".json")
	dest := filepath.Dir(output)
	var p profile
	var err error
	if initProfile {
		if check || name == "classic" {
			return fmt.Errorf("use -init with a new profile name only")
		}
		p, err = classic(".")
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(append(raw, '\n'))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Printf("Created %s. Edit it and rebuild with -profile %s.\n", path, name)
		return nil
	}
	if name == "classic" {
		p, err = classic(".")
	} else {
		dest = filepath.Join(".local", "stage-profiles", name)
		err = load(path, &p)
	}
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(p.Cruise, "", "  ")
	if err != nil {
		return err
	}
	if p.CruiseOnly {
		if p.Modes != nil {
			return fmt.Errorf("cruise_only profile cannot specify other modes")
		}
		extra, err := os.ReadFile(tableFile)
		if err != nil {
			return err
		}
		if err = validate(data, extra, filepath.Dir(output), true); err != nil {
			return fmt.Errorf("validate %s: %w", name, err)
		}
		dest = filepath.Join(filepath.Dir(output), "curves", name+".json")
		if !check {
			if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
		}
		if err = save(dest, data, check); err != nil {
			return err
		}
		fmt.Printf("Verified %d Cruise stages in %s.\n", last, dest)
		return nil
	}
	if p.Modes == nil {
		return fmt.Errorf("missing modes in %s", path)
	}
	t, err := p.Modes.build()
	if err != nil {
		return err
	}
	extra := tableJSON(t)
	if err = validate(data, extra, dest, check); err != nil {
		return fmt.Errorf("validate %s: %w", name, err)
	}
	if err = save(filepath.Join(dest, filepath.Base(output)), data, check); err != nil {
		return err
	}
	if err = save(filepath.Join(dest, filepath.Base(tableFile)), extra, check); err != nil {
		return err
	}
	fmt.Printf("Verified %s with %d Cruise stages, %d Abyss maps, %d Search tiers and %d Mirage floors in %s.\n", name, last, len(t.Abyss), len(t.Search), len(t.Mirage), dest)
	return nil
}
