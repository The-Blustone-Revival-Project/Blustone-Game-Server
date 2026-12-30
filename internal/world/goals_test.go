// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// Compare the actual action response, before a lobby refresh, with
// the independently loaded quest list including the seven-goal bonus.
func checkDailyUpdate(t *testing.T, s *Server, uid int, out Object, id string, want float64) {
	t.Helper()
	rows, _ := out["daily_quest"].([]any)
	if !reflect.DeepEqual(rows, call(t, s, "/dailyquest/GetInstList", uid, 1)) {
		t.Fatalf("%s: response differs from persisted daily goals: %v", id, rows)
	}
	for _, raw := range rows {
		row := raw.(Object)
		if row["daily_quest_id"] == id {
			if row["cur_val"] != want {
				t.Fatalf("%s: got %v, want %v", id, row, want)
			}
			return
		}
	}
	t.Fatalf("missing %s", id)
}

func dailyGoalInstance(t *testing.T, s *Server, uid int, id string) Object {
	t.Helper()
	for _, raw := range call(t, s, "/dailyquest/GetInstList", uid, 1).([]any) {
		row := raw.(Object)
		if row["daily_quest_id"] == id {
			return row
		}
	}
	t.Fatalf("missing daily goal %s", id)
	return nil
}

func TestGoals(t *testing.T) {
	db := filepath.Join(t.TempDir(), "goals.db")
	s := server(t, db)
	daily := func(code int) {
		call(t, s, "/dailyquest/RequestReward", 67, code, "daily_quest_id", "areas", "target_val", "15")
	}
	linear := func(code int) {
		call(t, s, "/linearquest/Reward", 67, code, "serial", "1", "id", "cruise_area", "target_val", "10")
	}
	goal := func(id string, code int) {
		row := call(t, s, "/achievement/Reward", 67, code, "achievement_id", id, "target_step", "1").(Object)
		if code == 1 {
			if row["id"] != id || row["inst"].(Object)["last_step"] != float64(1) {
				t.Fatal("missing claimed goal")
			}
			user := row["reward"].(Object)["user"].(Object)
			if user["bp"] != nil || user["ap"] != nil || user["gold"] == nil {
				t.Fatal("unexpected goal balances")
			}
		}
	}
	daily(2001)
	linear(2001)
	goal("snowfields", 2001)
	trainedParty(t, s, 67)
	rows := call(t, s, "/achievement/GetInstList", 67, 1).([]any)
	if len(rows) != 3 || rows[0].(Object)["inst"].(Object)["cur_val"] != float64(5) || rows[1].(Object)["inst"].(Object)["cur_val"] != float64(3) {
		t.Fatal(rows)
	}
	balance := func() float64 { return call(t, s, "/lobby/Enter", 67, 1).(Object)["user"].(Object)["gold"].(float64) }
	prev := balance()
	daily(2001)
	goal("snowfields", 1)
	goal("company", 2001)
	goal("summit", 2001)
	linear(2001)
	if balance()-prev != 200 {
		t.Fatal("daily and goal currency")
	}
	for i := 6; i <= 10; i++ {
		winStage(t, s, 67, i)
	}
	prev = balance()
	linear(1)
	if balance()-prev != 7000 {
		t.Fatal("linear currency")
	}
	s.Store.Close()
	s = server(t, db)
	daily(2001)
	goal("snowfields", 2001)
	linear(2001)
	if call(t, s, "/achievement/GetInstList", 67, 1).([]any)[0].(Object)["inst"].(Object)["last_step"] != float64(1) {
		t.Fatal("lost claim")
	}
	call(t, s, "/achievement/Reward", 68, 2001, "achievement_id", "snowfields", "target_step", "1")
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	daily(2001)
	if dailyGoalInstance(t, s, 67, "areas")["cur_val"] != float64(0) {
		t.Fatal("stale daily progress")
	}
	winStage(t, s, 67, 8)
	daily(2001)
}

func TestRecruitGoalMagnifier(t *testing.T) {
	s := server(t, ":memory:")
	refs := call(t, s, "/dailyquest/GetRefList", 79, 1).([]any)
	var reward struct {
		Items []struct {
			Ref string `json:"ref_id"`
			Qty int
		} `json:"item_list"`
	}
	for _, raw := range refs {
		row := raw.(Object)
		if row["id"] == "recruit" {
			if err := json.Unmarshal([]byte(row["reward"].(string)), &reward); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(reward.Items) != 1 || reward.Items[0].Ref != "STP1" || reward.Items[0].Qty != 3 {
		t.Fatal(reward)
	}
	icons := map[string]string{}
	for _, raw := range call(t, s, "/reference/GetItem", 79, 1).(Object)["item"].([]any) {
		row := raw.(Object)
		icons[row["id"].(string)], _ = row["thumbnail_id"].(string)
	}
	if icons[reward.Items[0].Ref] != "IT_LQ" || icons["local_special_request"] != "IT_RANBOX" {
		t.Fatal("wrong magnifier or unrelated chest thumbnail")
	}
}

func TestDailySummary(t *testing.T) {
	db := filepath.Join(t.TempDir(), "summary.db")
	s := server(t, db)
	refs := call(t, s, "/dailyquest/GetRefList", 79, 1).([]any)
	if len(refs) != 10 || refs[9].(Object)["type"] != 1.0 {
		t.Fatal(refs)
	}
	want := []string{"fuel", "search", "abyss", "mirage", "challenge", "recruit", "skills", "areas", "fish", "TODAY_QUEST"}
	for i, id := range want {
		row := refs[i].(Object)
		if row["id"] != id || row["serial"] != float64(i+1) {
			t.Fatalf("goal %d: %v", i, row)
		}
	}
	opening(t, s, 79)
	call(t, s, startPath, 79, 1, "stage_id", stageID(1))
	settle := func() Object {
		return call(t, s, endPath, 79, 1, "stage_id", stageID(1), "deck_type", "1", "play_info", `{"clear":1}`).(Object)
	}
	result := settle()
	checkDailyUpdate(t, s, 79, result, "areas", 1)
	if result["linear_quest"].([]any)[0].(Object)["cur_val"] != 1.0 {
		t.Fatal("missing Cruise progress")
	}
	claim := func(code int) Object {
		return call(t, s, "/dailyquest/RequestReward", 79, code, "daily_quest_id", "TODAY_QUEST", "target_val", "7").(Object)
	}
	claim(2001)
	_, err := s.Store.apply(t.Context(), 79, func(p *Player, _ int64) Reply {
		p.daily = s.balance.daily
		for _, g := range p.daily[:8] {
			p.advanceDaily(g.ID, g.Target)
		}
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Finishing several activities before opening Goals must not pre-credit
	// the next collection. Both native views animate the saved count plus one.
	checkDailyUpdate(t, s, 79, settle(), "TODAY_QUEST", 0)
	claim(2001)
	for i, g := range s.balance.daily[:7] {
		if i == 6 {
			s.Store.Close()
			s = server(t, db)
			checkDailyUpdate(t, s, 79, settle(), "TODAY_QUEST", 6)
			claim(2001)
		}
		out := call(t, s, "/dailyquest/RequestReward", 79, 1, "daily_quest_id", g.ID, "target_val", strconv.Itoa(g.Target)).(Object)
		checkDailyUpdate(t, s, 79, out, "TODAY_QUEST", float64(i+1))
	}
	checkDailyUpdate(t, s, 79, settle(), "TODAY_QUEST", 7)
	receipt := claim(1)
	checkDailyUpdate(t, s, 79, receipt, "TODAY_QUEST", 0)
	u := receipt["reward"].(Object)["user"].(Object)
	for key, want := range map[string]float64{"free_iap": 5, "vip_exp": 20} {
		pair := u[key].(Object)
		if pair["cur"].(float64)-pair["prev"].(float64) != want {
			t.Fatal(u)
		}
	}
	if receipt["reward"].(Object)["item"].([]any)[0].(Object)["ref_id"] != "LU003" {
		t.Fatal(receipt)
	}
	s.Store.Close()
	s = server(t, db)
	bonus := dailyGoalInstance(t, s, 79, "TODAY_QUEST")
	if bonus["cur_val"] != 0.0 || bonus["is_rewarded"] != 1.0 {
		t.Fatal(bonus)
	}
	more := call(t, s, "/dailyquest/RequestReward", 79, 1, "daily_quest_id", "areas", "target_val", "15").(Object)
	checkDailyUpdate(t, s, 79, more, "TODAY_QUEST", 0)
	call(t, s, "/dailyquest/RequestReward", 79, 2001, "daily_quest_id", "areas", "target_val", "15")
	if claim(1)["reward"].(Object)["item"] != nil {
		t.Fatal("duplicate grant")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	claim(2001)
	checkDailyUpdate(t, s, 79, settle(), "areas", 0)
	for _, r := range call(t, s, "/dailyquest/GetInstList", 79, 1).([]any) {
		if r.(Object)["cur_val"] != 0.0 || r.(Object)["is_rewarded"] != 0.0 {
			t.Fatal(r)
		}
	}
}

func TestCruiseMajorGoal(t *testing.T) {
	db := filepath.Join(t.TempDir(), "major.db")
	s := server(t, db)
	const uid = 93
	advance := func(stage int, legacy bool) {
		t.Helper()
		_, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
			for i := len(p.Stars) + 1; i <= stage; i++ {
				p.Stars[stageID(i)] = 3
			}
			if legacy {
				p.Journal.CruiseGoal = 0
			}
			return ok(nil)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	current := func() Object {
		return call(t, s, "/lobby/Enter", uid, 1).(Object)["linear_quest"].([]any)[0].(Object)
	}
	claim := func(serial, target string, code int) Object {
		return call(t, s, "/linearquest/Reward", uid, code, "serial", serial, "id", "cruise_area", "target_val", target).(Object)
	}
	advance(465, true)
	goal := current()
	if goal["title"] != "Clear Stage 470" || goal["cur_val"] != 465.0 || goal["target_val"] != 470.0 || goal["serial"] != 47.0 {
		t.Fatal(goal)
	}
	claim("47", "470", 2001)
	advance(470, false)
	claim("47", "460", 2001)
	claim("46", "460", 2001)
	claim("47", "470", 1)
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	if current()["target_val"] != 480.0 {
		t.Fatal("lost milestone at daily rollover")
	}
	advance(500, false)
	claim("50", "500", 2001)
	claim("48", "480", 1)
	claim("49", "490", 1)
	if current()["cur_val"] != 500.0 {
		t.Fatal("lost final claim during rewind")
	}
	terminal := claim("50", "500", 1)["linear_quest"].([]any)
	if len(terminal) != 1 || terminal[0].(Object)["id"] != "" {
		t.Fatal(terminal)
	}
	claim("50", "500", 2001)
	advance(500, false)
	if current()["id"] != "" {
		t.Fatal("rewind reopened major goal")
	}
	advance(400, true)
	if current()["id"] != "" {
		t.Fatal("legacy cleared save reopened major goal")
	}
}
