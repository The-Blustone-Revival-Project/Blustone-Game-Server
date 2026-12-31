// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"blustone-game-server/internal/stages"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStageBalanceDelivery(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, balance.Defaults); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "stage-balance.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var table stages.Table
	if err = json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	table.Abyss["Z901"] = []int{2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000}
	r := table.Search["s_02_01"]
	r.Power = 2468
	r.Waves[0].HP = 321
	table.Search["s_02_01"] = r
	table.Mirage[0] = stages.Floor{Rank: 4, Balance: []int{4100, 4200, 4300}}
	raw, err = json.Marshal(table)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORLD_BALANCE_DIR", dir)
	s := server(t, ":memory:")
	powers := map[string]float64{}
	for _, raw := range call(t, s, "/reference/GetStage", 42, 1).([]any) {
		row := raw.(Object)
		powers[row["id"].(string)] = row["power"].(float64)
	}
	if powers["a_02_08"] != 9000 || powers["s_02_01"] != 2468 {
		t.Fatal("wrong stage power")
	}
	matched := false
	for _, offer := range s.searches {
		if offer.Stage != "s_02_01" {
			continue
		}
		matched = true
		run := searchRun{Terms: offer}
		wave := run.beginReceipt(nil).Data.(Object)["wave_info"].([]Object)[0]
		if offer.Power != 2468 || wave["enemy_hp_per"] != 321 {
			t.Fatal("stale search terms")
		}
	}
	if !matched {
		t.Fatal("missing Search tier")
	}
	m := Mirage{State: 1, Floor: 1, Stair: 1}
	m.startStage()
	if s.ruins.board(1)["list"].([]Object)[1]["balance"] != 4200 || s.ruins.enemies(m)[0]["rank"] != 4 {
		t.Fatal("stale Mirage data")
	}
}
