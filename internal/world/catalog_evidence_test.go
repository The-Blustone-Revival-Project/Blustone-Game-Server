// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestRupeeExchange(t *testing.T) {
	s := server(t, ":memory:")
	now := abyssSunday
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	var xp uint32
	s.Validate = func(_ context.Context, id uint32, _ string) (Identity, error) {
		return Identity{Valid: true, PVID: id, VIP: &xp}, nil
	}
	refs := call(t, s, "/reference/GetItem", 42, 1).(Object)
	goldIDs := []string{}
	for _, row := range refs["item"].([]any) {
		item := row.(Object)
		if item["use_type"] == 11.0 {
			goldIDs = append(goldIDs, item["id"].(string))
			if item["effect"] != "5000" {
				t.Fatal(item)
			}
		}
	}
	if len(goldIDs) != 1 || goldIDs[0] != rupeeID {
		t.Fatal(goldIDs)
	}
	found := false
	for _, r := range refs["global_item"].([]any) {
		offer := r.(Object)
		if offer["item_id"] != rupeeID {
			continue
		}
		found = true
		if offer["buy_limit"] != 5.0 || offer["ticket_ref_id"] != "local_rupee_coupon" || len(offer["price_list"].([]any)) != 21 {
			t.Fatal(offer)
		}
	}
	if !found {
		t.Fatal("no rupee exchange")
	}
	if _, err := s.Store.apply(t.Context(), 42, func(p *Player, _ int64) Reply {
		p.Free = 150
		p.Items = []Item{{ID: 3, Ref: "local_rupee_coupon", Qty: 1}}
		p.NextID = 4
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	buy := func(method, id string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/BuyGlobalItem", 42, code, "target_ref_id", rupeeID, "price_type", method, "qty", "1", "item_inst_id", id).(Object)
	}
	buy("2", "0", 2001)
	buy("4", "3", 1)
	buy("4", "3", 2001)
	for i := 2; i <= 21; i++ {
		if i == 6 {
			buy("1", "0", 2001)
			xp = uint32(s.fuel.purchases[12].minimum)
		}
		user := buy("1", "0", 1)["user"].(Object)
		if user["gold"].(Object)["cur"] != float64(10000+5000*i) || user["iap"].(Object)["free_iap_qty"] != float64(150-5*(i-1)) {
			t.Fatal(user)
		}
	}
	buy("1", "0", 2001)
	now += daySeconds
	buy("1", "0", 1)
}

func TestTeamProgressionAndChest(t *testing.T) {
	s := server(t, ":memory:")
	levels := call(t, s, "/reference/GetLevel", 42, 1).(Object)["user"].([]any)
	if len(levels) != 150 || teamThresholds[149] != 1825*(86400/apInterval+4*baseFuel)*30/12 || teamLevel(2000000) != 150 {
		t.Fatal("team cap")
	}
	for i, r := range levels {
		xp := int(r.(Object)["min_exp"].(float64))
		if teamLevel(xp) != i+1 || teamLevel(xp-1) != i {
			t.Fatal(i, xp)
		}
	}
	legacy := Player{XP: 9900 + teamThresholds[100] - teamThresholds[99], MaxAP: 149, AP: 25}
	legacy.migrateTeamXP()
	legacy.migrateTeamXP()
	if teamLevel(legacy.XP) != 101 || legacy.AP != 25 || legacy.MaxAP != 150 {
		t.Fatal("legacy XP overflow lost or paid twice")
	}
	for _, old := range []int{0, 1050, 5555, 9899, 9900, 10000} {
		p := Player{XP: old, MaxAP: 149, AP: 1}
		p.migrateTeamXP()
		once := p.XP
		p.migrateTeamXP()
		if teamLevel(p.XP) != min(100, 1+old/100) || once != p.XP || p.AP != 1 || p.MaxAP != 149 {
			t.Fatal(old, once, p.XP)
		}
	}
	p := fresh(42, 0)
	for i := 461; i <= 470; i++ {
		p.Stars[stageID(i)] = 3
	}
	f := url.Values{"area_id": {"Z047"}, "target_achieve_cnt": {"30"}}
	for range 2 {
		if p.claimChest(f, s.rewards.Chests).Code != 1 || p.Free != 30 {
			t.Fatal(p.Free)
		}
	}
}

func TestDiscoveryBonuses(t *testing.T) {
	s := server(t, ":memory:")
	c := Card{Ref: "025", Rank: 2}
	base, _ := s.strength.project(c, "")
	book := map[string]int{"017": 1, "021": 2, "009": 1, "025": 2, "004": 1, "026": 0, "004_1": 5}
	got, _ := s.strength.projectHunter(c, "", nil, book)
	for _, key := range []string{"hp", "atk", "def", "crt_dmg"} {
		n, _ := strconv.Atoi(base[key].(string))
		want := n * 101 / 100
		if key == "crt_dmg" {
			want = n + 2
		}
		if got[key] != strconv.Itoa(want) {
			t.Errorf("%s got %v want %d", key, got[key], want)
		}
	}
	book["017"] = 5
	if again, _ := s.strength.projectHunter(c, "", nil, book); again["crt_dmg"] != got["crt_dmg"] {
		t.Fatal("rank changed discovery count")
	}
}

func TestLegendGift(t *testing.T) {
	s := server(t, ":memory:")
	xp := uint32(s.fuel.purchases[13].minimum) - 1
	s.Validate = func(_ context.Context, id uint32, _ string) (Identity, error) {
		return Identity{Valid: true, PVID: id, VIP: &xp}, nil
	}
	const id = 83
	read := func() int { return len(call(t, s, "/lobby/GetCardInven", id, 1).([]any)) }
	if read() != 2 {
		t.Fatal("early gift")
	}
	xp++
	if read() != 3 || read() != 3 {
		t.Fatal("gift or replay")
	}
	if _, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply {
		if !p.VincentGranted || p.Book["010"] != 4 || p.Cards[2].Ref != "010" || p.Cards[2].Rank != 4 {
			t.Fatal("missing Legend gift")
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	p := fresh(85, 0)
	p.Supply.PlatformVIP = &xp
	p.Cards = make([]Card, 100)
	s.grantLegendHunter(p, 1)
	if p.VincentGranted || len(p.Cards) != 100 {
		t.Fatal("full roster")
	}
	p.Cards = p.Cards[:99]
	s.grantLegendHunter(p, 1)
	if !p.VincentGranted || len(p.Cards) != 100 {
		t.Fatal("deferred gift")
	}
}
