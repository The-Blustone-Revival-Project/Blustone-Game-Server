// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestDailySignInTickets(t *testing.T) {
	const uid = 704
	db := filepath.Join(t.TempDir(), "sign-in-tickets.db")
	s := server(t, db)
	now := time.Unix(1800000000, 0)
	s.Store.now = func() time.Time { return now }
	trainedParty(t, s, uid)
	tickets := map[string]string{}
	for day := 1; day <= 28; day++ {
		res := call(t, s, "/supply/LoginBonusReward", uid, 1, "target_cnt", strconv.Itoa(day)).(Object)
		if day%7 == 0 {
			item := res["reward"].(Object)["item"].([]any)[0].(Object)
			tickets[item["ref_id"].(string)] = strconv.Itoa(int(item["inst_id"].(float64)))
		}
		now = now.Add(24 * time.Hour)
	}

	// Exercise both kinds of unlock while the selection tickets are held.
	s.balance.recruitment.Active = []string{"christmas"}
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		for _, ref := range []string{"010", "022", "026", "097", "082", "038"} {
			p.Book[ref] = s.birth[ref]
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	lobby := call(t, s, "/lobby/Enter", uid, 1).(Object)
	three := lobby["gacha_specific"].([]any)
	four := lobby["gacha_specific_only_4"].([]any)
	refresh := call(t, s, "/supply/RefreshSpecialList", uid, 1).(Object)
	if len(three) != 30 || len(four) != 27 || !reflect.DeepEqual(three, refresh["gacha_specific"]) ||
		!reflect.DeepEqual(three, call(t, s, "/shop/GachaSpecificList", uid, 1)) {
		t.Fatal("selection roster missing or inconsistent")
	}
	for _, list := range [][]any{three, four} {
		for _, ref := range list {
			if s.balance.recruitment.restricted[ref.(string)] {
				t.Fatal("restricted ticket option", ref)
			}
		}
	}
	logs := captureRecruitments(s)
	premium := func(ref, kind, count string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/GachaPremium", uid, code, "gacha_type", kind, "cnt", count,
			"item_inst_id", tickets[ref], "bonus_level", "0").(Object)
	}
	premium("GC7", "4", "1", 2001)
	for _, remaining := range []int{1, 0} {
		pull := premium("GC7", "3", "1", 1)
		checkDailyUpdate(t, s, uid, pull, "recruit", 1)
		if pull["card"].(Object)["rank"] != float64(2) {
			t.Fatal("wrong two-star ticket rank")
		}
		found := false
		for _, raw := range call(t, s, "/lobby/GetItemInven", uid, 1).(Object)["item"].([]any) {
			item := raw.(Object)
			if item["ref_id"] == "GC7" {
				found = true
				if item["qty"] != float64(remaining) {
					t.Fatal("wrong remaining ticket quantity", item)
				}
			}
		}
		if found != (remaining > 0) {
			t.Fatal("ticket row must exist exactly while tickets remain")
		}
	}
	premium("GC7", "3", "1", 2001)
	premium("GC10", "7", "1", 2001)
	premium("GC10", "1", "11", 2001)
	if len(premium("GC10", "7", "11", 1)["card"].([]any)) != 11 {
		t.Fatal("expected ten plus one")
	}
	call(t, s, "/shop/GetGachaEventRef2", uid, 1)
	premium("GC10", "7", "11", 2001)

	if events := logs(t); len(events) != 13 || events[0]["ticket"] != "GC7" || events[12]["ticket"] != "GC10" || events[12]["source"] != "ticket" {
		t.Fatal(events)
	}
	const use = "/world/UseItem"
	for _, choice := range []struct {
		ref           string
		rank          int
		hunter, wrong string
	}{
		{"GC9", 3, three[0].(string), four[0].(string)},
		{"GC12", 4, four[0].(string), three[0].(string)},
	} {
		logs = captureRecruitments(s)
		id := tickets[choice.ref]
		// A forged same-rarity selection cannot bypass the pool or spend a ticket.
		for _, restricted := range []string{"051", "047", "097", "010", "082", "038"} {
			call(t, s, use, uid, 2001, "inst_id", id, "target_ref_id", restricted)
		}
		call(t, s, use, uid, 2001, "inst_id", id, "target_ref_id", choice.wrong)
		call(t, s, use, uid, 2001, "inst_id", id, "target_ref_id", choice.hunter, "target_id", "1", "qty", "1")
		call(t, s, use, uid+1, 2001, "inst_id", id, "target_ref_id", choice.hunter)
		result := call(t, s, use, uid, 1, "inst_id", id, "target_ref_id", choice.hunter).(Object)
		card := result["gacha"].(Object)["card"].([]any)[0].(Object)
		used := result["consumed_item_list"].([]any)[0].(Object)
		if card["ref_id"] != choice.hunter || card["rank"] != float64(choice.rank) ||
			strconv.Itoa(int(used["inst_id"].(float64))) != id || used["qty"] != float64(1) {
			t.Fatal("wrong selection or ticket", result)
		}
		if events := logs(t); len(events) != 1 || events[0]["source"] != "selection" || events[0]["ticket"] != choice.ref {
			t.Fatal(events)
		}
		call(t, s, use, uid, 2001, "inst_id", id, "target_ref_id", choice.hunter)
	}
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return now }
	for _, row := range call(t, s, "/lobby/GetItemInven", uid, 1).(Object)["item"].([]any) {
		if _, exists := tickets[row.(Object)["ref_id"].(string)]; exists {
			t.Fatal("spent ticket restored")
		}
	}
	if len(call(t, s, "/lobby/GetCardInven", uid, 1).([]any)) != 3+2+11+1+1 {
		t.Fatal("unexpected roster size")
	}
	if call(t, s, "/lobby/Enter", uid, 1).(Object)["user"].(Object)["free_iap_qty"] != float64(220) {
		t.Fatal("ticket charged Manda")
	}
	checkMileage(t, s, uid, 0, 0, 0)
}
