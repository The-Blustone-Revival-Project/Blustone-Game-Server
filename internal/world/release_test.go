// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
)

func TestTraceLottery(t *testing.T) {
	db := filepath.Join(t.TempDir(), "lottery.db")
	s := server(t, db)
	const uid = 49
	opening(t, s, uid)
	for n := 1; n <= 24; n++ {
		winStage(t, s, uid, n)
	}
	claim := func() []any {
		return call(t, s, "/mission/ReqAchieveReward", uid, 1, "area_id", "Z003", "target_achieve_cnt", "10").(Object)["item"].([]any)
	}
	rows := claim()
	if len(rows) != 1 || len(claim()) != 0 || rows[0].(Object)["ref_id"] != "GC1" {
		t.Fatalf("ticket %v", rows)
	}
	id := fmt.Sprint(rows[0].(Object)["inst_id"])
	draw := func(who int, kind, inst, count string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/GachaGeneral", who, code, "gacha_type", kind, "cnt", count, "item_inst_id", inst).(Object)
	}
	var magnifier string
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		magnifier = fmt.Sprint(p.grantStack("STP1", 1)["inst_id"])
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	draw(uid+1, "2", id, "1", 2001)
	draw(uid, "2", magnifier, "1", 2001)
	draw(uid, "1", id, "1", 2001)
	draw(uid, "2", id, "2", 2001)
	receipt := draw(uid, "2", id, "1", 1)
	row := receipt["item"].([]any)[0].(Object)
	if row["added"] != float64(20) || row["ref_id"] != s.searches[guideSearch].TraceID {
		t.Fatal(receipt)
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	draw(uid, "2", id, "1", 2001)
	trace := fmt.Sprint(row["inst_id"])
	card := call(t, s, "/shop/PieceExchange", uid, 1, "item_inst_id", trace, "cnt", "1").(Object)["card"].([]any)[0].(Object)
	if card["ref_id"] != "017" {
		t.Fatal(card)
	}
	call(t, s, "/shop/PieceExchange", uid, 2001, "item_inst_id", trace, "cnt", "1")
}

func TestRelease(t *testing.T) {
	db := filepath.Join(t.TempDir(), "release.db")
	s := server(t, db)
	const uid = 50
	terms := call(t, s, "/reference/GetExtra", uid, 1).(Object)["card_sell_profit"].([]any)
	if len(terms) != 5 || terms[1].(Object)["profit_qty"] != float64(4000) || terms[2].(Object)["profit_target"] != "LCOIN" {
		t.Fatal(terms)
	}
	var bronze, silver int
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, now int64) Reply {
		bronze = p.issue("002", 3, 0, now)
		silver = p.issue("001", 3, 0, now)
		p.card(silver).Lock = 1
		p.issue("901", 1, 0, now)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	sale := func(id int, ids string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/SellCard", id, code, "inst_id_list", ids).(Object)
	}
	for _, ids := range []string{"[]", "null", "[3,3]", "[1]", "[3,2]", "[3,4]", "[5]", "[3,99]"} {
		sale(uid, ids, 2001)
	}
	call(t, s, "/card_handler/ToggleLock", uid, 1, "target_inst_id", strconv.Itoa(silver))
	list := fmt.Sprintf("[%d,%d]", bronze, silver)
	sale(uid+1, list, 2001)
	r := sale(uid, list, 1)
	if r["user"].(Object)["gold"].(Object)["cur"] != float64(14000) || r["item"].([]any)[0].(Object)["added"] != float64(8) {
		t.Fatal(r)
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	sale(uid, list, 2001)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		if p.Book["002"] != 3 || p.card(bronze) != nil || p.card(silver) != nil || len(p.Cards) != 3 || p.Gold != 14000 || p.Items[0].Qty != 8 {
			t.Error("release changed book or repeated")
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
}
func TestTraceSaleReducesExchange(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "trace_sale.db"))
	const uid = 51
	r := s.searches[guideSearch]
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.grantStack(r.TraceID, r.Collect)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	out := call(t, s, "/shop/SellItem", uid, 1, "inst_id", "3", "ref_id", r.TraceID, "qty", "1").(Object)
	if out["user"].(Object)["gold"].(Object)["cur"] != float64(10050) {
		t.Fatal("trace price")
	}
	call(t, s, "/shop/PieceExchange", uid, 2001, "item_inst_id", "3", "cnt", "1")
}

func TestReleaseBaseRanks(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "release-rates.db"))
	const uid = 52
	var ids []int
	terms := call(t, s, "/reference/GetExtra", uid, 1).(Object)["card_sell_profit"].([]any)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, now int64) Reply {
		for i, tc := range []struct {
			ref    string
			kind   int
			target string
			qty    int
		}{
			{"017", 2, "", 1000}, {"032", 2, "", 4000}, {"054", 5, "LCOIN", 8}, {"010", 5, "LCOIN", 70},
		} {
			row := terms[i].(Object)
			if row["rank"] != float64(i+1) || row["profit_qty"] != float64(tc.qty) ||
				row["profit_type"] != float64(tc.kind) || row["profit_target"] != tc.target {
				t.Fatalf("wrong release preview %v", row)
			}
			ids = append(ids, p.issue(tc.ref, 5, 0, now))
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	list := fmt.Sprintf("[%d,%d,%d,%d]", ids[0], ids[1], ids[2], ids[3])
	r := call(t, s, "/shop/SellCard", uid, 1, "inst_id_list", list).(Object)
	item := r["item"].([]any)[0].(Object)
	if r["user"].(Object)["gold"].(Object)["cur"] != float64(15000) || item["ref_id"] != "LCOIN" || item["added"] != float64(78) {
		t.Fatal(r)
	}
}

func TestReleaseProtectsOnlyAssignedHunters(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "release-active.db"))
	const uid = 53
	opening(t, s, uid)
	for i := 1; i <= 25; i++ {
		winStage(t, s, uid, i)
	}
	var bench, spare, dispatched int
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, now int64) Reply {
		bench = p.issue("010", 4, 0, now)
		spare = p.issue("054", 3, 0, now)
		dispatched = p.issue("001", 3, 0, now)
		p.enterRuins(now, 1, map[string]int{p.card(1).Ref: 1, "010": bench})
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	call(t, s, "/shop/SellCard", uid, 2001, "inst_id_list", fmt.Sprintf("[%d,1]", bench))
	call(t, s, "/world/SetDeck", uid, 1, "deck_info", fmt.Sprintf(`[{"type":2,"list":[%d]}]`, dispatched))
	call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "1", "is_tuto", "0", "deck_type", "2")
	call(t, s, "/shop/SellCard", uid, 2001, "inst_id_list", fmt.Sprintf("[%d,%d]", spare, dispatched))
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		if p.card(dispatched) == nil || p.card(spare) == nil || p.card(bench) == nil || p.Mirage.HP[bench] != fullMirageHP {
			t.Error("rejected sale removed hunters")
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	call(t, s, "/shop/SellCard", uid, 1, "inst_id_list", fmt.Sprintf("[%d,%d]", spare, bench))
	p, err := saved(t.Context(), s.Store.db, uid)
	if err != nil || p.card(bench) != nil || len(p.Mirage.HP) != 1 || p.Mirage.HP[1] != fullMirageHP || !p.onDispatch(dispatched) {
		t.Fatal("sale left stale references", err)
	}
}

func TestReleaseKeepsBlitzSnapshot(t *testing.T) {
	s := registrationServer(t, ":memory:")
	const now = 1800000000
	p := fresh(54, now)
	id := p.issue("010", 4, 0, now)
	entry, valid := s.blitzRoster(p, now)
	if !valid || entry.registeredCards()["010"] == nil {
		t.Fatal("registration")
	}
	entry.Field = &blitzField{Teams: []defenseTeam{{Cards: []string{"010"}}}}
	p.Guild.Blitz = entry
	before, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	// Blitz fights with frozen copies, unlike the live Mirage roster.
	result := s.release(p, url.Values{"inst_id_list": {fmt.Sprintf("[%d]", id)}})
	after, err := json.Marshal(p.Guild.Blitz)
	if err != nil || result.Code != 1 || p.card(id) != nil || !bytes.Equal(before, after) {
		t.Fatalf("release with Blitz registration: %v, %v", result, err)
	}
}
