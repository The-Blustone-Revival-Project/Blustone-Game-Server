// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRupeeTrainerAtHunterCapacity(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "trainers.db"))
	s.stock[0].RandomCount = 0 // Always include the trainer in this rotation.
	const uid, shop = 42, "local_market_rupee"
	opening(t, s, uid)
	for i := 1; i <= 21; i++ {
		winStage(t, s, uid, i)
	}
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		p.Gold = 100000
		for p.hunterSlotsLeft() > 0 {
			p.issue("017", 1, 0, now)
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	rows := call(t, s, "/shop/Refresh", uid, 1, "shop_id", shop).(Object)["item_list"].([]any)
	for _, raw := range rows {
		r := raw.(Object)
		if r["item_id"] != "901" {
			continue
		}
		out := call(t, s, "/shop/BuyItem", uid, 1, "shop_id", shop, "item_id", "901",
			"price", fmt.Sprint(r["price"]), "serial", fmt.Sprintf("%.0f", r["serial"]), "cnt", "1").(Object)
		cards := out["add_result"].(Object)["card"].([]any)
		if len(cards) != 1 || cards[0].(Object)["ref_id"] != "901" {
			t.Fatal(cards)
		}
		id := int(cards[0].(Object)["inst_id"].(float64))
		if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
			if p.card(id) == nil || p.Gold != 100000-int(r["price"].(float64)) ||
				p.hunterCount() != hunterCapacity || p.canRecruit(1, false) {
				t.Error("trainer purchase must charge once and leave the hunter roster full")
			}
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("missing rupee trainer offer")
}

func TestMarket(t *testing.T) {
	db := filepath.Join(t.TempDir(), "market.db")
	s := server(t, db)
	// Exercise every purchase path without depending on a particular sample.
	s.stock[0].RandomCount = 0
	const uid = 42
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	at := func(hours int) { s.Store.now = func() time.Time { return start.Add(time.Duration(hours) * time.Hour) } }
	at(0)
	opening(t, s, uid)
	refresh := func(shop string) Object {
		return call(t, s, "/shop/Refresh", uid, 1, "shop_id", "local_market_"+shop).(Object)
	}
	offerFor := func(shop, item string) Object {
		t.Helper()
		for _, r := range refresh(shop)["item_list"].([]any) {
			if r.(Object)["item_id"] == item {
				return r.(Object)
			}
		}
		t.Fatal("not listed", shop, item)
		return nil
	}
	buy := func(shop string, r Object, code int) Object {
		t.Helper()
		return call(t, s, "/shop/BuyItem", uid, code, "shop_id", "local_market_"+shop, "item_id", fmt.Sprint(r["item_id"]), "price", fmt.Sprint(r["price"]), "cnt", "1", "serial", fmt.Sprintf("%.0f", r["serial"])).(Object)
	}
	reset := func(shop, price string, code int) Object {
		return call(t, s, "/shop/Reset", uid, code, "shop_id", "local_market_"+shop, "price", price).(Object)
	}
	const metal = "local_skill_metal_low"
	before := offerFor("rupee", metal)
	buy("rupee", before, 2001)
	reset("rupee", "5", 2001)
	for i := 1; i <= 21; i++ {
		winStage(t, s, uid, i)
	}
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.Gold, p.Free = 30000, 100
		p.grantStack("EM02", 600)
		p.grantStack("LCOIN", 16)
		p.grantStack("HMEDAL", 200)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	mirage := refresh("mirage")
	ref := call(t, s, "/reference/GetShop", uid, 1).(Object)
	prices := map[string]int{}
	rows, _ := ref["reset_price"].([]any)
	for _, raw := range rows {
		row := raw.(Object)
		prices[row["shop_id"].(string)] = int(row["price"].(float64))
	}
	for _, shop := range s.stock {
		if prices[shop.ID] != shop.Reset {
			t.Fatalf("%s advertises reset price %d, server charges %d", shop.ID, prices[shop.ID], shop.Reset)
		}
	}
	refs := ref["list"].([]any)
	for _, v := range refs {
		r := v.(Object)
		switch r["id"] {
		case "local_market_rupee":
			if r["refresh_interval"] != float64(8*3600) {
				t.Fatal(r)
			}
		case "local_market_mirage":
			if r["refresh_interval"] != float64(daySeconds) {
				t.Fatal(r)
			}
		}
	}
	if len(mirage["item_list"].([]any)) != 12 || mirage["refresh_datetime"] != float64(start.Add(23*time.Hour).Unix()) {
		t.Fatal("Mirage schedule", mirage)
	}

	trace := offerFor("mirage", "local_library_trace_046")
	result := buy("mirage", trace, 1)
	if result["consume_result"].(Object)["item"].([]any)[0].(Object)["qty"] != float64(300) ||
		result["add_result"].(Object)["item"].([]any)[0].(Object)["added"] != float64(3) {
		t.Fatal(result)
	}
	buy("mirage", trace, 2001)
	fake := offerFor("rupee", metal)
	fake["price"] = 1
	buy("rupee", fake, 2001)
	buy("rupee", Object{"item_id": "unknown", "price": 1000, "serial": before["serial"]}, 2001)
	receipt := buy("rupee", before, 1)
	if receipt["user"].(Object)["gold"].(Object)["cur"] != float64(29000) || receipt["add_result"].(Object)["item"].([]any)[0].(Object)["added"] != float64(5) {
		t.Fatal(receipt)
	}
	buy("rupee", before, 2001)
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	s.stock[0].RandomCount = 0
	at(0)
	if offerFor("rupee", metal)["sold_out"] != true {
		t.Fatal("reopened sold lot")
	}
	other := call(t, s, "/lobby/GetShopInst", uid+1, 1).(Object)["list"].([]any)
	for _, v := range other[0].(Object)["item_list"].([]any) {
		if v.(Object)["sold_out"] != false {
			t.Fatal("shared inventory")
		}
	}
	deadline := refresh("rupee")["refresh_datetime"]
	reset("rupee", "1", 2001)
	if row := reset("rupee", fmt.Sprint(prices["local_market_rupee"]), 1); row["reset_cnt"] != float64(1) || row["refresh_datetime"] != deadline || row["user"].(Object)["iap"].(Object)["free_iap_qty"] != float64(95) {
		t.Fatal(row)
	}
	reset("fight_chips", "5", 2001)
	reset("rupee", "5", 2001)
	buy("rupee", before, 2001)
	buy("rupee", offerFor("rupee", metal), 1)
	for i := 0; i < 2; i++ {
		call(t, s, "/shop/BuyGlobalItem", uid, 1, "qty", "1", "target_ref_id", "local_ap", "price_type", "2", "item_inst_id", "0")
	}
	buy("rupee", offerFor("rupee", "local_ap"), 1)
	call(t, s, "/shop/BuyGlobalItem", uid, 2001, "qty", "1", "target_ref_id", "local_ap", "price_type", "2", "item_inst_id", "0")
	card := buy("secret", offerFor("secret", "904"), 1)
	tr := card["add_result"].(Object)["card"].([]any)[0].(Object)
	if tr["rank"] != float64(4) || card["consume_result"].(Object)["item"].([]any)[0].(Object)["qty"] != float64(16) {
		t.Fatal(card)
	}
	call(t, s, "/card_handler/SetLeader", uid, 2001, "target_inst_id", fmt.Sprint(tr["inst_id"]))
	buy("secret", offerFor("secret", "904"), 2001)
	const crystal = "local_metron_crystal"
	// Use the original listing for both purchases, as the stock client does.
	for _, tc := range []struct{ shop, item string }{
		{"manda", crystal}, {"medal", crystal}, {"medal", "AIRSHIP_TICKET"},
	} {
		first := offerFor(tc.shop, tc.item)
		buy(tc.shop, first, 1)
		buy(tc.shop, first, 1)
		buy(tc.shop, first, 2001)
		if row := offerFor(tc.shop, tc.item); row["sold_out"] != true || row["serial"] != first["serial"] {
			t.Fatal("weekly cap or serial changed", tc, row)
		}
	}
	stale := offerFor("rupee", "local_skill_shell_low")
	if deadline != float64(start.Add(7*time.Hour).Unix()) {
		t.Fatal(deadline)
	}
	at(6)
	if offerFor("mirage", "local_library_trace_046")["sold_out"] != true {
		t.Fatal("early Mirage refresh")
	}
	at(7)
	buy("rupee", stale, 2001)
	if offerFor("rupee", metal)["sold_out"] != false {
		t.Fatal("new rotation did not restock metal")
	}
	at(24)
	buy("mirage", trace, 2001)
	buy("mirage", offerFor("mirage", "local_library_trace_046"), 1)
	if offerFor("rupee", metal)["sold_out"] != false || offerFor("manda", crystal)["sold_out"] != true {
		t.Fatal("daily rollover")
	}
	buy("rupee", offerFor("rupee", "901"), 1)
	buy("manda", offerFor("manda", "901"), 1)
	reset("fight_chips", "5", 1)
	at(24 * 5)
	if offerFor("manda", crystal)["sold_out"] != false {
		t.Fatal("week rollover")
	}
}

func TestMarketRandomStock(t *testing.T) {
	s := server(t, ":memory:")
	shop := s.stock[0]
	p := &Player{PVID: 23, Gold: 100000, Stars: map[string]int{}, NextID: 1}
	for i := 1; i <= 21; i++ {
		p.Stars[stageID(i)] = 3
	}
	const now = 1800000000
	w := shop.window(p.Market, now)
	rows := shop.offers(p, w)
	if len(rows) != 12 || !slices.Equal(rows, shop.offers(p, shop.window(p.Market, w.deadline-1))) {
		t.Fatal("unstable Rupee stock")
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.Item] || r.Item == "local_evaluation_request" {
			t.Fatal(r)
		}
		seen[r.Item] = true
	}
	next := shop.window(p.Market, w.deadline)
	reset := shop.window(MarketState{ResetShop: shop.ID, ResetSlot: w.slot, ResetDay: w.day}, now)
	if slices.Equal(rows, shop.offers(p, next)) || slices.Equal(rows, shop.offers(p, reset)) || reset.deadline != w.deadline {
		t.Fatal("stock did not reroll")
	}
	// A valid price and serial from the configured pool are insufficient if
	// this particular player did not draw the offer.
	for _, r := range shop.Pages[w.page] {
		if seen[r.Item] && r.Item != rows[0].Item {
			continue
		}
		serial, _ := shop.quote(p, w, r)
		f := url.Values{"shop_id": {shop.ID}, "item_id": {r.Item}, "price": {fmt.Sprint(r.Price)}, "cnt": {"1"}, "serial": {fmt.Sprint(serial)}}
		before := p.Gold
		if seen[r.Item] {
			if s.market(p, "/shop/BuyItem", f, now).Code != 1 || p.Gold != before-r.Price {
				t.Fatal("listed purchase", r)
			}
			if s.market(p, "/shop/BuyItem", f, now).Code == 1 {
				t.Fatal("duplicate purchase")
			}
		} else if s.market(p, "/shop/BuyItem", f, now).Code == 1 || p.Gold != before {
			t.Fatal("unlisted purchase")
		}
	}
}

func TestMarketScheduleValidation(t *testing.T) {
	var settings []marketSchedule
	raw, err := balance.Defaults.ReadFile("markets.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*marketSchedule){
		func(m *marketSchedule) { m.Hours = 0 },
		func(m *marketSchedule) { m.First = m.Hours },
		func(m *marketSchedule) { m.RandomCount = 99 },
		func(m *marketSchedule) { m.Offers[1].Disabled = false },
		func(m *marketSchedule) { m.Offers[2].Quantity = 1 },
		func(m *marketSchedule) { m.Offers[3] = m.Offers[2] },
		func(m *marketSchedule) { m.Offers[0].Price = 0 },
	} {
		settings = nil
		if err = json.Unmarshal(raw, &settings); err != nil {
			t.Fatal(err)
		}
		change(&settings[0])
		if (&Server{}).configureMarkets(settings) == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
	shop := shelf{Interval: 28800, Offset: 3600}
	if w := shop.window(MarketState{}, 9*3600-1); w.deadline != 9*3600 {
		t.Fatal(w)
	}
	if w := shop.window(MarketState{}, 9*3600); w.deadline != 17*3600 {
		t.Fatal(w)
	}
}

func TestReleaseCoinsAfterTrainerPurchase(t *testing.T) {
	s := server(t, ":memory:")
	const shop = "local_market_secret"
	for _, initial := range []int{0, 1} {
		t.Run(fmt.Sprintf("remaining_%d", initial), func(t *testing.T) {
			uid := 42 + initial
			opening(t, s, uid)
			for i := 1; i <= 21; i++ {
				winStage(t, s, uid, i)
			}
			var hunters [4]int
			if _, err := s.Store.apply(t.Context(), uint32(uid), func(p *Player, now int64) Reply {
				if initial > 0 {
					p.grantStack("LCOIN", initial)
				}
				for i := range hunters {
					hunters[i] = p.issue("054", 3, 0, now)
				}
				return ok(nil)
			}); err != nil {
				t.Fatal(err)
			}
			release := func(i int) Object {
				t.Helper()
				list := fmt.Sprintf("[%d,%d]", hunters[i], hunters[i+1])
				out := call(t, s, "/shop/SellCard", uid, 1, "inst_id_list", list).(Object)
				it := out["item"].([]any)[0].(Object)
				if it["ref_id"] != "LCOIN" || it["added"] != 16.0 || it["qty"] != float64(initial+16) {
					t.Fatal(it)
				}
				return it
			}
			first := release(0)
			rows := call(t, s, "/shop/Refresh", uid, 1, "shop_id", shop).(Object)["item_list"].([]any)
			buy := func(ref string, price float64) {
				t.Helper()
				for _, raw := range rows {
					r := raw.(Object)
					if r["item_id"] != ref {
						continue
					}
					out := call(t, s, "/shop/BuyItem", uid, 1, "shop_id", shop, "item_id", ref,
						"price", fmt.Sprint(price), "serial", fmt.Sprint(r["serial"]), "cnt", "1").(Object)
					spent := out["consume_result"].(Object)["item"].([]any)[0].(Object)
					if spent["inst_id"] != first["inst_id"] || spent["qty"] != price {
						t.Fatal(spent)
					}
					return
				}
				t.Fatal("missing offer", ref)
			}
			buy("904", 16)
			if second := release(2); second["inst_id"] != first["inst_id"] {
				t.Fatalf("coin stack switched from %v to %v", first, second)
			}
			buy("903", 4)
		})
	}
}

func TestSecretShopCachedOffers(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 42
	const shop = "local_market_secret"
	const crystal = "local_metron_crystal"
	opening(t, s, uid)
	for i := 1; i <= 21; i++ {
		winStage(t, s, uid, i)
	}
	seed := func(n int) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
			p.grantStack("LCOIN", n)
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed(45)
	rows := map[string]Object{}
	for _, raw := range call(t, s, "/shop/Refresh", uid, 1, "shop_id", shop).(Object)["item_list"].([]any) {
		row := raw.(Object)
		rows[row["item_id"].(string)] = row
	}
	buy := func(item string, price, serial any, code int) Object {
		t.Helper()
		return call(t, s, "/shop/BuyItem", uid, code, "shop_id", shop, "item_id", item, "price", fmt.Sprint(price), "cnt", "1", "serial", fmt.Sprint(serial)).(Object)
	}
	cached := func(item string, code int) Object {
		t.Helper()
		return buy(item, rows[item]["price"], rows[item]["serial"], code)
	}
	buy(crystal, 4, rows[crystal]["serial"], 2001)
	buy(crystal, 5, rows["903"]["serial"], 2001)
	for i := 1; i <= 2; i++ {
		out := cached(crystal, 1)
		it := out["add_result"].(Object)["item"].([]any)[0].(Object)
		if it["ref_id"] != crystal || it["added"] != 1.0 || it["qty"] != float64(i) || out["consume_result"].(Object)["item"].([]any)[0].(Object)["qty"] != 5.0 {
			t.Fatal(out)
		}
		cached("903", 1)
	}
	// The same quote remains valid only while the buyer can pay.
	for range 5 {
		cached(crystal, 1)
	}
	cached(crystal, 2001)
	seed(300)
	cached("GC9", 1)
	cached("GC9", 2001)
	for _, raw := range call(t, s, "/shop/Refresh", uid, 1, "shop_id", shop).(Object)["item_list"].([]any) {
		row := raw.(Object)
		switch row["item_id"] {
		case crystal, "903":
			if row["serial"] != rows[row["item_id"].(string)]["serial"] || row["sold_out"] != false {
				t.Fatal(row)
			}
		case "GC9":
			if row["sold_out"] != true || row["serial"] != rows["GC9"]["serial"] {
				t.Fatal(row)
			}
		}
	}
}

func TestMarketTranscendenceTicket(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 42
	opening(t, s, uid)
	for i := 1; i <= 21; i++ {
		winStage(t, s, uid, i)
	}
	var target int
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		p.Free = 600
		target = p.issue("010", 5, 2900, now)
		// Resource cards do not take hunter slots.
		for p.hunterSlotsLeft() > 0 {
			p.issue("017", 1, 0, now)
		}
		recipe := s.training.advanced.ordinary[[2]int{4, 1}]
		p.Gold = recipe.Gold
		for _, it := range recipe.Items {
			p.grantStack(it.Ref, it.Qty)
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	const shop = "local_market_manda"
	rows := call(t, s, "/shop/Refresh", uid, 1, "shop_id", shop).(Object)["item_list"].([]any)
	for _, raw := range rows {
		r := raw.(Object)
		if r["item_id"] != "914" {
			continue
		}
		buy := func(code int) Object {
			return call(t, s, "/shop/BuyItem", uid, code, "shop_id", shop, "item_id", "914", "price", fmt.Sprint(r["price"]), "serial", fmt.Sprint(r["serial"]), "cnt", "1").(Object)
		}
		out := buy(1)["add_result"].(Object)
		if r["product_type"] != 1.0 || out["card"] == nil || out["item"] != nil {
			t.Fatalf("wrong ticket delivery: %v %v", r, out)
		}
		card := out["card"].([]any)[0].(Object)
		if card["rank"] != 4.0 || card["ref_id"] != "914" {
			t.Fatal(card)
		}
		buy(2001)
		ids := fmt.Sprintf("[%v]", card["inst_id"])
		inventory := call(t, s, "/world/RefreshInven", uid, 1, "card_inst_list", ids).(Object)["card"].([]any)
		if len(inventory) != 1 || inventory[0].(Object)["ref_id"] != "914" {
			t.Fatal(inventory)
		}
		use := func(code int) {
			call(t, s, "/gym/Overcome", uid, code, "target_inst_id", fmt.Sprint(target), "src_inst_id_list", ids)
		}
		use(1)
		use(2001)
		return
	}
	t.Fatal("missing Manda ticket")
}

func TestMarketTicketPages(t *testing.T) {
	shop := shelf{Pages: [2][]marketOffer{{{Item: "913"}, {Item: "904", Product: 1, Rank: 4}}, {{Item: "914"}}}}
	shop.normalizeTickets()
	for i, r := range []marketOffer{shop.Pages[0][0], shop.Pages[1][0]} {
		if r.Product != 1 || r.Rank != i+3 {
			t.Fatal(r)
		}
	}
	if shop.Pages[0][1].Item != "904" || transcendenceTicketRank("904") != 0 {
		t.Fatal("ordinary trainer treated as ticket")
	}
}
