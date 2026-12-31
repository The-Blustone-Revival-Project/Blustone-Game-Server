// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestEnemyPowerShares(t *testing.T) {
	for _, tc := range []struct {
		total int
		want  []int
	}{
		{1, []int{1}},
		{157000, []int{18149, 35231, 103620}},
		{1600, []int{21, 42, 122, 359, 1056}},
		{101, []int{1, 3, 8, 22, 67}},
	} {
		got, err := enemyPowers(tc.total, len(tc.want), 66)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatal(tc, got, err)
		}
	}
	if _, err := enemyPowers(10, 5, 66); err == nil {
		t.Fatal("zero power enemy")
	}
	if _, err := enemyPowers(2, 2, 66); err == nil {
		t.Fatal("tied enemies")
	}
	if got, err := enemyPowers(100, 3, 60); err != nil || !slices.Equal(got, []int{16, 24, 60}) {
		t.Fatal("custom percentage", got, err)
	}
}

func TestCruiseEnemyDelivery(t *testing.T) {
	for _, profile := range []string{"classic", "playtest"} {
		t.Run(profile, func(t *testing.T) {
			t.Setenv("WORLD_CRUISE_PROFILE", profile)
			checkEnemyDelivery(t, profile)
		})
	}
}

func checkEnemyDelivery(t *testing.T, profile string) {
	s := server(t, ":memory:")
	stages := call(t, s, "/reference/GetStage", 42, 1).([]any)
	seen := map[string]bool{}
	roles := map[int]bool{}
	for i, raw := range stages {
		stage := raw.(Object)
		id := stage["id"].(string)
		if i >= stageCount+tutorialLinks && !strings.HasPrefix(id, "a_") {
			continue
		}
		if profile == "playtest" && (i < 40 || i >= stageCount && i < cruiseLinks) {
			enc := call(t, s, "/reference/GetTargetStageMonster", 42, 1, "stage_id", id).(Object)[id].(Object)
			ref := enc["wave_list"].([]any)[0].([]any)[0].(Object)["ref_id"].(string)
			list, _ := json.Marshal([]string{ref})
			m := call(t, s, "/reference/GetMonster", 42, 1, "list", string(list)).(Object)[ref].(Object)
			if m["power"] != nil || (i == 0 || i == stageCount) && (m["hp"] != "100" || m["atk"] != "10" || m["def"] != "5") {
				t.Fatal("altered tutorial", id, m)
			}
			continue
		}
		if stage["enemy_hp_per"] != 100.0 || stage["enemy_atk_per"] != 100.0 {
			t.Fatal(id, "double scaling")
		}
		enc := call(t, s, "/reference/GetTargetStageMonster", 42, 1, "stage_id", id).(Object)[id].(Object)
		var ids []string
		for _, group := range enc["wave_list"].([]any) {
			for _, unit := range group.([]any) {
				ref := unit.(Object)["ref_id"].(string)
				if seen[ref] {
					t.Fatal(id, "shared monster", ref)
				}
				seen[ref] = true
				ids = append(ids, ref)
			}
		}
		list, _ := json.Marshal(ids)
		monsters := call(t, s, "/reference/GetMonster", 42, 1, "list", string(list)).(Object)
		if len(monsters) != len(ids) {
			t.Fatal(id, "wrong monster response size")
		}
		for _, ref := range enc["show_thumbnail"].([]any) {
			if monsters[ref.(string)] == nil {
				t.Fatal(id, "unresolved preview", ref)
			}
		}
		remaining := int(stage["power"].(float64))
		if profile == "playtest" {
			if want := map[int]int{40: 2400, 465: 11473, 500: 11550}[i+1]; want != 0 && remaining != want {
				t.Fatal(id, remaining, want)
			}
			if i == 464 && len(ids) != 3 {
				t.Fatal("unexpected Area 465 lineup")
			}
		}
		later := remaining + 1
		for i := len(ids) - 1; i >= 0; i-- {
			m := monsters[ids[i]].(Object)
			role := int(m["role"].(float64))
			roles[role] = true
			if m["res_prefix"] == "C046" && role != 2 || m["res_prefix"] == "C017" && role != 1 {
				t.Fatal("hunter role", m)
			}
			stat := func(k string) float32 {
				n, err := strconv.Atoi(m[k].(string))
				if err != nil {
					t.Fatal(id, k, err)
				}
				return float32(n)
			}
			row := map[string]float32{}
			for _, key := range []string{"crt_chance", "crt_dmg", "block_chance", "block_dec_dmg"} {
				row[key] = stat(key)
			}
			got := int(combatPower(int(m["rank"].(float64)), [5]int{}, row, stat("hp"), stat("atk"), stat("def")))
			want := remaining
			if i > 0 {
				want = (remaining*66 + 50) / 100
			}
			if got != want || m["power"] != float64(want) || got < 1 || got >= later {
				t.Fatal(id, ids[i], got, want)
			}
			if profile == "playtest" && id == "n_47_05" && i == 2 && got != 7572 {
				t.Fatal("Harley", got)
			}
			later = got
			remaining -= got
		}
		if remaining != 0 {
			t.Fatal(id, "unallocated power", remaining)
		}
	}
	if len(roles) != 4 {
		t.Fatal("missing encounter categories", roles)
	}
	// The bootstrap monster remains available independently of Cruise.
	base := call(t, s, "/reference/GetMonster", 42, 1, "list", `["M001"]`).(Object)
	if base["M001"].(Object)["power"] != nil {
		t.Fatal("changed shared template")
	}
}

func TestCruiseEnemyProfiles(t *testing.T) {
	var rules cruiseEnemyRules
	raw, err := balance.Defaults.ReadFile("cruise-enemies.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &rules); err != nil {
		t.Fatal(err)
	}
	if err = rules.validate(); err != nil {
		t.Fatal(err)
	}
	rules.hunters = map[string]int{"C046": 2}
	attacks, defenses := [5]int{}, [5]int{}
	for role := 1; role <= 4; role++ {
		m := Object{"rank": 5.0, "role": float64(role), "res_prefix": "M001", "hp": "2000", "atk": "270", "def": "223"}
		if role == 2 {
			m["res_prefix"] = "C046"
			m["role"] = 1.0
		}
		profile, err := rules.profile(m)
		if err != nil || m["role"] != role {
			t.Fatal(role, m, err)
		}
		if err := tuneEnemy(m, 10000, profile); err != nil {
			t.Fatal(err)
		}
		attacks[role], _ = strconv.Atoi(m["atk"].(string))
		defenses[role], _ = strconv.Atoi(m["def"].(string))
	}
	if !(attacks[3] > attacks[1] && attacks[1] > attacks[4] && defenses[2] > defenses[4] && defenses[4] > defenses[1]) {
		t.Fatal(attacks, defenses)
	}
	rules.Beasts["M001"] = "unknown"
	if rules.validate() == nil {
		t.Fatal("unknown category accepted")
	}
	delete(rules.Beasts, "M001")
	delete(rules.Profiles, "gunner")
	if rules.validate() == nil {
		t.Fatal("missing profile accepted")
	}
}
