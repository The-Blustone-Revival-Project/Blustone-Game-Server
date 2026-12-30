// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestExcavation(t *testing.T) {
	db := filepath.Join(t.TempDir(), "abyss.db")
	s := server(t, db)
	const id = 82
	s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
	opening(t, s, id)
	stage := "a_01_01"
	reset := func(code int) Object {
		return call(t, s, "/abyss/Reset", id, code, "abyss_id", cavern, "price_type", "2").(Object)
	}
	start := func(help string, code int) Object {
		return call(t, s, "/abyss/Start", id, code, "abyss_id", cavern, "stage_id", stage, "friend_leader_id", "0", "friend_pvid", "0", "vfid", help).(Object)
	}
	end := func(log int, code int) Object {
		return call(t, s, "/abyss/Complete", id, code, "abyss_id", cavern, "stage_id", stage, "log_id", strconv.Itoa(log), "play_info", `{"clear":1,"item_use":[]}`).(Object)
	}
	ack(t, s, id, 4, 0, 2001)
	start("", 2001)
	for i := 1; i <= 17; i++ {
		winStage(t, s, id, i)
	}
	ack(t, s, id, 4, 0, 1)
	reset(2001)
	start("unknown", 2001)
	r := start(lantern, 1)
	if !reflect.DeepEqual(r, start(lantern, 1)) || int(r["abyss"].(Object)["log_id"].(float64)) != 1 {
		t.Fatal("start replay")
	}
	call(t, s, startPath, id, 2001, "stage_id", stageID(1))

	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
	end(2, 2001)
	result := end(1, 1)
	if !reflect.DeepEqual(result, end(1, 1)) || int(result["item"].([]any)[0].(Object)["qty"].(float64)) != 2 {
		t.Fatal("excavation grant")
	}
	start(lantern, 2001)
	start("", 2001)
	reset(2001)
	if len(call(t, s, "/lobby/GetAbyss", 83, 1).(Object)["list"].([]any)) != 0 {
		t.Fatal("guest leakage")
	}
	lobby := call(t, s, "/lobby/Enter", id, 1).(Object)
	if len(lobby["stage"].([]any)) != 18 || lobby["stage_id"] != "n_02_08" {
		t.Fatal("changed campaign")
	}
	chest := func(tier string, code int) Object {
		return call(t, s, "/mission/ReqAchieveReward", id, code, "area_id", cavern, "target_achieve_cnt", tier).(Object)
	}
	if chest("3", 1)["claimed"] != true || chest("3", 1)["claimed"] != false {
		t.Fatal("abyss chest")
	}
	chest("6", 2001)
	stage = "a_01_03"
	start("", 2001)
	s.Store.now = func() time.Time { return time.Unix(abyssSunday+daySeconds, 0) }
	stage = "a_01_02"
	start("", 1)
	end(2, 1)
	chest("6", 1)
	s.Store.now = func() time.Time { return time.Unix(abyssSunday+4*daySeconds, 0) }
	stage = "a_01_03"
	start(lantern, 1)
	if len(end(3, 1)["item"].([]any)) != 3 {
		t.Fatal("tier rewards")
	}
	chest("9", 1)
}

func TestAbyssCustomEntries(t *testing.T) {
	dir := t.TempDir()
	files, err := balance.Defaults.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		raw, err := balance.Defaults.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if file.Name() == "abyss.json" {
			var rules []abyssSetting
			if err = json.Unmarshal(raw, &rules); err != nil {
				t.Fatal(err)
			}
			rules[0].Days = []string{"Tuesday"}
			*rules[0].Free = 2
			*rules[0].Paid = 2
			rules[0].Prices = []abyssPrice{{137, 7}}
			for i := 1; i < len(rules); i++ {
				*rules[i].Paid = 0
			}
			rules[0].Fuel = 17
			rules[0], rules[1] = rules[1], rules[0]
			raw, err = json.Marshal(rules)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err = os.WriteFile(filepath.Join(dir, file.Name()), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("WORLD_BALANCE_DIR", dir)
	s := server(t, ":memory:")
	now := abyssSunday
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	const id = 77
	openAbyss(t, s, id)
	catalog := call(t, s, "/reference/GetAbyss", id, 1).(Object)
	row := catalog["list"].([]any)[0].(Object)
	prices := catalog["reset_price"].([]any)
	if row["valid_day"] != "[2]" || row["try_cnt"] != 2.0 || row["reset_cnt"] != 2.0 || len(prices) != 6 {
		t.Fatal(catalog)
	}
	for n, raw := range prices {
		price := raw.(Object)
		if price["id"] != cavern || price["cnt"] != float64(n/2+1) || price["price"] != []float64{137, 7}[n%2] || price["price_type"] != float64(2-n%2) {
			t.Fatal(price)
		}
	}
	reset := func(want int) Object {
		return call(t, s, "/abyss/Reset", id, want, "abyss_id", cavern, "price_type", "2").(Object)
	}
	start := func(want int) Object {
		return call(t, s, "/abyss/Start", id, want, "abyss_id", cavern, "stage_id", "a_01_01", "friend_pvid", "0", "friend_leader_id", "0", "vfid", "").(Object)
	}
	play := func() {
		log := int(start(1)["abyss"].(Object)["log_id"].(float64))
		call(t, s, "/abyss/Complete", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "log_id", strconv.Itoa(log), "play_info", `{"clear":1}`)
	}
	lose := func(remaining, purchased float64) {
		t.Helper()
		log := int(start(1)["abyss"].(Object)["log_id"].(float64))
		finish := func() Object {
			return call(t, s, "/abyss/Complete", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "log_id", strconv.Itoa(log), "play_info", `{"clear":false}`).(Object)
		}
		out := finish()
		if !reflect.DeepEqual(out, finish()) || len(out["item"].([]any)) != 0 {
			t.Fatal("loss replay or payout", out)
		}
		live := call(t, s, "/lobby/GetAbyss", id, 1).(Object)["list"].([]any)[0].(Object)
		if live["remain_try_cnt"] != remaining || live["reset_cnt_gold"] != purchased || !reflect.DeepEqual(live, out["abyss"]) {
			t.Fatal("incorrect refund", out["abyss"], live)
		}
		reset(2001)
	}
	start(2001)
	now += 2 * daySeconds
	setFuel := func(n int) {
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, _ int64) Reply { p.AP = n; return ok(nil) }); err != nil {
			t.Fatal(err)
		}
	}
	setFuel(16)
	start(2001)
	setFuel(200)
	lose(2, 0)
	if got := call(t, s, "/lobby/Enter", id, 1).(Object)["user"].(Object)["ap"]; got != 200.0 {
		t.Fatal("defeat must refund fuel exactly once", got)
	}
	play()
	reset(2001)
	play()
	for n := 1; n <= 2; n++ {
		start(2001)
		result := reset(1)
		gold := result["user"].(Object)["gold"].(Object)
		state := result["abyss"].(Object)
		if gold["prev"].(float64)-gold["cur"].(float64) != 137 || state["remain_try_cnt"] != 1.0 || state["reset_cnt_gold"] != float64(n) {
			t.Fatal(result)
		}
		reset(2001)
		lose(1, float64(n))
		play()
	}
	reset(2001)
	start(2001)
	now += 7 * daySeconds
	next := call(t, s, "/lobby/GetAbyss", id, 1).(Object)["list"].([]any)
	if next[0].(Object)["remain_try_cnt"] != 2.0 || next[0].(Object)["reset_cnt_gold"] != 0.0 || next[1].(Object)["remain_try_cnt"] != 1.0 {
		t.Fatal(next)
	}
}

func TestAbyssMigrationAndLimits(t *testing.T) {
	a := AbyssProgress{Day: 4, Remaining: 2}
	a.roll(4, 1)
	if a.Remaining != 0 {
		t.Fatal("refunded a spent entry")
	}
	a.roll(4, 3)
	if a.Remaining != 2 {
		t.Fatal("lost usage")
	}
	a = AbyssProgress{Day: 4, Remaining: 2, Reset: 1}
	a.roll(4, 1)
	if a.Remaining != 2 {
		t.Fatal("lost paid entry")
	}
	a.roll(5, 1)
	if a.Remaining != 1 || a.Reset != 0 {
		t.Fatal(a)
	}
	raw, err := balance.Defaults.ReadFile("abyss.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func([]abyssSetting){
		func(r []abyssSetting) { r[0].Days = []string{"Monday", "Monday"} },
		func(r []abyssSetting) { r[0].Days = []string{"Funday"} },
		func(r []abyssSetting) { r[0].Fuel = 0 },
		func(r []abyssSetting) { r[3].StageRupees = r[3].StageRupees[:7] },
		func(r []abyssSetting) { r[3].StageRupees[7] = 0 },
		func(r []abyssSetting) { r[0].StageRupees = r[3].StageRupees },
		func(r []abyssSetting) { r[0].Prices[0].Rupees = 0 },
		func(r []abyssSetting) { r[0].Prices[1].Manda = 0 },
		func(r []abyssSetting) { r[0].Prices = nil },
		func(r []abyssSetting) { *r[0].Paid = -1 },
		func(r []abyssSetting) { r[0].Free = nil },
		func(r []abyssSetting) { r[0].Name = r[1].Name },
	} {
		var rows []abyssSetting
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		bad(rows)
		if new(economy).configureAbysses(rows) == nil {
			t.Fatal("accepted invalid Abyss settings")
		}
	}
}

func TestAbyssVeteranResets(t *testing.T) {
	s := server(t, ":memory:")
	const id = 87
	now := abyssSunday
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	openAbyss(t, s, id)
	ranks := call(t, s, "/reference/GetLevel", id, 1).(Object)["vip"].([]any)
	for i, rank := range ranks {
		found := 0
		for _, raw := range rank.(Object)["benefit"].([]any) {
			b := raw.(Object)
			if b["benefit_id"] == abyssResetBenefit {
				found++
				if b["param"] != "1" || b["type"] != 5.0 {
					t.Fatal(i, b)
				}
			}
		}
		if (i < 12 && found != 0) || (i >= 12 && found != 1) {
			t.Fatal(i, found)
		}
	}
	var vip uint32
	validate := s.Validate
	s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
		who, err := validate(ctx, id, otp)
		who.VIP = &vip
		return who, err
	}
	set := func(xp, gold, free int) {
		vip = uint32(xp)
		t.Helper()
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, _ int64) Reply {
			p.Gold, p.Free, p.AP = gold, free, 200
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	play := func() {
		t.Helper()
		start := call(t, s, "/abyss/Start", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "friend_pvid", "0", "friend_leader_id", "0", "vfid", "").(Object)
		log := int(start["abyss"].(Object)["log_id"].(float64))
		call(t, s, "/abyss/Complete", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "log_id", strconv.Itoa(log), "play_info", `{"clear":1}`)
	}
	reset := func(kind string, code int) Object {
		t.Helper()
		return call(t, s, "/abyss/Reset", id, code, "abyss_id", cavern, "price_type", kind).(Object)
	}
	set(0, 0, 0)
	play()
	reset("1", 2001)
	reset("2", 2001)
	set(0, 90000, 90)
	reset("0", 2001)
	if reset("2", 1)["user"].(Object)["gold"].(Object)["cur"] != 60000.0 {
		t.Fatal("first Rupee price")
	}
	reset("1", 2001)
	play()
	if reset("1", 1)["user"].(Object)["iap"].(Object)["free_iap_qty"] != 60.0 {
		t.Fatal("first Manda price")
	}
	play()
	reset("1", 2001)
	reset("2", 2001)
	xp := int(ranks[12].(Object)["min_exp"].(float64))
	set(xp, 60000, 60)
	result := reset("1", 1)
	row := result["abyss"].(Object)
	if result["user"].(Object)["iap"].(Object)["free_iap_qty"] != 0.0 || row["reset_cnt_gold"] != 1.0 || row["reset_cnt_iap"] != 2.0 {
		t.Fatal(result)
	}
	play()
	reset("2", 2001)
	now += daySeconds
	row = call(t, s, "/lobby/GetAbyss", id, 1).(Object)["list"].([]any)[0].(Object)
	if row["reset_cnt_gold"] != 0.0 || row["reset_cnt_iap"] != 0.0 || row["remain_try_cnt"] != 1.0 {
		t.Fatal(row)
	}
	for _, cost := range []float64{30000, 60000, 60000} {
		play()
		set(xp, 60000, 0)
		if reset("2", 1)["user"].(Object)["gold"].(Object)["cur"] != 60000-cost {
			t.Fatal(cost)
		}
	}
}
