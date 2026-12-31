// SPDX-License-Identifier: GPL-3.0-only
package stagegen

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestCommittedCurve(t *testing.T) {
	raw, err := os.ReadFile("../../" + ledger)
	if err != nil {
		t.Fatal(err)
	}
	var e evidence
	if err = json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	c, err := e.build()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = save("../../"+output, data, true); err != nil {
		t.Fatal(err)
	}
}

func TestRebuild(t *testing.T) {
	e := evidence{[]int{1, 10, 20, 30}, 1000, []observation{{point{490, 1200}, "late"}}}
	for _, p := range []point{{3, 7}, {3, 7}, {1, 5}, {50, 200}} {
		if err := e.add(observation{p, "test"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.Observations) != 4 {
		t.Fatal("duplicate evidence")
	}
	if e.add(observation{point{50, 201}, "conflict"}) == nil {
		t.Fatal("replaced evidence")
	}
	c, err := e.build()
	if err != nil || !slices.Equal(c.Opening, []int{5, 6, 7, 30}) || !slices.Equal(c.Milestones, []point{{50, 200}, {490, 1200}, {500, 1210}}) {
		t.Fatal(c, err)
	}
	if err = e.add(observation{point{500, 1234}, "final"}); err != nil {
		t.Fatal(err)
	}
	c, err = e.build()
	if err != nil || len(c.Milestones) != 3 || c.Milestones[2].Power != 1234 {
		t.Fatal(c, err)
	}
}

func TestInvalidObservation(t *testing.T) {
	for _, o := range []observation{
		{point{0, 10}, "test"}, {point{501, 5000}, "test"}, {point{200, 201}, " "},
		{point{100, 200}, "duplicate"}, {point{101, 199}, "decrease"}, {point{103, 202}, "too close"},
	} {
		e := evidence{[]int{1}, 1000, []observation{{point{100, 200}, "test"}, o}}
		if _, err := e.build(); err == nil {
			t.Fatal("accepted", o)
		}
	}
}
