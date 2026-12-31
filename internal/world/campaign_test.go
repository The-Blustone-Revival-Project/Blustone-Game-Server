// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTimedRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "campaign.db")
	s := server(t, db)
	const uid = 18
	const menu = "/shop/GetGachaEventRef2"
	const periods = "/gacha_period/GetInst"
	rows := func(path string) []any {
		data := call(t, s, path, uid, 1)
		if path == menu {
			return data.(Object)["event"].([]any)
		}
		return data.(Object)["period_inst"].([]any)
	}
	draw := func(path, id, alias, count, bonus string, code int) Object {
		return call(t, s, path, uid, code, "event_id", id, "ge_id", alias, "cnt", count, "bonus_level", bonus).(Object)
	}
	if len(rows(menu))+len(rows(periods)) != 0 {
		t.Fatal("fresh user offered campaign")
	}
	trainedParty(t, s, uid)
	for i := 6; i <= 8; i++ {
		winStage(t, s, uid, i)
	}
	if len(rows(menu)) != 10 {
		t.Fatal(rows(menu))
	}
	ack(t, s, uid, 34, 0, 1)
	paidOnly := call(t, s, menu, uid, 1).(Object)
	if len(paidOnly["period"].([]any)) != 0 || len(rows(periods)) != 0 {
		t.Fatal("free panel advertised")
	}
	for _, v := range paidOnly["event"].([]any) {
		row := v.(Object)
		key := row["id"].(string)
		if row["desc"] != "" || row["target_char_id"] != "[]" || len(row["price_list"].([]any)) != 2 {
			t.Fatal(row)
		}
		draw("/gacha_period/DrawGacha", key, key, "1", "0", 2001)
	}
	s.balance.recruitment.DailyFree = true
	offers := rows(menu)
	if len(offers) != 10 || len(rows(periods)) != 10 || len(call(t, s, menu, uid, 1).(Object)["period"].([]any)) != 10 {
		t.Fatal("unexpected test or period offer")
	}
	const free = "/gacha_period/DrawGacha"
	const regular = "/shop/GachaEvent"
	ids := []string{}
	for _, v := range offers {
		row := v.(Object)
		ids = append(ids, row["id"].(string))
		price := row["price_list"].([]any)[0].(Object)
		if price["cnt"] != 1.0 || price["price"] != 30.0 || row["price_list"].([]any)[1].(Object)["price"] != 300.0 || row["price_list"].([]any)[1].(Object)["cnt"] != 11.0 || row["is_contain_skin"] != 0.0 {
			t.Fatal(row)
		}
	}
	draw(regular, ids[0], ids[0], "1", "2", 2001)
	seedFreeManda(t, s, uid, 630)
	id := ids[0]
	draw(regular, id, ids[1], "1", "2", 2001)
	draw(regular, id, id, "10", "2", 2001)
	draw(regular, id, id, "1", "-1", 2001)
	draw(free, id, id, "11", "0", 2001)
	draw("/skin/Gacha", id, id, "1", "0", 2001)
	gold := 0
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply { gold = p.Gold; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	logs := captureRecruitments(s)
	check := func(result Object, granted, balance int) {
		t.Helper()
		user := result["user"].(Object)
		if user["gold"].(Object)["cur"] != float64(gold) || user["free_iap_qty"] != float64(balance) || len(result["card_list"].([]any)) != granted {
			t.Fatal(result)
		}
	}
	for i, key := range ids {
		check(draw(free, key, key, "1", "0", 1), 1, 630)
		draw(free, key, key, "1", "0", 2001)
		if len(rows(menu)) != 10 || rows(periods)[i].(Object)["cnt"] != 1.0 {
			t.Fatal("claim not recorded", i)
		}
	}
	if events := logs(t); len(events) != 10 || events[0]["source"] != "daily" {
		t.Fatal(events)
	}
	s.Store.Close()
	s = server(t, db)
	s.balance.recruitment.DailyFree = true
	draw(free, id, id, "1", "0", 2001)
	check(draw(regular, id, id, "1", "0", 1), 1, 600)
	gold += s.balance.slingshot.Great
	result := draw(regular, id, id, "11", "2", 1)
	check(result, 11, 300)
	for i, v := range result["card_list"].([]any) {
		card := v.(Object)
		if card["index_id"] != float64(i) || (i == 10 && card["rank"].(float64) < 3) {
			t.Fatal(card)
		}
	}
	rows(periods)
	check(draw(regular, id, id, "11", "2", 1), 0, 300)
	rows(menu)
	check(draw(regular, id, id, "11", "0", 1), 11, 0)
	rows(menu)
	draw(regular, id, id, "1", "0", 2001)
	end := int64(offers[0].(Object)["end_dtm"].(float64))
	s.Store.now = func() time.Time { return time.Unix(end, 0) }
	draw(regular, ids[0], ids[0], "1", "0", 2001)
	renewed := rows(menu)
	if len(renewed) != 10 {
		t.Fatal("daily reset", renewed)
	}
	newID := renewed[0].(Object)["id"].(string)
	draw(free, newID, newID, "1", "0", 1)
	s.balance.recruitment.Active = []string{"summer", "christmas"}
	if left := rows(menu); len(left) != 2 || rows(periods)[1].(Object)["cnt"] != 1.0 || rows(periods)[0].(Object)["cnt"] != 0.0 || left[0].(Object)["title"] != "Summer" {
		t.Fatal("reordering reset claims", left)
	}
	s.balance.recruitment.Active = []string{}
	if len(rows(menu)) != 0 {
		t.Fatal("disabled banners advertised")
	}
}

func TestGoodBannerShotNearCapacity(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 504
	trainedParty(t, s, uid)
	for stage := 6; stage <= 8; stage++ {
		winStage(t, s, uid, stage)
	}
	seedFreeManda(t, s, uid, 600)
	inspect := func(fn func(*Player, int64)) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
			fn(p, now)
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var gold int
	inspect(func(p *Player, now int64) {
		for len(p.Cards) < 92 {
			p.issue("017", 1, 0, now)
		}
		for len(p.Cards) < 95 {
			p.issue("901", 1, 0, now)
		}
		gold = p.Gold
	})
	menu := func() []any { return call(t, s, "/shop/GetGachaEventRef2", uid, 1).(Object)["event"].([]any) }
	id := menu()[0].(Object)["id"].(string)
	draw := func(code int) Object {
		return call(t, s, "/shop/GachaEvent", uid, code, "event_id", id, "ge_id", id, "cnt", "11", "bonus_level", "1").(Object)
	}
	if len(draw(1)["card_list"].([]any)) != 11 || len(draw(1)["card_list"].([]any)) != 0 {
		t.Fatal("bundle or replay")
	}
	if len(menu()) != 10 {
		t.Fatal("hidden bundles above ordinary capacity")
	}
	call(t, s, "/shop/GachaEvent", uid, 2001, "event_id", id, "ge_id", id, "cnt", "1", "bonus_level", "0")
	inspect(func(p *Player, _ int64) {
		if len(p.Cards) != 106 || p.Free != 300 || p.Gold != gold+s.balance.slingshot.Good {
			t.Error("incorrect bundle settlement")
		}
	})
}

func TestHunterSlotsExcludeTrainers(t *testing.T) {
	p := &Player{}
	for i := 0; i < 99; i++ {
		p.Cards = append(p.Cards, Card{Ref: "017"})
	}
	for _, ref := range []string{"901", "902", "903", "904", "912", "913", "914"} {
		p.Cards = append(p.Cards, Card{Ref: ref})
	}
	if p.hunterSlotsLeft() != 1 {
		t.Fatal("trainers used hunter slots")
	}
	for i := 0; i < 11; i++ {
		p.Cards = append(p.Cards, Card{Ref: "017"})
		if p.hunterSlotsLeft() != 0 {
			t.Fatal("full roster allowed another pull")
		}
	}
}

func TestScheduledBundleCutoff(t *testing.T) {
	const uid = 505
	const menu = "/shop/GetGachaEventRef2"
	t.Setenv("WORLD_BANNER_END_UTC", "2027-01-06T00:00:00Z")
	s := server(t, ":memory:")
	end := time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)
	now := end.Add(-48 * time.Hour)
	s.Store.now = func() time.Time { return now }
	trainedParty(t, s, uid)
	for stage := 6; stage <= 8; stage++ {
		winStage(t, s, uid, stage)
	}
	seedFreeManda(t, s, uid, 900)
	list := func() []any { return call(t, s, menu, uid, 1).(Object)["event"].([]any) }
	id := list()[0].(Object)["id"].(string)
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, at int64) Reply {
		for len(p.Cards) < 189 {
			p.issue("017", 1, 0, at)
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	now = end.Add(-time.Second)
	rows := list()
	if len(rows) != 10 || rows[0].(Object)["id"] != id || rows[0].(Object)["end_dtm"] != float64(end.Unix()) {
		t.Fatal("lost scheduled event at daily reset")
	}
	draw := func(code int) Object {
		return call(t, s, "/shop/GachaEvent", uid, code, "event_id", id, "ge_id", id, "cnt", "11", "bonus_level", "0").(Object)
	}
	if len(draw(1)["card_list"].([]any)) != 11 || len(list()) != 0 {
		t.Fatal("bundle at exact ceiling")
	}
	draw(2001)
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, at int64) Reply {
		if len(p.Cards) != 200 || p.Free != 600 {
			t.Error("wrong settlement")
		}
		p.Cards = p.Cards[:100]
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	if len(list()) != 10 {
		t.Fatal("expected banners before cutoff")
	}
	now = end
	if len(list()) != 0 {
		t.Fatal("advertised after cutoff")
	}
	draw(2001)
}
func TestClientHunterLimits(t *testing.T) {
	for _, n := range []int{99, 100, 103, 189, 190, 200} {
		p := &Player{Cards: make([]Card, n)}
		p.Cards = append(p.Cards, Card{Ref: "901"})
		if p.canRecruit(1, false) != (n < 100) || p.canRecruit(11, true) != (n < 100) || p.canRecruit(11, false) != (n <= 189) {
			t.Error(n)
		}
	}
}
