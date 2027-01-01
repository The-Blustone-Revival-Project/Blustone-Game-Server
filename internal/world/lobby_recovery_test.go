// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLobbyRecoveryCruise(t *testing.T) {
	s := server(t, ":memory:")
	opening(t, s, 9)
	call(t, s, startPath, 9, 1, "stage_id", stageID(1))
	call(t, s, "/lobby/GetNotiInfo", 9, 1, "defense_endtime", "0")
	if call(t, s, startPath, 9, 1, "stage_id", stageID(1)).(Object)["idempotent"] != true {
		t.Fatal("background poll canceled a fight")
	}
	for range 2 {
		u := call(t, s, "/lobby/Enter", 9, 1).(Object)["user"].(Object)
		if u["ap"] != 50.0 || u["ap_charge_time"] != 0.0 || u["gold"] != 10000.0 {
			t.Fatal(u)
		}
	}
	call(t, s, endPath, 9, 2001, "stage_id", stageID(1), "play_info", `{"clear":1}`)
	call(t, s, "/world/SetDeck", 9, 1, "deck_info", `[{"type":1,"list":[2,1]}]`)
}

func TestLobbyRecoveryAbyss(t *testing.T) {
	s := server(t, ":memory:")
	s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
	opening(t, s, 82)
	for i := 1; i <= 17; i++ {
		winStage(t, s, 82, i)
	}
	ack(t, s, 82, 4, 0, 1)
	fuel := func() any { return call(t, s, "/lobby/Enter", 82, 1).(Object)["user"].(Object)["ap"] }
	entries := func() any {
		for _, row := range call(t, s, "/lobby/GetAbyss", 82, 1).(Object)["list"].([]any) {
			if row.(Object)["abyss_id"] == cavern {
				return row.(Object)["remain_try_cnt"]
			}
		}
		t.Fatal("missing cavern")
		return nil
	}
	ap, attempts := fuel(), entries()
	call(t, s, "/abyss/Start", 82, 1, "abyss_id", cavern, "stage_id", "a_01_01", "friend_leader_id", "0", "friend_pvid", "0", "vfid", lantern)
	if entries() == attempts {
		t.Fatal("entry not reserved")
	}
	for range 2 {
		if fuel() != ap || entries() != attempts {
			t.Fatal("login snapshots did not restore fuel and entry exactly once")
		}
	}
}

func TestLobbyRecoveryClub(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := liveServer(t, filepath.Join(t.TempDir(), "live.db"), &now, "")
	enroll(t, s, 42)
	enroll(t, s, 43)
	call(t, s, "/arena/FindRival", 42, 1)
	challenge(t, s, 42, 43, 0, 1)
	victory(t, s, 42, 43, "0", 1)
	call(t, s, "/arena/FindRival", 42, 1)
	bp := challenge(t, s, 42, 43, 0, 1).(Object)["user"].(Object)["bp"]
	for range 2 {
		lobby := call(t, s, "/lobby/Enter", 42, 1).(Object)
		b := lobby["battle"].(Object)
		if b["lose"] != 1.0 || b["win"] != 1.0 || b["rating_point"] != 5.0 || lobby["rating_point"] != 5.0 || lobby["user"].(Object)["bp"] != bp {
			t.Fatal(b)
		}
	}
	victory(t, s, 42, 43, "0", 2001)
	rows := call(t, s, "/arena/GetDefenseList", 43, 1).(Object)["arena"].(Object)["defense_list"].([]any)
	if len(rows) != 2 || rows[0].(Object)["defense"].(Object)["is_win"] != 1.0 {
		t.Fatal(rows)
	}
	call(t, s, "/arena/FindRival", 42, 1)
	challenge(t, s, 42, 43, 0, 1)
	now = time.Unix(((clubSeason(now.Unix())+1)*7-3)*daySeconds, 0)
	for range 2 {
		lobby := call(t, s, "/lobby/Enter", 42, 1).(Object)
		if lobby["user"].(Object)["bp"] != 7.0 || lobby["battle"].(Object)["lose"] != 0.0 {
			t.Fatal("season cutoff must refund once without charging a loss")
		}
	}
}

func TestLobbyRecoveryReservedTerms(t *testing.T) {
	s := server(t, ":memory:")
	p := fresh(42, abyssSunday)
	b := Battle{Stage: Stage{ID: "a_01_01", Cost: 30}, ForfeitFuel: true, ForfeitEntry: true}
	day := p.Supply.rewardDay(abyssSunday)
	p.Abyss.Day, p.Abyss.Reset, p.Abyss.Active = day, 1, &b
	ap := p.AP
	s.recoverBattles(p, abyssSunday)
	if p.AP != ap || p.Abyss.Remaining != 0 || p.Abyss.Active != nil {
		t.Fatal("login ignored the non-refundable reservation")
	}
	b.ForfeitEntry = false
	p.Abyss.Active = &b
	s.recoverBattles(p, abyssSunday)
	if p.Abyss.Remaining != 1 || p.Abyss.Reset != 1 || p.AP != ap {
		t.Fatal("paid entry refund must preserve the purchase and fuel policy")
	}
	p.Abyss.Remaining, p.Abyss.Active = 0, &b
	s.recoverBattles(p, abyssSunday+daySeconds)
	if p.Abyss.Remaining != s.abysses[0].free || p.Abyss.Reset != 0 {
		t.Fatal("expired paid entry carried over to the next day")
	}
}
