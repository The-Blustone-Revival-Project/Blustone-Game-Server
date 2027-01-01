// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestGemGachaOdds(t *testing.T) {
	odds := server(t, ":memory:").balance.gems
	counts := [5]int{}
	for roll := range 1000 {
		counts[odds.rank(roll)-1]++
	}
	if counts != [5]int{450, 300, 180, 60, 10} {
		t.Fatal(counts)
	}
	for _, rates := range []string{"[50,30,19,1]", "[45,30,18,7,0]", "[45,30,18,6,2]", "[45,30,18,5,1]", "[45,30,18,6,0.95,0.05]"} {
		var g gemGacha
		if json.Unmarshal([]byte(rates), &g.Rates) == nil && g.valid() {
			t.Fatal(rates)
		}
	}
	var custom gemGacha
	if err := json.Unmarshal([]byte(`{"percent_by_star":[50,30,15,4.5,0.5]}`), &custom); err != nil || !custom.valid() || custom.rank(994) != 4 || custom.rank(995) != 5 {
		t.Fatal(custom, err)
	}
}

func TestGemGachaEverySlotRolls(t *testing.T) {
	odds := server(t, ":memory:").balance.gems
	for _, tc := range []struct {
		path, form string
		count      int
	}{
		{"/gem/DailyFreeGacha", "effect_id=1", 1},
		{"/gem/PaidGacha", "pool_id=1&price_type=1&repat_count=1", 1},
		{"/gem/PaidGacha", "pool_id=1&price_type=1&repat_count=10", 11},
		{"/gem/MileageGacha", "effect_id=1&mile=5", 1},
		{"/gem/MileageGacha", "effect_id=1&mile=12", 1},
		{"/gem/MileageGacha", "effect_id=1&mile=25", 1},
	} {
		form, err := url.ParseQuery(tc.form)
		if err != nil {
			t.Fatal(err)
		}
		for _, roll := range []int{0, 999} {
			p := Player{NextID: 1, Free: 250, Tutorial: []Tutorial{{Kind: 49}}}
			p.Mine.Mile = 400
			if tc.path == "/gem/MileageGacha" {
				p.Mine.Mile = 500
			}
			calls := 0
			result := p.jewels(tc.path, form, 1800000000, odds, func(n int) int {
				if n != 1000 {
					t.Fatal(n)
				}
				calls++
				return roll
			})
			if result.Code != 1 || calls != tc.count || len(p.Mine.Owned) != tc.count {
				t.Fatal(tc, result, calls)
			}
			for _, j := range p.Mine.Owned {
				if j.Rank != odds.rank(roll) {
					t.Fatal(tc, roll, j)
				}
			}
		}
	}
}

func TestJewelMine(t *testing.T) {
	db := filepath.Join(t.TempDir(), "jewels.db")
	s := server(t, db)
	const id = 312
	const info = "/lobby/GetGemGachaInfo"
	const inventory = "/lobby/GetGemInven"
	const free = "/gem/DailyFreeGacha"
	const sell = "/gem/Sell"
	const mount = "/card_handler/EquipGem"
	const polish = "/gem/LevelUp"
	const mileage = "/gem/MileageGacha"
	draw := func(code int) Object { return call(t, s, free, id, code, "effect_id", "1").(Object) }
	paid := func(n, code int) Object {
		return call(t, s, "/gem/PaidGacha", id, code, "pool_id", "1", "price_type", "1", "repat_count", fmt.Sprint(n)).(Object)
	}
	inv := func() []any { return call(t, s, inventory, id, 1).([]any) }
	draw(2001)
	trainedParty(t, s, id)
	for n := 6; n <= 34; n++ {
		winStage(t, s, id, n)
	}
	hunter := ""
	for i, zone := range []string{"Z003", "Z004"} {
		ticket := call(t, s, "/mission/ReqAchieveReward", id, 1, "area_id", zone, "target_achieve_cnt", []string{"30", "10"}[i]).(Object)["item"].([]any)[0].(Object)
		card := call(t, s, "/shop/GachaPremium", id, 1, "gacha_type", "8", "cnt", "1", "item_inst_id", fmt.Sprint(ticket["inst_id"]), "bonus_level", "2").(Object)["card"].(Object)
		hunter = fmt.Sprint(card["inst_id"])
	}
	call(t, s, "/tuto/Clear", id, 1, "type", "49", "step", "0")
	call(t, s, free, id, 2001, "effect_id", "13")
	first := draw(1)["gem"].([]any)[0].(Object)
	j := fmt.Sprint(first["inst_id"])
	firstRank := first["rank"].(float64)
	if first["ref_id"] != fmt.Sprint("local_jewel_1_1_", firstRank) || !reflect.DeepEqual(inv()[0], first) {
		t.Fatal("first draw")
	}
	draw(2001)
	paid(2, 2001)
	paid(10, 2001)
	if len(inv()) != 1 || len(call(t, s, inventory, id+1, 1).([]any)) != 0 {
		t.Fatal("isolation")
	}
	if call(t, s, info, id, 1).(Object)["daily_free"] != float64(0) {
		t.Fatal("free replay")
	}
	put := func(weapon, armor string, code int) Object {
		return call(t, s, mount, id, code, "target_inst_id", hunter, "price_type", "2", "combination", fmt.Sprintf(`{"weapons":[%s],"armors":[%s],"accessories":[0,0]}`, weapon, armor)).(Object)
	}
	put(j+","+j, "0,0", 2001)
	put("0,"+j, "0,0", 2001)
	put("0,0", j+",0", 2001)
	receipt := put(j+",0", "0,0", 1)
	call(t, s, mount, id, 2001, "target_inst_id", hunter, "price_type", "0", "combination", `{"weapons":[0,0],"armors":[0,0],"accessories":[0,0]}`)
	if !reflect.DeepEqual(receipt, put(j+",0", "0,0", 1)) {
		t.Fatal("mount retry")
	}
	call(t, s, sell, id, 2001, "inst_id", j)
	call(t, s, "/shop/SellCard", id, 2001, "inst_id_list", "["+j+"]")
	call(t, s, polish, id, 2001, "inst_id", j, "max_tries", "0")
	before := receipt["user"].(Object)["gold"].(Object)["cur"].(float64)
	result := call(t, s, polish, id, 1, "inst_id", j, "max_tries", "2").(Object)
	if result["gem"].(Object)["level"] != float64(2) || result["user"].(Object)["gold"].(Object)["cur"] != before-500 {
		t.Fatal("polish")
	}
	snapshot := inv()
	s.Store.Close()
	s = server(t, db)
	draw(2001)
	if !reflect.DeepEqual(snapshot, inv()) || fmt.Sprint(inv()[0].(Object)["target_inst_id"]) != hunter {
		t.Fatal("restart")
	}
	detached := put("0,0", "0,0", 1)
	if detached["user"].(Object)["gold"].(Object)["cur"] != before-5500 {
		t.Fatal("removal")
	}
	if !reflect.DeepEqual(detached["user"], put("0,0", "0,0", 1)["user"]) {
		t.Fatal("duplicate removal")
	}
	if call(t, s, sell, id, 1, "inst_id", j).(Object)["user"].(Object)["gold"].(Object)["cur"] != before-5500+75*firstRank {
		t.Fatal("sale")
	}
	call(t, s, sell, id, 2001, "inst_id", j)
	call(t, s, mileage, id, 2001, "mile", "100", "effect_id", "1")
	_, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply { p.Free = 250; return ok(nil) })
	if err != nil {
		t.Fatal(err)
	}
	bundle := paid(10, 1)
	if len(inv()) != 11 || !reflect.DeepEqual(inv(), bundle["gem"]) || bundle["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("bundle")
	}
	call(t, s, mileage, id, 1, "mile", "5", "effect_id", "1")
	call(t, s, mileage, id, 2001, "mile", "5", "effect_id", "1")
	call(t, s, mileage, id, 2001, "mile", "12", "effect_id", "1")
	a, b := inv()[0].(Object)["inst_id"], inv()[1].(Object)["inst_id"]
	for _, v := range []string{fmt.Sprintf("[%v,%v]", a, a), fmt.Sprintf("[%v,99999999]", a), "[0]", "[2.5]", "[]"} {
		call(t, s, sell, id, 2001, "inst_id_list", v)
	}
	call(t, s, sell, id, 1, "inst_id_list", fmt.Sprintf("[%v,%v]", a, b))
	if len(inv()) != 10 {
		t.Fatal("atomic batch")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	other := call(t, s, free, id, 1, "effect_id", "12").(Object)
	if other["daily_free"] != float64(0) || other["gem"].([]any)[0].(Object)["ref_id"] != fmt.Sprint("local_jewel_2_12_", other["gem"].([]any)[0].(Object)["rank"]) {
		t.Fatal("targeted free draw")
	}
	draw(2001)
	for day := 1; day <= 2; day++ {
		s.Store.now = func() time.Time { return time.Unix(1800000000+int64(day)*daySeconds, 0) }
		if _, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply { p.Free = 250; return ok(nil) }); err != nil {
			t.Fatal(err)
		}
		paid(10, 1)
	}
	for _, step := range []int{25, 12} {
		call(t, s, mileage, id, 1, "mile", fmt.Sprint(step), "effect_id", "1")
		call(t, s, mileage, id, 2001, "mile", fmt.Sprint(step), "effect_id", "1")
	}
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return time.Unix(1800000000+2*daySeconds, 0) }
	balance := call(t, s, info, id, 1).(Object)["mileage"].(Object)
	if balance["mile"] != float64(30) {
		t.Fatal("lifetime mileage")
	}
	for _, v := range balance["status"].([]any) {
		want := float64(0)
		if v.(Object)["mile"] == float64(5) {
			want = 1
		}
		if v.(Object)["used"] != float64(1) || v.(Object)["remain"] != want {
			t.Fatal("reward reset")
		}
	}
	call(t, s, mileage, id, 1, "mile", "5", "effect_id", "12")
	call(t, s, mileage, id, 2001, "mile", "5", "effect_id", "12")
}

func TestGemMileageClientKeys(t *testing.T) {
	s := server(t, ":memory:")
	ref := s.refs["/reference/GetMileageGemGacha"]
	var rows []struct {
		Mile   int
		Effect int `json:"effect_id"`
	}
	if err := json.Unmarshal(ref, &rows); err != nil || len(rows) != 36 {
		t.Fatal(err, len(rows))
	}
	seen := map[[2]int]bool{}
	for _, r := range rows {
		seen[[2]int{r.Mile, r.Effect}] = true
	}
	for i, step := range []int{5, 12, 25} {
		for effect := 1; effect <= 12; effect++ {
			if !seen[[2]int{step, effect}] {
				t.Fatal(step, effect)
			}
		}
		p := Player{NextID: 1, Tutorial: []Tutorial{{Kind: 49}}, Free: 25}
		p.Mine.Mile = (step - 1) * 10
		claim := func() int {
			return p.jewels("/gem/MileageGacha", url.Values{"mile": {fmt.Sprint(step)}, "effect_id": {"12"}}, 1800000000, s.balance.gems, func(int) int { return 0 }).Code
		}
		if claim() != 2001 {
			t.Fatal("early", step)
		}
		draw := p.jewels("/gem/PaidGacha", url.Values{"price_type": {"1"}, "pool_id": {"1"}, "repat_count": {"1"}}, 1800000000, s.balance.gems, func(int) int { return 0 })
		if draw.Code != 1 {
			t.Fatal(draw)
		}
		row := p.Mine.balance()["status"].([]Object)[i]
		if row["mile"] != step || row["remain"] != 1 || row["used"] != 0 {
			t.Fatal(row)
		}
		if claim() != 1 || claim() != 2001 || p.Free != 0 || len(p.Mine.Owned) != 2 || p.Mine.Owned[1].Family != 12 {
			t.Fatal("claim", step)
		}
	}
}

func TestGemMileageOldSave(t *testing.T) {
	var p Player
	if err := json.Unmarshal([]byte(`{"Mine":{"Mile":300,"Awards":1,"Claimed":[true,false,false]}}`), &p); err != nil {
		t.Fatal(err)
	}
	m := &p.Mine
	if !p.validJewels(map[int]bool{}) || m.lifetime() != 80 || m.progress() != 55 {
		t.Fatal(m)
	}
	rows := m.balance()["status"].([]Object)
	if rows[0]["used"] != 2 || rows[0]["remain"] != 0 || rows[1]["used"] != 1 || rows[1]["remain"] != 1 {
		t.Fatal(rows)
	}
}

func TestJewelReferences(t *testing.T) {
	s := server(t, ":memory:")
	var refs []struct {
		ID           string
		Rank, Target int
		Family       int `json:"set_effect_id"`
	}
	if json.Unmarshal(s.refs["/reference/GetGem"], &refs) != nil || len(refs) != 180 {
		t.Fatal("jewel catalog")
	}
	for _, r := range refs {
		j := jewel{Rank: r.Rank, Part: r.Target, Family: r.Family, Level: 1}
		if j.ref() != r.ID {
			t.Fatal(r)
		}
	}
	c := Card{ID: 10, Ref: "046", Rank: 4}
	h := s.strength
	_, base := h.project(c, "")
	gems := []jewel{{Hunter: 10, Part: 1, Family: 1, Rank: 1, Level: 1}, {Hunter: 10, Part: 2, Family: 1, Rank: 1, Level: 1}}
	_, mounted := h.withJewels(c, "", gems)
	_, unchanged := h.project(c, "")
	if mounted <= base || unchanged != base {
		t.Fatal("leaked stats")
	}
}

// Level-seven Harley with all three parts at level two, measured in Forge.
func TestJewelPreview(t *testing.T) {
	s := server(t, ":memory:")
	c := Card{ID: 10, Ref: "046", Rank: 4, XP: 600}
	for i := range c.Equipment {
		c.Equipment[i] = equipmentPart{1, 2}
	}
	jewels := []jewel{{Hunter: 10, Part: 1, Family: 1, Rank: 1, Level: 2}, {Hunter: 10, Part: 2, Family: 1, Rank: 3, Level: 1}}
	before, power := s.strength.project(c, "")
	after, combined := s.strength.withJewels(c, "", jewels)
	if power != 7017 || combined != 7259 || before["hp"] != "1162" || after["hp"] != "1246" {
		t.Fatalf("Forge: %v/%d -> %v/%d", before["hp"], power, after["hp"], combined)
	}
	c.Overcome = 1
	if _, got := s.strength.withJewels(c, "", jewels); got != 8389 {
		t.Errorf("Harley first Transcendence preview: %d", got)
	}
	// Two Defense discoveries, plus one Support discovery when Tyltyl completes Fate.
	book := map[string]int{"009": 2, "046": 4}
	if fateActive(c.Ref, book) {
		t.Fatal("missing Tyltyl")
	}
	book["004"] = 1
	if fateActive("017", book) {
		t.Fatal("unrelated Fate bonus")
	}
	if _, got := s.strength.projectHunter(c, "", jewels, book); got != 8552 {
		t.Errorf("Harley Transcendence with Fate: %d", got)
	}
	c.Overcome = 0
	if view, got := s.strength.projectHunter(c, "", jewels, book); got != 7400 || view["hp"] != "1269" {
		t.Errorf("Harley with Fate: %d HP %v", got, view["hp"])
	}
}
