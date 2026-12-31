// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"net/url"
	"testing"
)

func TestHunterLocksFollowInstance(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*Player, int)
	}{
		{"cruise override", func(p *Player, id int) { p.Battle = &Battle{Deck: [5]int{id}} }},
		{"search", func(p *Player, id int) { p.Search.Active = &searchRun{Party: [5]int{id}} }},
		{"abyss", func(p *Player, id int) { p.Abyss.Active = &Battle{Deck: [5]int{id}} }},
		{"leader", func(p *Player, id int) { p.Leader = id }},
		{"exploration reserve", func(p *Player, id int) { p.Deck[4] = id }},
		{"saved dispatch", func(p *Player, id int) { p.Preset = [5]int{1, 0, 0, 0, id} }},
		{"departed dispatch", func(p *Player, id int) { p.Dispatch = &Dispatch{Deck: [5]int{1, 0, 0, 0, id}, Count: 1} }},
		{"offense", func(p *Player, id int) { p.Club.Attack = [5]int{1, 0, 0, 0, id} }},
		{"defense", func(p *Player, id int) { p.Club.Defense = [5]int{1, 0, 0, 0, id} }},
		{"manual", func(p *Player, id int) { p.card(id).Lock = 1 }},
		{"tutorial", func(p *Player, id int) { p.Recruit = id }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fresh(11, 100)
			id := p.issue("032", 2, 0, 100)
			spare := p.issue("032", 2, 0, 100)
			tc.set(p, id)
			for _, use := range []hunterUse{releaseHunter, gymMaterial, groupMaterial, transcendMaterial} {
				if p.hunterLock(p.card(id), use) == "" || p.hunterLock(p.card(spare), use) != "" {
					t.Fatalf("wrong instance for action %d", use)
				}
			}
		})
	}
}

func TestHunterLockTransitions(t *testing.T) {
	p := fresh(12, 100)
	id := p.issue("010", 4, 0, 100)
	c := p.card(id)
	p.Leader = id
	p.Preset = [5]int{id}
	p.Dispatch = &Dispatch{Deck: p.Preset, Count: 1}
	c.Lock = 1
	require := func(want string) {
		t.Helper()
		if got := p.hunterLock(c, releaseHunter); got != want {
			t.Fatalf("lock %q, want %q", got, want)
		}
	}
	require("team leader")
	p.Leader = 1
	require("active dispatch")
	p.Dispatch.Receipt = []byte("{}")
	require("dispatch deck")
	p.Preset = [5]int{}
	require("locked hunter")
	c.Lock = 0
	require("")
	p.Deck = [5]int{2}
	p.Leader = 2
	p.card(1).Lock = 0
	if p.cardView(p.card(1))["lock"] != 1 || p.hunterLock(p.card(1), releaseHunter) == "" {
		t.Fatal("gym tutorial captain exposed")
	}
	p.card(1).Rank = 2
	if p.cardView(p.card(1))["lock"] != 0 || p.hunterLock(p.card(1), releaseHunter) != "" {
		t.Fatal("permanent former leader lock")
	}
}

func TestGymDuringUnrelatedDispatch(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 55
	opening(t, s, uid)
	for n := 1; n <= 10; n++ {
		winStage(t, s, uid, n)
	}
	var target, source, busy int
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		target = p.issue("032", 2, 0, now)
		source = p.issue("017", 1, 0, now)
		busy = p.issue("017", 1, 0, now)
		p.Preset = [5]int{busy}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "1", "is_tuto", "0", "deck_type", "2")
	level := func(dst, src, code int) {
		t.Helper()
		call(t, s, "/gym/LevelUp", uid, code, "is_tuto", "0", "target_inst_id", fmt.Sprint(dst), "source_inst_list", fmt.Sprintf("[%d]", src))
	}
	level(target, busy, 2001)
	level(busy, source, 2001)
	level(target, source, 1)
	p, err := saved(t.Context(), s.Store.db, uid)
	if err != nil || !p.onDispatch(busy) || p.card(busy) == nil || p.card(source) != nil || p.card(target).XP != 100 {
		t.Fatal("wrong dispatch or training result", err)
	}
}

func TestReleaseAdvancedHunterByBaseRank(t *testing.T) {
	s := server(t, ":memory:")
	p := fresh(13, 100)
	id := p.issue("010", 5, 2900, 100)
	c := p.card(id)
	c.Awake, c.Overcome = 1, 3
	if p.hunterLock(c, groupMaterial) == "" {
		t.Fatal("automatic training would consume advanced hunter")
	}
	r := s.release(p, url.Values{"inst_id_list": {fmt.Sprintf("[%d]", id)}})
	if r.Code != 1 || p.card(id) != nil || len(p.Items) != 1 || p.Items[0].Qty != 70 {
		t.Fatal(r)
	}
}

func TestReleaseMirageAndJewels(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 56
	opening(t, s, uid)
	for n := 1; n <= 25; n++ {
		winStage(t, s, uid, n)
	}
	var sold, other, loose, kept int
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		sold = p.issue("010", 4, 0, now)
		other = p.issue("010", 4, 0, now)
		p.enterRuins(now, 1, map[string]int{"010": sold})
		p.Mirage.Deck = []int{sold}
		p.Mirage.Healed = []int{sold}
		p.Mirage.EnemyHP[0] = 1234
		p.Mirage.HP[sold] = 2300
		for i, id := range []int{sold, sold, other, 0} {
			j := jewel{ID: p.NextID, Hunter: id, Part: 1 + i%2, Family: 1, Level: 1, Rank: 1, Position: 1}
			if id == other {
				kept = j.ID
			}
			if id == 0 {
				loose = j.ID
				j.Position = 0
			}
			p.Mine.Owned = append(p.Mine.Owned, j)
			p.Mine.Draws++
			p.NextID++
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	sale := func(list string, code int) { t.Helper(); call(t, s, "/shop/SellCard", uid, code, "inst_id_list", list) }
	sale(fmt.Sprintf("[%d,1]", sold), 2001)
	p, err := saved(t.Context(), s.Store.db, uid)
	if err != nil || len(p.Mine.Owned) != 4 || p.Mirage.HP[sold] != 2300 || p.hunterLock(p.card(sold), groupMaterial) == "" {
		t.Fatal("partial sale or automatic selection", err)
	}
	list := fmt.Sprintf("[%d]", sold)
	sale(list, 1)
	sale(list, 2001)
	p, err = saved(t.Context(), s.Store.db, uid)
	if err != nil || p.card(sold) != nil || p.card(other) == nil || len(p.Mine.Owned) != 2 || p.Mine.Owned[0].ID != kept || p.Mine.Owned[1].ID != loose {
		t.Fatal("wrong jewel cleanup", err)
	}
	if !p.validMirage() || len(p.Mirage.Deck) != 0 || p.Mirage.HP[p.Leader] != 2300 || p.Mirage.EnemyHP[0] != 1234 || p.Mirage.firstAid() != 10 {
		t.Fatal("run changed", p.Mirage)
	}
	call(t, s, "/mirage/RegisterDeck", uid, 1, "inst_list", fmt.Sprintf("[%d]", p.Leader))
}

func TestHunterRemovalPreservesPendingMirageReward(t *testing.T) {
	s := server(t, ":memory:")
	p := fresh(57, 100)
	id := p.issue("010", 4, 0, 100)
	p.Mirage = Mirage{State: 2, Floor: 1, Stair: 1, HP: map[int]int{id: 0, 1: 200}, Deck: []int{id, 1}, Last: &mirageEnd{Floor: 1, Stair: 1}}
	p.consumeHunters([]int{id})
	f := url.Values{"floor": {"1"}, "stair": {"1"}}
	claim := func() int { return s.ruins.handle(p, "/mirage/Reward", f, 101, nil).Code }
	if len(p.Mirage.Deck) != 1 || p.Mirage.Deck[0] != 1 || claim() != 1 || claim() != 2001 || p.Mirage.Stair != 2 {
		t.Fatal("pending reward lost or repeated")
	}
}
