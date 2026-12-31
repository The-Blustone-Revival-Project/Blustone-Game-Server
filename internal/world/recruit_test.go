// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func TestRecruitMenu(t *testing.T) {
	s := server(t, ":memory:")
	menu := call(t, s, "/shop/GetGachaEventRef2", 12, 1).(Object)
	if len(call(t, s, "/gacha_period/GetInst", 12, 1).(Object)["period_inst"].([]any))+len(menu["event"].([]any))+len(menu["period"].([]any)) != 0 {
		t.Fatal("unexpected timed event")
	}
	rows := call(t, s, "/shop/GachaSpecificList", 12, 1).([]any)
	if len(rows) != 31 {
		t.Fatal(len(rows))
	}
	last := ""
	for _, raw := range rows {
		ref := raw.(string)
		if ref <= last || s.birth[ref] != 3 || s.strength[hunterRank{ref, 3}] == nil {
			t.Fatal(ref)
		}
		last = ref
	}
}

func TestOrdinaryRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "recruit.db")
	s := server(t, db)
	trainedParty(t, s, 34)
	recruit := func(kind, count int, id string, code int) Object {
		return call(t, s, "/shop/GachaPremium", 34, code, "cnt", strconv.Itoa(count), "gacha_type", strconv.Itoa(kind), "item_inst_id", id, "bonus_level", "2").(Object)
	}
	reward := func(point string, code int) Object {
		return call(t, s, "/shop/RewardGachaMileage", 34, code, "target_point", point).(Object)
	}
	recruit(1, 1, "0", 2001)
	// Count cruise coupons separately from the 50-point mileage coupon.
	tickets := 1
	for i := 6; i <= 110; i++ {
		winStage(t, s, 34, i)
		if i == 14 {
			ack(t, s, 34, 36, 0, 2001)
		}
		if i == 15 {
			ack(t, s, 34, 36, 0, 1)
			ack(t, s, 34, 36, 0, 1)
		}
		if i%10 == 0 {
			chest := call(t, s, "/mission/ReqAchieveReward", 34, 1, "area_id", areaID(i/10-1), "target_achieve_cnt", "30").(Object)
			for _, raw := range chest["item"].([]any) {
				item := raw.(Object)
				if item["ref_id"] == "GC2" {
					tickets += int(item["added"].(float64))
				}
			}
		}
	}
	reward("50", 2001)
	recruit(1, 1, "234", 2001)
	recruit(8, 1, "0", 2001)
	bundle := recruit(2, 11, "0", 1)
	cards := bundle["card"].([]any)
	if len(cards) != 11 || cards[10].(Object)["rank"].(float64) < 3 || bundle["user"].(Object)["free_iap_qty"] != float64(30) {
		t.Fatal("bundle")
	}
	reward("99", 2001)
	stack := reward("50", 1)["item"].([]any)[0].(Object)
	if stack["added"] != 1.0 || stack["qty"] != float64(tickets) {
		t.Fatal("milestone and cruise tickets disagree", stack)
	}
	id := strconv.Itoa(int(stack["inst_id"].(float64)))
	s.Store.Close()
	s = server(t, db)
	reward("50", 2001)
	checkMileage(t, s, 34, 100, 1, 0)
	recruit(4, 1, id, 2001)
	for range tickets {
		if recruit(1, 1, id, 1)["cost"] != float64(0) {
			t.Fatal("coupon price")
		}
	}
	recruit(1, 1, id, 2001)
	guaranteed := reward("100", 1)
	if guaranteed["point"].(Object)["cur"] != float64(0) {
		t.Fatal("reset")
	}
	checkMileage(t, s, 34, 0, 0, 0)
	id = strconv.Itoa(int(guaranteed["item"].([]any)[0].(Object)["inst_id"].(float64)))
	if recruit(4, 1, id, 1)["card"].(Object)["rank"] != float64(3) {
		t.Fatal("guaranteed rank")
	}
	if recruit(1, 1, "0", 1)["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("single price")
	}
	recruit(1, 1, "0", 2001)
	reward("100", 2001)
	if len(call(t, s, "/lobby/GetCardInven", 34, 1).([]any)) != 16+tickets {
		t.Fatal("card conservation")
	}
}

func checkMileage(t *testing.T, s *Server, uid, points, half, full int) {
	t.Helper()
	data := call(t, s, "/lobby/GetGachaMileage", uid, 1).(Object)
	flags, ok := data["list"].(Object)
	if !ok || len(flags) != 2 || data["point"] != float64(points) ||
		flags["50"] != float64(half) || flags["100"] != float64(full) {
		t.Fatalf("unexpected mileage state: %v", data)
	}
}

func TestMileageClaimOrderAndRollover(t *testing.T) {
	const uid = 444
	db := filepath.Join(t.TempDir(), "mileage.db")
	s := server(t, db)
	claim := func(point int, code int) Object {
		t.Helper()
		return call(t, s, "/shop/RewardGachaMileage", uid, code, "target_point", strconv.Itoa(point)).(Object)
	}
	fund := func(points int) {
		t.Helper()
		r, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
			p.Mileage = points
			return ok(nil)
		})
		if err != nil || r.Code != 1 {
			t.Fatal(r, err)
		}
	}
	// Before a click, the client looks up the selected reference point as
	// an exact key in the lobby response. Even unclaimed keys must exist.
	menu := call(t, s, "/reference/GetGacha", uid, 1).(Object)["mileage"].(Object)
	rows := menu["list"].([]any)
	if menu["max_point"] != float64(100) || len(rows) != 2 {
		t.Fatal("unexpected recruitment milestones")
	}
	fund(230)
	checkMileage(t, s, uid, 230, 0, 0)
	reward := func(point int, ticket string, qty, before, after int) {
		t.Helper()
		r := claim(point, 1)
		item := r["item"].([]any)[0].(Object)
		balance := r["point"].(Object)
		if r["target_point"] != float64(point) || item["ref_id"] != ticket || item["added"] != float64(1) ||
			item["qty"] != float64(qty) || balance["prev"] != float64(before) || balance["cur"] != float64(after) {
			t.Fatalf("wrong mileage reward: %v", r)
		}
	}
	expected := map[int]string{50: "GC2", 100: "GC8"}
	for _, row := range rows {
		tier := row.(Object)
		point := int(tier["point"].(float64))
		ticket := tier["item_list"].([]any)[0].(Object)
		if ref, ok := expected[point]; !ok || ticket["id"] != ref || ticket["qty"] != float64(1) {
			t.Fatal("unexpected recruitment reward", tier)
		}
		delete(expected, point)
	}
	reward(100, "GC8", 1, 230, 230)
	s.Store.Close()
	s = server(t, db)
	checkMileage(t, s, uid, 230, 0, 1)
	claim(100, 2001)
	reward(50, "GC2", 1, 230, 130)
	checkMileage(t, s, uid, 130, 0, 0)
	reward(50, "GC2", 2, 130, 130)
	claim(50, 2001)
	checkMileage(t, s, uid, 130, 1, 0)
	reward(100, "GC8", 2, 130, 30)
	checkMileage(t, s, uid, 30, 0, 0)
	claim(50, 2001)
	claim(100, 2001)

	fund(50)
	claim(100, 2001)
	reward(50, "GC2", 3, 50, 50)
	checkMileage(t, s, uid, 50, 1, 0)
	claim(50, 2001)
	fund(100)
	reward(100, "GC8", 3, 100, 0)
	checkMileage(t, s, uid, 0, 0, 0)
}

func TestMandaTenPlusOne(t *testing.T) {
	db := filepath.Join(t.TempDir(), "bundle.db")
	s := server(t, db)
	const id = 802
	trainedParty(t, s, id)
	draw := func(kind, count, item string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/GachaPremium", id, code, "gacha_type", kind, "cnt", count, "item_inst_id", item, "bonus_level", "0").(Object)
	}
	fund := func(balance int) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, _ int64) Reply { p.Free = balance; return ok(nil) }); err != nil {
			t.Fatal(err)
		}
	}
	inventory := func() []any { return call(t, s, "/lobby/GetCardInven", id, 1).([]any) }
	before := len(inventory())
	logs := captureRecruitments(s)
	fund(299)
	draw("1", "11", "0", 2001)
	fund(300)
	draw("1", "10", "0", 2001)
	draw("1", "11", "999999", 2001)
	draw("4", "11", "0", 2001)
	if len(inventory()) != before {
		t.Fatal("rejected draw granted cards")
	}
	if _, err := s.Store.db.Exec("CREATE TRIGGER stop_draw BEFORE UPDATE ON players BEGIN SELECT RAISE(ABORT,'test rollback'); END"); err != nil {
		t.Fatal(err)
	}
	call(t, s, "/shop/GachaPremium", id, 14, "gacha_type", "1", "cnt", "11", "item_inst_id", "0", "bonus_level", "0")
	if _, err := s.Store.db.Exec("DROP TRIGGER stop_draw"); err != nil {
		t.Fatal(err)
	}
	if len(logs(t)) != 0 {
		t.Fatal("reported rejected or rolled-back draw")
	}
	result := draw("1", "11", "0", 1)
	cards := result["card"].([]any)
	if len(cards) != 11 || result["cnt"] != float64(11) || result["granted"] != float64(11) || result["cost"] != float64(300) ||
		result["user"].(Object)["free_iap_qty"] != float64(0) || result["point"].(Object)["cur"] != float64(100) {
		t.Fatal("unexpected charge, mileage or bundle size")
	}
	events := logs(t)
	if len(events) != 11 {
		t.Fatal("wrong grant count", len(events))
	}
	seen := map[float64]bool{}
	for i, v := range cards {
		row := v.(Object)
		event := events[i]
		if event["source"] != "manda" || event["hunter_ref"] != row["ref_id"] || event["stars"] != row["rank"] || event["duplicate"] != (row["is_duplicate"] == 1.0) || event["bonus"] != (i == 10) || event["slot"] != float64(i+1) || event["batch_size"] != 11.0 || event["manda_spent"] != float64(map[int]int{0: 300}[i]) {
			t.Fatalf("draw mismatch %v", event)
		}
		instance := row["inst_id"].(float64)
		reward := row["reward"].(Object)
		if instance <= 0 || seen[instance] || row["index_id"] != float64(i) || row["is_duplicate"] == nil ||
			reward["qty"] != float64(1) || reward["ref_id"] != row["ref_id"] || row["ref_id"] == "" {
			t.Fatalf("invalid result slot %d", i)
		}
		seen[instance] = true
	}
	s.Store.Close()
	s = server(t, db)
	if got := draw("1", "11", "0", 1); len(got["card"].([]any)) != 0 {
		t.Fatal("lost reveal protection on restart")
	}
	call(t, s, "/shop/GetGachaEventRef2", id, 1)
	draw("1", "11", "0", 2001)
	saved := inventory()
	if len(saved) != before+11 {
		t.Fatal("bundle lost or duplicated")
	}
	for _, v := range saved {
		delete(seen, v.(Object)["inst_id"].(float64))
	}
	if len(seen) != 0 {
		t.Fatal("missing hunter after restart")
	}
}

func TestFullDormRejectsBundle(t *testing.T) {
	p := fresh(12, 100)
	p.Cards = make([]Card, hunterCapacity)
	p.Free = 300
	r := new(Server).recruit(p, map[string][]string{"cnt": {"11"}, "gacha_type": {"1"}, "item_inst_id": {"0"}}, 100, &recruitmentBatch{})
	if r.Code != 2001 || p.Free != 300 || len(p.Cards) != hunterCapacity || p.Mileage != 0 {
		t.Fatal("accepted partial bundle")
	}
}

func TestRecruitCatalogAndOdds(t *testing.T) {
	s := server(t, ":memory:")
	seen := map[string]bool{}
	for rank, want := range []int{0, 11, 11, 34, 41} {
		if rank == 0 {
			continue
		}
		pool := s.catalogRank(rank)
		if len(pool) != want {
			t.Fatalf("rank %d got %d want %d", rank, len(pool), want)
		}
		for _, ref := range pool {
			if seen[ref] || s.birth[ref] != rank || ref == "009" {
				t.Fatalf("bad recruit %s", ref)
			}
			seen[ref] = true
		}
	}
	for i := 1; i <= 98; i++ {
		if i != 9 && !seen[fmt.Sprintf("%03d", i)] {
			t.Fatalf("missing hunter %03d", i)
		}
	}
	var ordinary, bonus [5]int
	for roll := range 100 {
		ordinary[recruitRank(roll, false)]++
		bonus[recruitRank(roll, true)]++
	}
	if ordinary != [5]int{0, 50, 30, 15, 5} || bonus != [5]int{0, 0, 0, 75, 25} {
		t.Fatalf("ordinary %v bonus %v", ordinary, bonus)
	}
}

func TestCorrectedBirthRanks(t *testing.T) {
	s := server(t, ":memory:")
	cards := call(t, s, "/reference/GetCard", 77, 1).([]any)
	first := map[string]int{}
	for _, raw := range cards {
		c := raw.(Object)
		first[c["id"].(string)] = int(c["stat"].([]any)[0].(Object)["rank"].(float64))
	}
	for ref, rank := range map[string]int{"004": 1, "026": 1, "067": 4, "087": 4} {
		if first[ref] != rank || s.birth[ref] != rank || !slices.Contains(s.catalogRank(rank), ref) {
			t.Fatalf("wrong base for %s", ref)
		}
		trace := s.traces["local_library_trace_"+ref]
		if trace.Rank != rank || trace.Collect != 20<<(rank-1) {
			t.Fatalf("wrong traces for %s: %+v", ref, trace)
		}
		for r := rank; r <= 5; r++ {
			if s.strength[hunterRank{ref, r}] == nil {
				t.Fatalf("no rank %d for %s", r, ref)
			}
		}
	}
	if s.strength[hunterRank{"087", 3}] == nil {
		t.Fatal("lost existing Florist Judith stats")
	}
	for _, id := range []string{"004_1", "026_1"} {
		if first[id] != 0 || s.birth[id] != 0 {
			t.Fatal("changed awakened form", id)
		}
	}
}

func TestBundleAfterHunterDetails(t *testing.T) {
	s := server(t, ":memory:")
	p := fresh(12, 100)
	p.Cards = make([]Card, 81)
	p.Free = 600
	p.Items = []Item{{ID: 42, Ref: "GC10", Qty: 1}}
	f := map[string][]string{"cnt": {"11"}, "gacha_type": {"7"}, "item_inst_id": {"42"}, "bonus_level": {"2"}}
	if p.recruitmentPayment(f) != "ticket" {
		t.Fatal("available ticket")
	}
	if r := s.recruit(p, f, 100, &recruitmentBatch{}); r.Code != 1 || len(p.Cards) != 92 || len(p.Items) != 0 {
		t.Fatal("initial ticket bundle", r.Code)
	}
	p.Cards[81].Lock, p.Cards[88].Lock = 1, 1
	before := slices.Clone(p.Cards)
	if p.recruitmentPayment(f) != "unavailable_ticket" {
		t.Fatal("spent ticket")
	}
	for _, level := range []string{"2", "0"} {
		f["bonus_level"][0] = level
		var batch recruitmentBatch
		r := s.recruit(p, f, 152, &batch)
		if r.Code != 1 || len(r.Data.(Object)["card"].([]Object)) != 0 || !slices.Equal(before, p.Cards) || len(p.Items) != 0 || p.Free != 600 || p.Mileage != 0 || len(batch.grants) != 0 {
			t.Fatal("repeat changed the original bundle or balance", level)
		}
	}
}

func TestSlingshotBundle(t *testing.T) {
	const uid = 811
	db := filepath.Join(t.TempDir(), "shot.db")
	s := server(t, db)
	trainedParty(t, s, uid)
	rules := s.balance.slingshot
	ref := call(t, s, "/reference/GetGacha", uid, 1).(Object)
	rows := ref["bonus"].([]any)
	if len(rows) != 2 || ref["mileage"] == nil || ref["gacha"] == nil {
		t.Fatal(ref)
	}
	for i, amount := range []int{rules.Good, rules.Great} {
		row := rows[i].(Object)
		if row["level"] != float64(i+1) || row["bonus"] != float64(amount) || amount <= 0 {
			t.Fatal(row)
		}
	}
	ticket := ""
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.Free = 900
		p.Gold = 10000
		ticket = strconv.Itoa(p.NextID)
		p.Items = append(p.Items, Item{ID: p.NextID, Ref: "GC10", Qty: 1})
		p.NextID++
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	draw := func(kind, item, level string, code int) Object {
		t.Helper()
		call(t, s, "/shop/GetGachaEventRef2", uid, 1)
		return call(t, s, "/shop/GachaPremium", uid, code, "cnt", "11", "gacha_type", kind, "item_inst_id", item, "bonus_level", level).(Object)
	}
	check := func(out Object, want, free int) {
		t.Helper()
		user := out["user"].(Object)
		if user["gold"].(Object)["cur"] != float64(want) || user["free_iap_qty"] != float64(free) || len(out["card"].([]any)) != 11 {
			t.Fatal(user)
		}
	}
	for _, level := range []string{"-1", "3", "oops"} {
		draw("1", "0", level, 2001)
	}
	check(draw("1", "0", "0", 1), 10000, 600)
	check(draw("1", "0", "1", 1), 10000+rules.Good, 300)
	total := 10000 + rules.Good + rules.Great
	check(draw("1", "0", "2", 1), total, 0)
	draw("1", "0", "2", 2001)
	check(draw("7", ticket, "1", 1), total+rules.Good, 0)
	draw("7", ticket, "2", 2001)
	s.Store.Close()
	s = server(t, db)
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		if p.Gold != total+rules.Good || p.Free != 0 {
			t.Fatalf("saved balances %d %d", p.Gold, p.Free)
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSlingshotLevels(t *testing.T) {
	s := server(t, ":memory:")
	r := s.balance.slingshot
	r.EnablePerfect = true
	if err := s.publishSlingshot(r); err != nil {
		t.Fatal(err)
	}
	ref := call(t, s, "/reference/GetGacha", 812, 1).(Object)
	if rows := ref["bonus"].([]any); len(rows) != 3 || rows[2].(Object)["bonus"] != float64(r.Perfect) {
		t.Fatal(rows)
	}
	f := url.Values{"bonus_level": {"3"}}
	if qty, ok := r.reward(f, 0); !ok || qty != r.Perfect {
		t.Fatal(qty, ok)
	}
	if _, ok := r.reward(f, 2147483647); ok {
		t.Fatal("overflow")
	}
	f.Add("bonus_level", "0")
	if _, ok := r.reward(f, 0); ok {
		t.Fatal("ambiguous shot")
	}
	r.Good = 0
	if err := s.publishSlingshot(r); err == nil {
		t.Fatal("zero reward")
	}
}

func TestSlingshotPaidSingle(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 813
	trainedParty(t, s, uid)
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply { p.Free = 30; p.Gold = 100; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	out := call(t, s, "/shop/GachaPremium", uid, 1, "cnt", "1", "gacha_type", "1", "item_inst_id", "0", "bonus_level", "1").(Object)
	if out["user"].(Object)["gold"].(Object)["cur"] != float64(100+s.balance.slingshot.Good) {
		t.Fatal(out["user"])
	}
}

func TestBundleMenuBoundary(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 814
	const menu = "/shop/GetGachaEventRef2"
	trainedParty(t, s, uid)
	var ticket string
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.Free = 900
		p.Gold = 10000
		p.Mileage = 0
		ticket = strconv.Itoa(p.NextID)
		p.Items = append(p.Items, Item{ID: p.NextID, Ref: "GC10", Qty: 2})
		p.NextID++
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	logs := captureRecruitments(s)
	draw := func(kind, item string) Object {
		t.Helper()
		return call(t, s, "/shop/GachaPremium", uid, 1, "cnt", "11", "gacha_type", kind, "item_inst_id", item, "bonus_level", "2").(Object)
	}
	blocked := func(out Object, free, mileage, gold int) {
		t.Helper()
		user := out["user"].(Object)
		point := out["point"].(Object)
		if out["cnt"] != 11.0 || out["cost"] != 0.0 || out["granted"] != 0.0 || len(out["card"].([]any)) != 0 || len(out["consumed_inst_list"].([]any)) != 0 ||
			user["free_iap_qty"] != float64(free) || user["gold"].(Object)["cur"] != float64(gold) || point["cur"] != float64(mileage) || point["prev"] != float64(mileage) {
			t.Fatal(out)
		}
	}
	first := draw("7", ticket)
	if first["granted"] != 11.0 {
		t.Fatal(first)
	}
	gold := 10000 + s.balance.slingshot.Great
	blocked(draw("7", ticket), 900, 0, gold)
	call(t, s, "/gacha_period/GetInst", uid, 1)
	call(t, s, "/world/RefreshInven", uid, 1, "item_ref_list", `["GC10"]`)
	call(t, s, menu, uid+1, 1)
	blocked(draw("1", "0"), 900, 0, gold)
	call(t, s, menu, uid, 1)
	if draw("1", "0")["granted"] != 11.0 {
		t.Fatal("menu did not release guard")
	}
	blocked(draw("1", "0"), 600, 100, gold+s.balance.slingshot.Great)
	call(t, s, menu, uid, 1)
	if draw("7", ticket)["granted"] != 11.0 || len(logs(t)) != 33 {
		t.Fatal("remaining ticket or recruitment analytics")
	}
}
