// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDispatchBlocksCruiseButAllowsOtherParties(t *testing.T) {
	now := time.Unix(abyssSunday, 0)
	s := liveServer(t, filepath.Join(t.TempDir(), "parallel.db"), &now, "")
	const uid = 42
	enroll(t, s, uid)
	enroll(t, s, 43)
	for i := 1; i <= 25; i++ {
		winStage(t, s, uid, i)
	}
	ack(t, s, uid, 4, 0, 1)
	ack(t, s, uid, 25, 0, 1)
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.AP = 200
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	set := func(rows string, code int) {
		t.Helper()
		call(t, s, "/world/SetDeck", uid, code, "deck_info", rows)
	}
	set(`[{"type":2,"list":[2]}]`, 1)
	job := call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "deck_type", "2", "cnt", "1", "is_tuto", "0").(Object)
	call(t, s, "/arena/FindRival", uid, 1)
	challenge(t, s, uid, 43, 0, 2001)
	abyss := func(code int) {
		t.Helper()
		call(t, s, "/abyss/Start", uid, code, "abyss_id", cavern, "stage_id", "a_01_01", "friend_leader_id", "0", "friend_pvid", "0", "vfid", lantern)
	}
	abyss(2001)
	info := call(t, s, "/mirage/GetInfo", uid, 1, "reset", "1").(Object)
	if len(info["entry"].([]any)) != 1 || !reflect.DeepEqual(info["inst_base"].(Object)["deck"], []any{1.0}) {
		t.Fatal("Mirage offered a dispatched hunter")
	}
	call(t, s, "/mirage/RegisterDeck", uid, 2001, "inst_list", "[1,2]")
	call(t, s, "/mirage/RegisterDeck", uid, 1, "inst_list", "[1]")
	set(`[{"type":1,"list":[1]},{"type":4,"list":[1]}]`, 1)
	set(`[{"type":4,"list":[1,0,0,0,2]}]`, 2001)
	call(t, s, startPath, uid, 2001, "stage_id", stageID(4), "deck_inst_id_2", "2")
	call(t, s, startPath, uid, 2001, "stage_id", stageID(4))
	abyss(1)
	call(t, s, "/abyss/Complete", uid, 1, "abyss_id", cavern, "stage_id", "a_01_01", "log_id", "1", "play_info", `{"clear":1,"item_use":[]}`)
	challenge(t, s, uid, 43, 0, 1)
	victory(t, s, uid, 43, "0", 1)
	now = now.Add(5 * time.Minute)
	set(`[{"type":1,"list":[1,2]}]`, 2001)
	call(t, s, startPath, uid, 2001, "stage_id", stageID(4))
	call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", fmt.Sprint(job["entrust_id"]))
	winStage(t, s, uid, 4)
	set(`[{"type":1,"list":[1,2]}]`, 1)
	call(t, s, "/mirage/RegisterDeck", uid, 1, "inst_list", "[1,2]")
}

func TestHunterLoadoutLocks(t *testing.T) {
	for name, p := range map[string]Player{
		"guided dispatch": {Dispatch: &Dispatch{}},
		"mission":         {Battle: &Battle{}},
		"fight club":      {Club: Club{Active: 1}},
		"search":          {Search: Search{Active: &searchRun{}}},
		"abyss":           {Abyss: Excavation{Active: &Battle{}}},
	} {
		if !p.loadoutLocked() {
			t.Errorf("%s allowed loadout changes", name)
		}
	}
}

func TestDispatchedHunterUpgrades(t *testing.T) {
	const uid = 37
	s := server(t, ":memory:")
	trainedParty(t, s, uid)
	for n := 6; n <= 7; n++ {
		winStage(t, s, uid, n)
	}
	var hunter int
	seed, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		hunter = p.issue("047", 4, 0, now)
		p.issue("046", 4, 0, now) // Second four-star hunter unlocks the Jewel Mine.
		p.Preset = [5]int{hunter}
		p.grantStack("local_metron_fragment", 2)
		return ok(nil)
	})
	if err != nil || seed.Code != 1 {
		t.Fatal("seed party", seed, err)
	}
	call(t, s, "/tuto/Clear", uid, 1, "type", "49", "step", "0")
	draw := call(t, s, "/gem/DailyFreeGacha", uid, 1, "effect_id", "1").(Object)
	gem := fmt.Sprint(draw["gem"].([]any)[0].(Object)["inst_id"])
	call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "2", "is_tuto", "0", "deck_type", "2")
	load := func() *Player {
		t.Helper()
		p, err := saved(t.Context(), s.Store.db, uid)
		if err != nil || p == nil {
			t.Fatal("load dispatch", err)
		}
		return p
	}
	target := fmt.Sprint(hunter)
	job := load().Dispatch

	call(t, s, "/gym/MultiSkillUp", uid, 1, "target_inst_id", target, "mulit_skill_up_count", "[1,0,0,0,0]")
	call(t, s, "/gym/SkillUp", uid, 1, "target_inst_id", target, "skill_idx", "1")
	if load().card(hunter).skillLevels()[0] != 3 {
		t.Fatal("skill upgrades did not persist")
	}

	put := func(slots, price string, code int) {
		t.Helper()
		grid := fmt.Sprintf(`{"weapons":[%s],"armors":[0,0],"accessories":[0,0]}`, slots)
		call(t, s, "/card_handler/EquipGem", uid, code, "target_inst_id", target, "price_type", price, "combination", grid)
	}
	before := load().Gold
	put("0,"+gem, "0", 2001) // Second socket still locked.
	put(gem+",0", "0", 1)
	call(t, s, "/gem/LevelUp", uid, 1, "inst_id", gem, "max_tries", "1")
	put("0,0", "0", 2001) // A mounted jewel cannot be removed for free.
	state := load()
	mounted := state.Mine.Owned[0]
	if mounted.Hunter != hunter || mounted.Position != 1 || mounted.Level != 2 || state.Gold != before-500 {
		t.Fatal("mounted jewel, polish or fee changed unexpectedly")
	}

	s.Store.now = func() time.Time { return time.Unix(job.Ends, 0) }
	put("0,0", "2", 1)
	put(gem+",0", "0", 1)
	if p := load(); p.Gold != before-5500 || p.Mine.Owned[0] != mounted {
		t.Fatal("pending dispatch lost the jewel or charged the wrong fee")
	}
	if !reflect.DeepEqual(job, load().Dispatch) {
		t.Fatal("upgrades changed the dispatch")
	}
	call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", fmt.Sprint(job.ID))
	p := load()
	if p.card(hunter).skillLevels()[0] != 3 || p.Mine.Owned[0].Hunter != hunter || p.card(hunter).XP != 2*job.Terms.Hunter {
		t.Fatal("collection must preserve upgrades and grant dispatch XP")
	}
}

func TestOrdinaryDispatch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "jobs.db")
	s := server(t, db)
	const uid = 36
	const epoch = 1800000000
	at := func(dt int64) { s.Store.now = func() time.Time { return time.Unix(epoch+dt, 0) } }
	begin := func(stage, qty string, code int) Object {
		t.Helper()
		return call(t, s, "/mission/Entrust", uid, code, "stage_id", stage, "cnt", qty, "is_tuto", "0", "deck_type", "2").(Object)
	}
	instant := func(code int) Object {
		return call(t, s, "/mission/EntrustByIAP", uid, code, "stage_id", stageID(4), "cnt", "1", "deck_type", "2").(Object)
	}
	end := func(id string, code int) Object {
		return call(t, s, "/mission/EndEntrust", uid, code, "entrust_id", id).(Object)
	}
	begin(stageID(4), "2", 2001)
	trainedParty(t, s, uid)
	begin(stageID(6), "2", 2001)
	begin(stageID(4), "51", 2001)
	instant(2001)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.Free = 3
		p.AutoPassUntil = epoch + 400
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	start := begin(stageID(4), "2", 1)
	id := fmt.Sprint(start["entrust_id"])
	if !reflect.DeepEqual(begin(stageID(4), "2", 1), start) {
		t.Fatal("changed dispatch")
	}
	begin(stageID(4), "1", 2001)
	instant(2001)
	end("0", 2001)
	call(t, s, "/mission/RefreshEntrust", uid+1, 2001, "entrust_id", id)
	call(t, s, startPath, uid, 2001, "stage_id", stageID(6))
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	at(151)
	live := call(t, s, "/lobby/Enter", uid, 1).(Object)["entrust"].(Object)
	if live["skip_price"] != float64(1) || live["list"].([]any)[1].(Object)["begin_utc"] != float64(epoch+150) {
		t.Fatal(live)
	}
	skip := func(price string, code int) Object {
		return call(t, s, "/mission/SkipEntrust", uid, code, "is_tuto", "0", "serial", "-1", "entrust_id", id, "is_iap_pass", "0", "use_iap_qty", price).(Object)
	}
	skip("2", 2001)
	for range 2 {
		if skip("1", 1)["user"].(Object)["free_iap_qty"] != float64(2) {
			t.Fatal("duplicate charge")
		}
	}
	r := end(id, 1)
	if !reflect.DeepEqual(end(id, 1), r) {
		t.Fatal("retry")
	}
	result := r["result"].(Object)
	gold := result["gold"].(Object)
	if gold["cur"].(float64)-gold["prev"].(float64) != float64(2*min(155, s.stages[3].Gold)) {
		t.Fatal("wrong terms")
	}
	before := dailyGoalInstance(t, s, uid, "areas")["cur_val"].(float64)
	compound := instant(1)
	checkDailyUpdate(t, s, uid, compound["end"].(Object)["data"].(Object), "areas", min(15, before+1))
	second := fmt.Sprint(compound["entrust"].(Object)["data"].(Object)["entrust_id"])
	if second == id || !reflect.DeepEqual(end(second, 1), compound["end"].(Object)["data"]) {
		t.Fatal("compound settlement")
	}
	at(400)
	instant(2001)
	third := fmt.Sprint(begin(stageID(4), "1", 1)["entrust_id"])
	end(id, 2001)
	at(549)
	call(t, s, "/mission/RefreshEntrust", uid, 1, "entrust_id", third)
	at(550)
	end(third, 1)
}

// Cancellation and ordinary collection have the same wire request.
// Exercise both sides of every boundary with a new connection on retry.
func TestCancelCruiseDispatch(t *testing.T) {
	const uid = 39
	for _, elapsed := range []int64{0, 149, 150, 299, 300, 449, 450} {
		t.Run(fmt.Sprint(elapsed), func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "cancel.db")
			s := server(t, db)
			s.Store.track = true
			trainedParty(t, s, uid)
			load := func() *Player {
				t.Helper()
				p, err := saved(t.Context(), s.Store.db, uid)
				if err != nil || p == nil {
					t.Fatal(err)
				}
				return p
			}
			before := load()
			call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "3", "is_tuto", "0", "deck_type", "2")
			active := load()
			j := active.Dispatch
			if before.AP-active.AP != 3*j.Terms.Cost {
				t.Fatal("incorrect upfront fuel")
			}
			id := fmt.Sprint(j.ID)
			s.Store.now = func() time.Time { return time.Unix(j.Started+elapsed, 0) }
			collect := func() Object { return call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", id).(Object) }
			receipt := collect()
			after := load()
			completed := int(elapsed / runSeconds)
			expected := *active
			expected.advanceEnergy(j.Started + elapsed)
			expected.rewardUser(completed*j.Terms.Gold, completed*j.Terms.Team, (3-completed)*j.Terms.Cost)
			if after.dispatchActive() || after.AP != expected.AP || after.Gold != expected.Gold || after.XP != expected.XP || after.Free != before.Free {
				t.Fatal("wrong settlement", after.AP, expected.AP, after.Gold, expected.Gold)
			}
			result := receipt["result"].(Object)
			if result["user_exp"].(Object)["ap"].(Object)["cur"] != float64(after.AP) {
				t.Fatal("client fuel out of sync")
			}
			for _, hunter := range j.Deck {
				if hunter == 0 {
					continue
				}
				old := before.card(hunter).XP
				if after.card(hunter).XP != max(old, min(2900, old+completed*j.Terms.Hunter)) {
					t.Fatal("wrong hunter XP")
				}
			}
			if err := s.Store.Close(); err != nil {
				t.Fatal(err)
			}
			s = server(t, db)
			s.Store.track = true
			s.Store.now = func() time.Time { return time.Unix(j.Ends+1, 0) }
			if !reflect.DeepEqual(collect(), receipt) {
				t.Fatal("receipt changed after restart")
			}
			if got := journeyCounts(t, s.Store, uid)["dispatches"]; got != int64(completed) {
				t.Fatal(got, completed)
			}
			retry := load()
			if retry.Gold != after.Gold || retry.XP != after.XP || retry.AP != after.AP || !reflect.DeepEqual(retry.Cards, after.Cards) {
				t.Fatal("repeated refund or reward")
			}
			if _, found := call(t, s, "/lobby/Enter", uid, 1).(Object)["entrust"]; found {
				t.Fatal("dispatch still visible")
			}
			call(t, s, "/world/SetDeck", uid, 1, "deck_info", `[{"type":2,"list":[1]}]`)
			call(t, s, startPath, uid, 1, "stage_id", stageID(6))
		})
	}
}

func TestDispatchSliderLimit(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "slider.db"))
	const uid = 107
	trainedParty(t, s, uid)
	vip := call(t, s, "/reference/GetLevel", uid, 1).(Object)["vip"].([]any)
	for i, row := range vip {
		found := false
		for _, raw := range row.(Object)["benefit"].([]any) {
			b := raw.(Object)
			if b["benefit_id"] == "UNLOCK_ENTRUST_RELAY" {
				found = b["param"] == "50"
			}
		}
		if !found {
			t.Fatalf("rank %d missing 50-run limit", i)
		}
	}
	cost := s.stages[3].Cost
	fuel := func(amount int) {
		if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply { p.AP = amount; return ok(Object{}) }); err != nil {
			t.Fatal(err)
		}
	}
	begin := func(n, code int) Object {
		return call(t, s, "/mission/Entrust", uid, code, "stage_id", stageID(4), "cnt", fmt.Sprint(n), "is_tuto", "0", "deck_type", "2").(Object)
	}
	fuel(49 * cost)
	begin(50, 2001)
	fuel(51 * cost)
	begin(51, 2001)
	start := begin(50, 1)
	if len(start["list"].([]any)) != 50 || start["user"].(Object)["ap"] != float64(cost) {
		t.Fatal("incorrect run count or fuel charge")
	}
	finish := s.Store.now().Add(24 * time.Hour)
	s.Store.now = func() time.Time { return finish }
	end := call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", fmt.Sprint(start["entrust_id"])).(Object)
	checkDailyUpdate(t, s, uid, end, "areas", 15)
	gold := end["result"].(Object)["gold"].(Object)
	if gold["cur"].(float64)-gold["prev"].(float64) != float64(50*min(155, s.stages[3].Gold)) {
		t.Fatal("incorrect 50-run payout")
	}
	if dailyGoalInstance(t, s, uid, "areas")["cur_val"] != 15.0 {
		t.Fatal("dispatch clear credit")
	}
}

func TestQuickFinishRemainingRuns(t *testing.T) {
	for _, duration := range []int64{150, 145} {
		j := Dispatch{Started: 100, Ends: 100 + 50*duration, Count: 50}
		for elapsed := int64(0); elapsed <= 50*duration; elapsed++ {
			now := j.Started + elapsed
			remaining := 50 - int(elapsed/duration)
			want := (remaining + 7) / 8
			if j.quote(now) != want {
				t.Fatalf("remaining %d: got %d want %d", remaining, j.quote(now), want)
			}
			rate := j.previewRate(now)
			preview := 0
			if rate != 0 {
				preview = int(float32(j.Ends-now)/float32(rate) + 1)
			}
			if preview != want {
				t.Fatalf("remaining %d at %d: client %d want %d", remaining, now, preview, want)
			}
		}
		j.RunsPerManda = 5
		if j.quote(j.Started) != 10 {
			t.Fatal("custom rate ignored")
		}
	}
}

func TestQuickFinishCharge(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 107
	trainedParty(t, s, uid)
	now := s.Store.now()
	s.Store.now = func() time.Time { return now }
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.AP = 50 * s.stages[3].Cost
		p.Free = 7
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	start := call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "50", "is_tuto", "0", "deck_type", "2").(Object)
	id := fmt.Sprint(start["entrust_id"])
	if start["skip_price"] != 7.0 {
		t.Fatal("50 runs must cost 7")
	}
	now = now.Add(2 * time.Duration(start["complete_second"].(float64)) * time.Second)
	view := call(t, s, "/mission/RefreshEntrust", uid, 1, "entrust_id", id).(Object)
	if view["skip_price"] != 6.0 {
		t.Fatal("48 remaining must cost 6")
	}
	finish := func(price string, code int) Object {
		return call(t, s, "/mission/SkipEntrust", uid, code, "is_tuto", "0", "serial", "-1", "entrust_id", id, "is_iap_pass", "0", "use_iap_qty", price).(Object)
	}
	finish("7", 2001)
	finish("5", 2001)
	for range 2 {
		result := finish("6", 1)
		if result["skip_price"] != 0.0 || result["user"].(Object)["free_iap_qty"] != 1.0 {
			t.Fatal("wrong charge or duplicate debit")
		}
	}
}
