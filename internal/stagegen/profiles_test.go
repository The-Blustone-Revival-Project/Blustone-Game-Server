// SPDX-License-Identifier: GPL-3.0-only
package stagegen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordAndFork(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{ledger, modesFile, filepath.Join(profiles, "classic.json")} {
		raw, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, path)
		if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(dst, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	// Recording requires neither generated tables nor a client reference export.
	if err := save(ledger, []byte(`{"observations":[]}`), false); err != nil {
		t.Fatal(err)
	}
	if err := save(modesFile, []byte(`{"observations":[]}`), false); err != nil {
		t.Fatal(err)
	}
	for _, o := range []sample{{Mode: "cruise", Stage: 465, Power: 157000, Source: "test"}, {Mode: "Z900", Stage: 2, Power: 2500, Source: "test"}} {
		if err := record(o); err != nil {
			t.Fatal(err)
		}
		if err := record(o); err != nil {
			t.Fatal(err)
		}
		o.Power++
		if err := record(o); err == nil {
			t.Fatal("overwrote conflicting observation")
		}
	}
	if err := generate("custom", true, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"custom", "classic", "../escape", "Classic"} {
		if err := generate(name, true, false); err == nil {
			t.Fatal("created", name)
		}
	}
	for _, path := range []string{output, tableFile} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected output", path)
		}
	}
	var p profile
	if err := load(filepath.Join(profiles, "custom.json"), &p); err != nil {
		t.Fatal(err)
	}
	if p.Cruise.Milestones[0] != (point{465, 157000}) || len(p.Modes.Overrides) != 1 || p.Modes.Overrides[0].Source != "" {
		t.Fatal("incorrect snapshot")
	}
}

func TestPlaytestCurve(t *testing.T) {
	var p profile
	if err := load("../../config/stage-profiles/playtest.json", &p); err != nil {
		t.Fatal(err)
	}
	if !p.CruiseOnly || p.Modes != nil {
		t.Fatal("playtest must only override Cruise")
	}
	raw, err := json.Marshal(p.Cruise)
	if err != nil {
		t.Fatal(err)
	}
	if err = save("../../config/balance/curves/playtest.json", raw, true); err != nil {
		t.Fatal(err)
	}
}
