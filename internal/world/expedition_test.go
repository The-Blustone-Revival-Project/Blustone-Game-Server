// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestExpeditionCatalog(t *testing.T) {
	db := filepath.Join(t.TempDir(), "expedition.db")
	s := server(t, db)
	opening(t, s, 15)
	// A full 500-stage sweep now takes more fuel than the level-up awards.
	if _, err := s.Store.apply(t.Context(), 15, func(p *Player, _ int64) Reply { p.AP += 6000; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	areas := call(t, s, "/reference/GetArea", 15, 1).(Object)["area"].([]any)
	if len(areas) != 1+50+abyssCount {
		t.Fatal("expected 50 destinations and a hidden tutorial")
	}
	seen := [3]map[string]bool{{}, {}, {}}

	for i := 0; i < areaCount; i++ {
		claim := func(tier, expected int) Object {
			return call(t, s, "/mission/ReqAchieveReward", 15, expected, "area_id", areaID(i), "target_achieve_cnt", strconv.Itoa(10*tier)).(Object)
		}
		claim(1, 2001)
		call(t, s, startPath, 15, 2001, "stage_id", stageID(i*10+2))
		for j := 1; j <= 10; j++ {
			winStage(t, s, 15, i*10+j)
			if j == 4 || j == 7 || j == 10 {
				tier := j / 3
				preview := areas[i+1].(Object)["achieve_reward"].([]any)[tier-1].(Object)
				checkProgressPrize(t, preview, claim(tier, 1), claim(tier, 1))
				if i >= 4 {
					items := preview["item_list"].([]any)
					if len(items) != 1 {
						t.Fatal("missing varied bonus", i, tier)
					}
					seen[tier-1][items[0].(Object)["id"].(string)] = true
				}
			}
		}
	}
	for tier, choices := range seen {
		if len(choices) < 4 {
			t.Fatal("repetitive progress prizes", tier+1)
		}
	}
	call(t, s, startPath, 15, 2001, "stage_id", "b_00_01")
	call(t, s, startPath, 15, 2001, "stage_id", "n_51_01")
	s.Store.Close()
	s = server(t, db)
	m := call(t, s, "/lobby/GetMissionInst", 15, 1).(Object)
	if len(m["stage"].([]any)) != 40 || len(m["area_achieve"].([]any)) != 12 || len(m["area_progress"].(Object)) != 5 {
		t.Fatal("wrong progress after stage 500")
	}
	if m["area_progress"].(Object)["Z005"].(Object)["achieve_cnt"] != float64(0) || call(t, s, "/lobby/Enter", 15, 1).(Object)["stage_id"] != stageID(41) {
		t.Fatal("expected stage 41 next")
	}
	parcels := func() []any {
		var rewards []any
		for _, row := range call(t, s, "/supply/RefreshSpecialList", 15, 1).(Object)["special"].([]any) {
			if row.(Object)["title"] == "Congratulations on reaching Stage 500!" {
				rewards = append(rewards, row)
			}
		}
		return rewards
	}
	// Retrying the final receipt after restart must not reopen any chests.
	call(t, s, endPath, 15, 1, "stage_id", stageID(500), "deck_type", "1", "play_info", `{"clear":1}`)
	if len(parcels()) != 1 {
		t.Fatal("expected one parcel after retry", parcels())
	}
	call(t, s, startPath, 15, 2001, "stage_id", stageID(42))
	for _, stage := range []int{1, 10, 11, 40} {
		winStage(t, s, 15, stage)
	}
	if !reflect.DeepEqual(m, call(t, s, "/lobby/GetMissionInst", 15, 1)) {
		t.Fatal("early replay changed progress")
	}
	claimAgain := func(area, tier string, want bool) {
		t.Helper()
		got := call(t, s, "/mission/ReqAchieveReward", 15, 1, "area_id", area, "target_achieve_cnt", tier).(Object)
		if got["claimed"] != want {
			t.Fatalf("%s/%s expected new claim %v", area, tier, want)
		}
	}
	claimAgain("Z001", "30", false)
	claimAgain("Z040", "30", false)
	claimAgain("Z050", "30", false)
	claimAgain("Z002", "10", false)
	claimAgain("Z004", "30", false)
	claimAgain("Z005", "10", false)
	// The loop grants no free fuel. Supply enough for the second run.
	if _, err := s.Store.apply(t.Context(), 15, func(p *Player, _ int64) Reply { p.AP += 6000; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	for stage := 41; stage <= 500; stage++ {
		winStage(t, s, 15, stage)
		if stage == 44 {
			claimAgain("Z005", "10", true)
			claimAgain("Z005", "10", false)
		}
		if stage == 404 {
			claimAgain("Z041", "10", true)
		}
	}
	claimAgain("Z050", "30", true)
	claimAgain("Z050", "30", false)
	if call(t, s, "/lobby/Enter", 15, 1).(Object)["stage_id"] != stageID(41) {
		t.Fatal("second loop")
	}
	if len(parcels()) != 2 {
		t.Fatal("expected one pending reward per run", parcels())
	}
	call(t, s, "/mission/ReqAchieveReward", 15, 2001, "area_id", "Z000", "target_achieve_cnt", "10")
}

func checkProgressPrize(t *testing.T, preview, granted, replay Object) {
	t.Helper()
	delta := func(reply Object, key string) float64 {
		balance := reply[key].(Object)
		return balance["cur"].(float64) - balance["prev"].(float64)
	}
	if granted["claimed"] != true || replay["claimed"] != false || len(replay["item"].([]any)) != 0 {
		t.Fatal("duplicate progress reward", preview)
	}
	for _, key := range []string{"gold", "free_iap"} {
		if delta(granted, key) != preview[key] || delta(replay, key) != 0 || granted[key].(Object)["cur"] != replay[key].(Object)["cur"] {
			t.Fatal("wrong chest balance", key, preview)
		}
	}
	want, got := preview["item_list"].([]any), granted["item"].([]any)
	if len(want) != len(got) {
		t.Fatal("wrong item count", preview)
	}
	for i, v := range want {
		row, paid := v.(Object), got[i].(Object)
		if paid["ref_id"] != row["id"] || paid["added"] != row["qty"] || paid["qty"].(float64) < paid["added"].(float64) || paid["inst_id"].(float64) <= 0 {
			t.Fatal("wrong chest item", row, paid)
		}
	}
}

// Existing saves use a separate first map and eighteen additional claim
// slots. Neither the stars nor the claims are keyed by the old area names.
func TestCruiseOldSave(t *testing.T) {
	p := fresh(17, 1800000000)
	for n := 1; n <= 190; n++ {
		p.Stars[stageID(n)] = 3
	}
	p.Chests[0] = 1
	p.LaterChests[0][1] = 1
	p.LaterChests[17][2] = 1
	old := struct {
		*Player
		LaterChests [18][3]int
	}{Player: p}
	copy(old.LaterChests[:], p.LaterChests[:18])
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var restored Player
	if err = json.Unmarshal(raw, &restored); err != nil || !restored.valid(17) {
		t.Fatal("pre-expansion save rejected", err)
	}
	progress := restored.progress()
	want := []Object{{"area_id": "Z001", "achieve_cnt": 10}, {"area_id": "Z002", "achieve_cnt": 20}, {"area_id": "Z019", "achieve_cnt": 30}}
	if !reflect.DeepEqual(progress["area_achieve"], want) || restored.areaStars(19) != 0 || *restored.chestsFor(19) != [3]int{} {
		t.Fatal("claim bits moved or a new region was pre-claimed")
	}
}

func TestCruiseSupply(t *testing.T) {
	s := server(t, ":memory:")
	const id = 57
	edit := func(fn func(*Player, int64)) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply {
			fn(p, now)
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	complete := func(p *Player, now int64) {
		for i := 1; i <= stageCount; i++ {
			p.Stars[stageID(i)] = 3
		}
	}
	edit(func(p *Player, now int64) {
		complete(p, now)
		p.Supply.BoxID = p.NextID
		p.Supply.BoxExpires = now - 1
		p.Fishing.Lesson = true
		p.Fishing.Best = &fishResult{Fish: "FS001", Grade: 1, Length: 100}
		p.NextID++
		for len(p.Cards) < 100 {
			p.issue("017", 1, 0, now)
		}
	})
	list := func() []any { return call(t, s, "/supply/RefreshSpecialList", id, 1).(Object)["special"].([]any) }
	claim := func(ids string, code int) Object {
		return call(t, s, "/supply/SpecialListReward", id, code, "id_list", ids).(Object)
	}
	row := list()[0].(Object)
	want := map[string]int{"local_metron_fragment": 200, "local_metron_crystal": 2, "local_toolbox_basic": 500, "local_toolbox_advanced": 50}
	var items []struct {
		ID  string
		Qty int
	}
	if row["title"] != "Congratulations on reaching Stage 500!" || row["card_list"] != `[{"id":"010","qty":1}]` ||
		json.Unmarshal([]byte(row["item_list"].(string)), &items) != nil || len(items) != len(want) {
		t.Fatal(row)
	}
	for _, item := range items {
		if want[item.ID] != item.Qty {
			t.Fatal(item)
		}
	}
	one := fmt.Sprintf("[%v]", row["id"])
	claim(one, 2001)
	edit(func(p *Player, _ int64) {
		if len(p.Items) != 0 || len(p.Supply.CruiseParcels) != 1 {
			t.Fatal("partial award at capacity")
		}
		p.Cards = p.Cards[:97]
	})
	claim(fmt.Sprintf("[%v,%v]", row["id"], row["id"]), 2001)
	result := claim(one, 1)
	if len(result["card"].([]any)) != 1 || len(result["item"].([]any)) != 4 {
		t.Fatal(result)
	}
	claim(one, 2001)
	edit(func(p *Player, now int64) {
		if p.VincentGranted || p.Book["010"] != 4 || len(p.Items) != 4 {
			t.Fatal("wrong Vincent grant")
		}
		for _, item := range p.Items {
			if want[item.Ref] != item.Qty {
				t.Fatal(item)
			}
		}
		complete(p, now)
		p.Supply.VincentParcel = p.NextID
		p.NextID++
	})
	rows := list()
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	all := fmt.Sprintf("[%v,%v]", rows[0].(Object)["id"], rows[1].(Object)["id"])
	if len(claim(all, 1)["card"].([]any)) != 2 || len(list()) != 0 {
		t.Fatal("combined Legendary and Cruise claim")
	}
	edit(func(p *Player, _ int64) {
		if !p.VincentGranted || len(p.Cards) != 100 {
			t.Fatal("missing rewards")
		}
	})
}

func TestLegacyCruiseChestWindow(t *testing.T) {
	s := server(t, ":memory:")
	if _, err := s.Store.apply(t.Context(), 52, func(p *Player, _ int64) Reply {
		for i := 1; i <= 399; i++ {
			p.Stars[stageID(i)] = 3
		}
		old := &cruiseClaims{Stars: make([]int, 11), Claimed: make([][3]int, 11)}
		old.Stars[0], old.Stars[10] = 30, 30
		old.Claimed[0][2] = 1
		p.PreviousCruise = old
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		area string
		want bool
	}{{"Z040", false}, {"Z050", true}, {"Z050", false}} {
		got := call(t, s, "/mission/ReqAchieveReward", 52, 1, "area_id", c.area, "target_achieve_cnt", "30").(Object)
		if got["claimed"] != c.want {
			t.Fatal(c, got)
		}
	}
	if call(t, s, "/lobby/Enter", 52, 1).(Object)["stage_id"] != stageID(400) {
		t.Fatal("legacy save rewound without another victory")
	}
}
