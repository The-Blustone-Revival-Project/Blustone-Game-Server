// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestMirageFloor(t *testing.T) {
	db := filepath.Join(t.TempDir(), "ruins.db")
	s := server(t, db)
	const uid = 66
	const info = "/mirage/GetInfo"
	opening(t, s, uid)
	ack(t, s, uid, 25, 0, 2001)
	call(t, s, info, uid, 2001, "reset", "1")
	for i := 1; i <= 25; i++ {
		winStage(t, s, uid, i)
	}
	ack(t, s, uid, 25, 0, 1)
	call(t, s, "/mission/ReqAchieveReward", uid, 1, "area_id", "Z001", "target_achieve_cnt", "30")
	peek := call(t, s, info, uid, 1, "inst_base", "1").(Object)
	if len(peek) != 1 || peek["inst_base"].(Object)["floor"] != float64(0) {
		t.Fatal("login started run")
	}
	get := func() Object { return call(t, s, info, uid, 1, "reset", "0").(Object) }
	fresh := get()
	if len(fresh["entry"].([]any)) != 2 || len(fresh["ref_stair"].(Object)["list"].([]any)) != 3 {
		t.Fatal("incomplete floor")
	}
	register := func(ids string, code int) {
		t.Helper()
		call(t, s, "/mirage/RegisterDeck", uid, code, "inst_list", ids)
	}
	register("[1,1]", 2001)
	register("[3]", 2001)
	register("[1,0,2]", 1)
	call(t, s, info, uid, 2001, "reset", "1")
	stair := 1
	end := func(hp, other, enemy, code int) Object {
		t.Helper()
		actors := fmt.Sprintf(`[{"inst_id":2,"hp_percent":%d},{"inst_id":1,"hp_percent":%d}]`, other, hp)
		return call(t, s, "/mirage/End", uid, code, "floor", "1", "stair", fmt.Sprint(stair), "remain_deck_hp", actors, "remain_enemy_hp", fmt.Sprintf("[%d,0,0,0,0]", enemy)).(Object)
	}
	claim := func(code int) Object {
		t.Helper()
		return call(t, s, "/mirage/Reward", uid, code, "floor", "1", "stair", fmt.Sprint(stair)).(Object)
	}
	revive := func(id string, code int) Object {
		return call(t, s, "/mirage/Revive", uid, code, "target_inst_id", id).(Object)
	}
	claim(2001)
	end(10001, 1, 0, 2001)
	end(5, 2, 500, 2001)
	end(0, 0, 0, 2001)
	revive("1", 2001)
	loss := end(0, 0, 4880, 1)
	checkDailyUpdate(t, s, uid, loss, "mirage", 0)
	if !reflect.DeepEqual(loss, end(0, 0, 4880, 1)) {
		t.Fatal("loss replay")
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	call(t, s, "/lobby/Enter", uid, 1)
	carry := get()
	if carry["inst_enemy"].([]any)[0].(Object)["hp_percent"] != float64(4880) || carry["entry"].([]any)[0].(Object)["mirage_remain_hp"] != float64(0) {
		t.Fatal("lost health")
	}
	register("[1,2]", 2001)
	for i, id := range []string{"1", "1", "2"} {
		row := revive(id, 1)
		if row["user"].(Object)["iap"].(Object)["free_iap_qty"] != []float64{25, 25, 15}[i] {
			t.Fatal(row)
		}
	}
	register("[1,2]", 1)
	end(0, 0, 10001, 2001)
	for ; stair <= 3; stair++ {
		result := end(300, 500, 0, 1)
		if result["state"] != float64(2) || !reflect.DeepEqual(result, end(300, 500, 0, 1)) {
			t.Fatal("win replay")
		}
		if stair == 3 {
			checkDailyUpdate(t, s, uid, result, "mirage", 1)
		} else {
			checkDailyUpdate(t, s, uid, result, "mirage", 0)
		}
		register("[2]", 2001)
		call(t, s, "/lobby/Enter", uid, 1)
		out := claim(1)
		if stair == 3 {
			checkDailyUpdate(t, s, uid, out, "mirage", 1)
		} else {
			checkDailyUpdate(t, s, uid, out, "mirage", 0)
		}
		delta := out["user"].(Object)["gold"].(Object)
		if delta["cur"].(float64)-delta["prev"].(float64) != float64(stair*100) {
			t.Fatal(out)
		}
		if stair == 3 && (out["state"] != float64(0) || out["item"].([]any)[0].(Object)["added"] != float64(500)) {
			t.Fatal(out)
		}
		claim(2001)
	}
	if len(get()["entry"].([]any)) != 0 {
		t.Fatal("enrollments not released")
	}
	offered := call(t, s, "/mirage/GetNextFloor", uid, 1).(Object)["next_floor"].(float64)
	if offered <= 1 || offered > 250 {
		t.Fatal("next floor")
	}
	call(t, s, info, uid, 2001, "reset", "1")
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	next := call(t, s, info, uid, 1, "reset", "1", "stay", "0").(Object)
	if next["inst_base"].(Object)["floor"] != offered {
		t.Fatal("wrong floor")
	}
	if call(t, s, info, uid+1, 1).(Object)["inst_base"].(Object)["floor"] != float64(0) {
		t.Fatal("isolation")
	}
}

func TestMirageNineStageDailyGoal(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 72
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		for i := 1; i <= 25; i++ {
			p.Stars[stageID(i)] = 3
		}
		p.enterRuins(now, 41, map[string]int{"009": 1})
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	end := func(stair int) Object {
		return call(t, s, "/mirage/End", uid, 1, "floor", "41", "stair", fmt.Sprint(stair),
			"remain_deck_hp", `[{"inst_id":1,"hp_percent":8000}]`, "remain_enemy_hp", "[0,0,0,0,0]").(Object)
	}
	chest := func(stair int) Object {
		return call(t, s, "/mirage/Reward", uid, 1, "floor", "41", "stair", fmt.Sprint(stair)).(Object)
	}
	for stair := 1; stair < 9; stair++ {
		checkDailyUpdate(t, s, uid, end(stair), "mirage", 0)
		checkDailyUpdate(t, s, uid, chest(stair), "mirage", 0)
	}
	checkDailyUpdate(t, s, uid, end(9), "mirage", 1)
	call(t, s, "/dailyquest/RequestReward", uid, 1, "daily_quest_id", "mirage", "target_val", "1")
	checkDailyUpdate(t, s, uid, end(9), "mirage", 1)
	// A retry and a deferred chest after rollover must not credit another day.
	s.Store.now = func() time.Time { return time.Unix(ruinsNow+daySeconds, 0) }
	checkDailyUpdate(t, s, uid, end(9), "mirage", 0)
	checkDailyUpdate(t, s, uid, chest(9), "mirage", 0)
}

func TestMirageRematchHealing(t *testing.T) {
	db := filepath.Join(t.TempDir(), "rematch.db")
	s := server(t, db)
	const uid = 71
	opening(t, s, uid)
	for i := 1; i <= 25; i++ {
		winStage(t, s, uid, i)
	}
	info := func() Object { return call(t, s, "/mirage/GetInfo", uid, 1, "reset", "0").(Object) }
	info()
	register := func(id int) { call(t, s, "/mirage/RegisterDeck", uid, 1, "inst_list", fmt.Sprintf("[%d]", id)) }
	lose := func(id int, enemies string, code int) Object {
		return call(t, s, "/mirage/End", uid, code, "floor", "1", "stair", "1", "remain_deck_hp", fmt.Sprintf(`[{"inst_id":%d,"hp_percent":0}]`, id), "remain_enemy_hp", enemies).(Object)
	}
	register(1)
	lose(1, "[0,0,2000,3000,4000]", 1)
	register(2)
	lose(2, "[0,0,10001,3000,4000]", 2001)
	lose(2, "[0,1,2500,3000,4000]", 2001)
	const healed = "[0,0,2500,10000,1500]"
	receipt := lose(2, healed, 1)
	if receipt["state"] != 1.0 {
		t.Fatal(receipt)
	}
	checkDailyUpdate(t, s, uid, receipt, "mirage", 0)
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	view := info()
	for i, want := range []float64{0, 0, 2500, 10000, 1500} {
		if got := view["inst_enemy"].([]any)[i].(Object)["hp_percent"]; got != want {
			t.Fatalf("slot %d: got %v, want %v", i, got, want)
		}
	}
	if !reflect.DeepEqual(receipt, lose(2, healed, 1)) {
		t.Fatal("loss retry changed receipt")
	}
	call(t, s, "/mirage/Reward", uid, 2001, "floor", "1", "stair", "1")
}
