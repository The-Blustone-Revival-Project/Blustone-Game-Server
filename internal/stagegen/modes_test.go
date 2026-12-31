// SPDX-License-Identifier: GPL-3.0-only
package stagegen

import "testing"

func TestStageTable(t *testing.T) {
	p, err := classic("../../")
	if err != nil {
		t.Fatal(err)
	}
	e := *p.Modes
	table, err := e.build()
	if err != nil {
		t.Fatal(err)
	}
	if err = save("../../"+tableFile, tableJSON(table), true); err != nil {
		t.Fatal(err)
	}
	e.Overrides = []sample{}
	base, err := e.build()
	if err != nil {
		t.Fatal(err)
	}
	var records modeLedger
	for _, o := range []sample{
		{Mode: "Z900", Stage: 3, Power: 4100, Source: "test"},
		{Mode: "search", Stage: 2, Power: 4123, Source: "test"},
		{Mode: "mirage", Stage: 250, Stair: 9, Balance: 30000, Source: "test"},
	} {
		if err = records.add(o); err != nil {
			t.Fatal(err)
		}
		if err = records.add(o); err != nil {
			t.Fatal(err)
		}
	}
	e.Overrides = records.Observations
	got, err := e.build()
	if err != nil {
		t.Fatal(err)
	}
	if got.Abyss["Z900"][2] != 4100 || got.Abyss["Z901"][2] != base.Abyss["Z901"][2] || got.Search["s_02_01"].Power != 4123 || got.Mirage[249].Balance[8] != 30000 {
		t.Fatal("observation applied to wrong encounter")
	}
	for _, o := range []sample{
		{Mode: "Z900", Stage: 4, Power: 4099, Source: "test"},
		{Mode: "Z905", Stage: 1, Power: 100, Source: "test"},
		{Mode: "search", Stage: 5, Power: 100, Source: "test"},
		{Mode: "mirage", Stage: 1, Stair: 4, Balance: 7000, Source: "test"},
		{Mode: "mirage", Stage: 1, Stair: 1, Power: 7000, Source: "test"},
	} {
		bad := e
		bad.Overrides = append(bad.Overrides, o)
		if _, err = bad.build(); err == nil {
			t.Fatal("accepted", o)
		}
	}
}
