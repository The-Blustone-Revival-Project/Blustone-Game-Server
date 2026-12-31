// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func checkCruisePower(t *testing.T, powers []int) {
	t.Helper()
	raw, err := os.ReadFile("../../references/cruise-power-evidence.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct{ Observations []cruisePowerPoint }
	if err := json.Unmarshal(raw, &evidence); err != nil {
		t.Fatal(err)
	}
	if len(evidence.Observations) == 0 {
		t.Fatal("missing Cruise evidence")
	}
	for _, ref := range evidence.Observations {
		if ref.Stage < 1 || ref.Stage > stageCount {
			t.Fatal("invalid observed stage", ref.Stage)
		}
	}
	if len(powers) != stageCount {
		t.Fatalf("got %d powers", len(powers))
	}
	for i, p := range powers {
		stage := i + 1
		if p <= 0 || i > 0 && p <= powers[i-1] {
			t.Fatalf("power must increase at stage %d, got %d", stage, p)
		}
		for _, ref := range evidence.Observations {
			if stage < ref.Stage && p >= ref.Power || stage == ref.Stage && p != ref.Power || stage > ref.Stage && p <= ref.Power {
				t.Fatalf("stage %d power %d conflicts with observed stage %d power %d", stage, p, ref.Stage, ref.Power)
			}
		}
	}
}

func TestCruisePowerDefaults(t *testing.T) {
	raw, err := balance.Defaults.ReadFile("cruise-power.json")
	if err != nil {
		t.Fatal(err)
	}
	var curve cruisePowerCurve
	if err := json.Unmarshal(raw, &curve); err != nil {
		t.Fatal(err)
	}
	powers, err := curve.compile()
	if err != nil {
		t.Fatal(err)
	}
	checkCruisePower(t, powers)
}

func TestCruisePowerPublished(t *testing.T) {
	// Historical observations constrain only the embedded Classic profile.
	t.Setenv("WORLD_BALANCE_DIR", "")
	t.Setenv("WORLD_CRUISE_PROFILE", "classic")
	s := server(t, ":memory:")
	stages := call(t, s, "/reference/GetStage", 42, 1).([]any)
	powers := make([]int, stageCount)
	for i := range powers {
		row := stages[i].(Object)
		if row["id"] != stageID(i+1) {
			t.Fatal("unexpected stage", row["id"])
		}
		powers[i] = int(row["power"].(float64))
		if i < tutorialLinks && stages[stageCount+i].(Object)["power"] != row["power"] {
			t.Fatal("guided stage mismatch", i+1)
		}
	}
	checkCruisePower(t, powers)
}

func TestCruisePowerInterpolation(t *testing.T) {
	c := cruisePowerCurve{false, []int{5}, []cruisePowerPoint{{4, 10}, {500, 506}}}
	p, err := c.compile()
	if err != nil || p[0] != 5 || p[1] != 7 || p[2] != 8 || p[3] != 10 || p[499] != 506 {
		t.Fatal(p, err)
	}
	for _, bad := range []cruisePowerCurve{
		{}, {false, []int{0}, c.Milestones}, {false, []int{5, 5}, c.Milestones},
		{false, c.Opening, []cruisePowerPoint{{1, 10}, {500, 600}}},
		{false, c.Opening, []cruisePowerPoint{{499, 600}}},
		{false, c.Opening, []cruisePowerPoint{{501, 600}}},
		{false, c.Opening, []cruisePowerPoint{{500, 503}}},
		{false, c.Opening, []cruisePowerPoint{{465, 157000}, {465, 159000}, {500, 168000}}},
		{false, c.Opening, []cruisePowerPoint{{465, 157000}, {500, 156999}}},
	} {
		if _, err := bad.compile(); err == nil {
			t.Fatal("accepted invalid curve", bad)
		}
	}
}

func TestCruiseProfileIsolation(t *testing.T) {
	classic := Server{refs: map[string]json.RawMessage{}}
	playtest := Server{refs: map[string]json.RawMessage{}}
	if err := classic.readBalanceProfile(balance.Defaults, "classic"); err != nil {
		t.Fatal(err)
	}
	if err := playtest.readBalanceProfile(balance.Defaults, "playtest"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(classic.balance, playtest.balance) || !reflect.DeepEqual(classic.ruins, playtest.ruins) {
		t.Fatal("unrelated settings changed")
	}
	if err := playtest.readBalanceProfile(balance.Defaults, "unknown"); err == nil {
		t.Fatal("unknown profile accepted")
	}
}
