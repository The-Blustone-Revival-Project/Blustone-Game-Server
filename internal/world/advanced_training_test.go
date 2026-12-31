// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestAdvancedTraining(t *testing.T) {
	db := filepath.Join(t.TempDir(), "transcend.db")
	s := server(t, db)
	const uid = 107
	const normal = "/gym/Overcome"
	const awaken = "/gym/Awaken"
	const extra = "/gym/AwakenOvercome"
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var target, wrong, locked, low int
	var partners []int
	edit := func(run func(*Player, int64)) {
		t.Helper()
		r, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply { run(p, now); return ok(Object{}) })
		if err != nil || r.Code != 1 {
			t.Fatal("fixture", err)
		}
	}
	edit(func(p *Player, now int64) {
		p.Gold = 375000
		p.Items = nil
		p.grantStack("local_metron_crystal", 275)
		p.grantStack("local_metron_fragment", 650)
		p.grantStack("local_frozen_heart", 8)
		target = p.issue("017", 5, 2900, now)
		locked = p.issue("017", 3, 0, now)
		p.card(locked).Lock = 1
		wrong = p.issue("004", 3, 0, now)
		low = p.issue("017", 1, 0, now)
		for range 9 {
			partners = append(partners, p.issue("017", 3, 0, now))
		}
	})
	id := fmt.Sprint(target)
	list := func(ids ...int) string { b, _ := json.Marshal(ids); return string(b) }
	overcome := func(code int, ids ...int) Object {
		return call(t, s, normal, uid, code, "target_inst_id", id, "src_inst_id_list", list(ids...)).(Object)
	}
	step := func(n, want int) Object {
		return call(t, s, awaken, uid, want, "target_inst_id", id, "target_step", fmt.Sprint(n)).(Object)
	}
	last := func(n, want int, ids ...int) Object {
		return call(t, s, extra, uid, want, "target_inst_id", id, "src_inst_id_list", list(ids...), "target_cnt", fmt.Sprint(n)).(Object)
	}
	call(t, s, normal, uid+1, 2001, "target_inst_id", id, "src_inst_id_list", list(partners[0]))
	for _, bad := range []int{target, wrong, low, locked, 0, 999} {
		overcome(2001, bad)
	}
	last(1, 2001, partners[0])
	step(2, 2001)
	before := 0
	for i := 1; i <= 3; i++ {
		group := partners[before : before+i]
		before += i
		if i == 2 {
			overcome(2001, group[0], group[0])
		}
		r := overcome(1, group...)
		if r["target"].(Object)["overcome_cnt"] != float64(i) || len(r["removed_card"].([]any)) != i || len(r["removed_item"].([]any)) != 2 {
			t.Fatal("overcome receipt")
		}
		overcome(2001, group...)
	}
	last(1, 2001, partners[6])
	for i := 1; i <= 3; i++ {
		if i == 3 {
			step(3, 2001)
			edit(func(p *Player, _ int64) {
				if p.Gold != 180000 || p.Items[0].Qty != 130 {
					t.Fatal("partially debited failed awakening")
				}
				p.grantStack("local_frozen_heart", 1)
			})
		}
		r := step(i, 1)["card"].(Object)["awaken"].(Object)
		if r["inst_id"] != float64(target) || r["step"] != float64(i) || r["exp"] != float64(2900) {
			t.Fatal("awakening receipt")
		}
		step(i, 2001)
	}
	step(4, 2001)
	edit(func(p *Player, now int64) {
		p.Gold += 35000
		p.grantStack("local_metron_crystal", 35)
		p.grantStack("local_metron_fragment", 400)
		partners = append(partners, p.issue("017", 3, 0, now))
	})
	last(1, 2001, partners[6], partners[6])
	last(1, 2001, partners[6], wrong)
	last(1, 2001)
	last(1, 2001, wrong)
	last(2, 2001, partners[6])
	for i := 1; i <= 3; i++ {
		ids := []int{partners[5+i]}
		materials := 1
		if i == 1 {
			ids = append(ids, partners[9])
			materials = 2
		}
		r := last(i, 1, ids...)
		if len(r["removed_item"].([]any)) != materials || r["user"].(Object)["gold"].(Object)["cur"] != float64(30000-2500*i*(i+1)) {
			t.Fatal("awakened receipt")
		}
		last(i, 2001, partners[5+i])
	}
	s.Store.Close()
	s = server(t, db)
	view := call(t, s, "/world/RefreshInven", uid, 1, "card_inst_list", list(target)).(Object)["card"].([]any)[0].(Object)
	for _, key := range []string{"overcome_cnt", "awk_step", "awk_overcome"} {
		if view[key] != float64(3) {
			t.Fatal(key, view[key])
		}
	}
	edit(func(p *Player, _ int64) {
		if p.Gold != 0 || len(p.Items) != 0 || p.card(locked) == nil || p.card(wrong) == nil || p.card(low) == nil || p.hunterLock(p.card(target), groupMaterial) == "" {
			t.Fatal("final balances")
		}
		for _, v := range partners {
			if p.card(v) != nil {
				t.Fatal("partner survived")
			}
		}
		base := *p.card(target)
		projected, after := s.strength.project(base, "")
		base.Awake, base.AwakeOvercome, base.Overcome = 0, 0, 0
		_, start := s.strength.project(base, "")
		if after <= start || projected["awk_step"] != 3 {
			t.Fatal("strength projection", after, start)
		}
	})
}

func TestAwakenWithoutPartner(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 114
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var id int
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		id = p.issue("026", 5, 2900, now)
		c := p.card(id)
		c.Awake, c.Overcome = 1, 3
		p.Gold = 30000
		p.grantStack("local_metron_crystal", 90)
		return ok(Object{})
	})
	if err != nil {
		t.Fatal(err)
	}
	send := func(tier int, sources string, want int) {
		call(t, s, "/gym/AwakenOvercome", uid, want, "target_inst_id", fmt.Sprint(id), "target_cnt", fmt.Sprint(tier), "src_inst_id_list", sources)
	}
	send(1, "[1]", 2001)
	send(1, "null", 1)
	send(1, "null", 2001)
	send(2, "[]", 1)
	send(3, "null", 1)
	send(4, "[]", 2001)
}

func TestTranscendDuringDispatch(t *testing.T) {
	const uid = 115
	s := server(t, ":memory:")
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var target, spare, awakened int
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		target = p.issue("017", 5, 2900, now)
		spare = p.issue("017", 3, 0, now)
		awakened = p.issue("026", 5, 2900, now)
		p.card(awakened).Awake = 1
		p.card(awakened).Overcome = 3
		p.Preset = [5]int{target, awakened}
		p.Gold = 375000
		p.grantStack("local_metron_crystal", 275)
		p.grantStack("local_metron_fragment", 650)
		p.grantStack("local_frozen_heart", 8)
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	load := func() *Player {
		p, e := saved(t.Context(), s.Store.db, uid)
		if e != nil || p == nil {
			t.Fatal("load", e)
		}
		return p
	}
	job := call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "2", "is_tuto", "0", "deck_type", "2").(Object)
	before := load()
	overcome := func(dst, src, code int) {
		call(t, s, "/gym/Overcome", uid, code, "target_inst_id", fmt.Sprint(dst), "src_inst_id_list", fmt.Sprintf("[%d]", src))
	}
	overcome(spare, target, 2001)
	call(t, s, "/gym/Awaken", uid, 2001, "target_inst_id", fmt.Sprint(target), "target_step", "1")
	if !reflect.DeepEqual(before, load()) {
		t.Fatal("rejected training changed save")
	}
	overcome(target, spare, 1)
	running := load()
	if running.card(target).Overcome != 1 || running.card(spare) != nil || !reflect.DeepEqual(before.Dispatch, running.Dispatch) {
		t.Fatal("incorrect active dispatch upgrade")
	}
	s.Store.now = func() time.Time { return time.Unix(before.Dispatch.Ends, 0) }
	call(t, s, "/gym/AwakenOvercome", uid, 1, "target_inst_id", fmt.Sprint(awakened), "target_cnt", "1", "src_inst_id_list", "[]")
	pending := load()
	if !reflect.DeepEqual(before.Dispatch, pending.Dispatch) {
		t.Fatal("pending job changed")
	}
	collect := func() any {
		return call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", fmt.Sprint(job["entrust_id"]))
	}
	if !reflect.DeepEqual(collect(), collect()) {
		t.Fatal("duplicate settlement")
	}
	after := load()
	if after.card(target).Overcome != 1 || after.card(awakened).AwakeOvercome != 1 || after.Gold != pending.Gold+2*before.Dispatch.Terms.Gold {
		t.Fatal("settlement changed training or rewards")
	}
}

func TestVincentAwakenedTickets(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "vincent.db"))
	const uid = 108
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var id, partner, wrong, ticket int
	check := func(fn func(*Player, int64)) {
		t.Helper()
		_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply { fn(p, now); return ok(Object{}) })
		if err != nil {
			t.Fatal(err)
		}
	}
	check(func(p *Player, now int64) {
		p.Gold = 40000
		p.Items = nil
		p.grantStack("local_metron_crystal", 40)
		p.grantStack("local_metron_fragment", 400)
		id = p.issue("010", 5, 2900, now)
		p.card(id).Overcome = 3
		p.card(id).Awake = 3
		partner = p.issue("010", 4, 0, now)
		wrong = p.issue("913", 3, 0, now)
		ticket = p.issue("914", 4, 0, now)
	})
	attempt := func(other, code int) {
		call(t, s, "/gym/AwakenOvercome", uid, code, "target_inst_id", fmt.Sprint(id), "target_cnt", "1", "src_inst_id_list", fmt.Sprintf("[%d,%d]", partner, other))
	}
	attempt(wrong, 2001)
	attempt(ticket, 1)
	attempt(ticket, 2001)
	check(func(p *Player, _ int64) {
		if p.Gold != 0 || len(p.Items) != 0 || p.card(id).AwakeOvercome != 1 || p.card(wrong) == nil || p.card(ticket) != nil || p.card(partner) != nil {
			t.Fatal("incorrect fourth transcendence charge")
		}
	})
}
