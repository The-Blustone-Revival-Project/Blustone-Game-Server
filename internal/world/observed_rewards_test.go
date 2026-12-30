// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestDailyVeteranBonusRollback(t *testing.T) {
	s := server(t, ":memory:")
	attempts := 0
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/accounts/v1/resolve-player-context":
			json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "world_context": Object{"pvid": 42, "world_id": 1, "vip_exp": 40}})
		case "/internal/accounts/v1/daily-veteran":
			var request Object
			if json.NewDecoder(r.Body).Decode(&request) != nil || request["source"] != "goals" || request["otp"] != "synthetic" || len(request) != 4 {
				t.Error(request)
			}
			attempts++
			if attempts == 1 {
				w.WriteHeader(503)
				return
			}
			json.NewEncoder(w).Encode(pair(40, 60))
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer pv.Close()
	i := Integration{store: s.Store, world: 1, client: pv.Client(), origin: pv.URL}
	s.Validate = i.Validate
	claim := func(code int) Object {
		out, _ := call(t, s, "/dailyquest/RequestReward", 42, code, "daily_quest_id", "TODAY_QUEST", "target_val", "7").(Object)
		return out
	}
	call(t, s, "/dailyquest/GetInstList", 42, 1)
	claim(2001)
	if _, err := s.Store.apply(t.Context(), 42, func(p *Player, _ int64) Reply {
		p.daily = s.balance.daily
		for _, g := range p.daily[:7] {
			p.advanceDaily(g.ID, g.Target)
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	for _, g := range s.balance.daily[:7] {
		call(t, s, "/dailyquest/RequestReward", 42, 1, "daily_quest_id", g.ID, "target_val", strconv.Itoa(g.Target))
	}
	claim(6)
	receipt := claim(1)["reward"].(Object)
	if receipt["user"].(Object)["vip_exp"].(Object)["cur"] != 60.0 || receipt["item"].([]any)[0].(Object)["qty"] != 1.0 {
		t.Fatal(receipt)
	}
	claim(1)
	if attempts != 2 {
		t.Fatal(attempts)
	}
}

func TestFishCatalogAndDifficulty(t *testing.T) {
	s := server(t, ":memory:")
	f := s.village.Fishing
	if len(f.Pools) != 10 || len(f.Prices) != 10 {
		t.Fatal(f.Pools)
	}
	boundary := 0
	for _, species := range f.Rules.Species {
		for distance := 1; distance <= 3; distance++ {
			for grade, n := range []int{99, 20, 0} {
				rolls := []int{boundary, n, 0}
				r := f.Rules.draw(distance, func(limit int) int {
					x := rolls[0]
					rolls = rolls[1:]
					if x >= limit {
						t.Fatal(x, limit)
					}
					return x
				})
				if r.Fish != species.ID || r.Grade != grade+1 || r.Length < species.Min*100 || r.Length > species.Max*100 || s.village.fishPrice(r.Fish, r.Grade) != species.Prices[grade] {
					t.Fatal(r)
				}
			}
		}
		boundary += species.Weight
	}
	if f.Casts[0].Tuning["inc_val"].(int) <= f.Casts[2].Tuning["inc_val"].(int) || f.Casts[0].Tuning["dec_val_on_burn"].(int) >= f.Casts[2].Tuning["dec_val_on_burn"].(int) {
		t.Fatal("cast difficulty")
	}
	p := &Player{Items: []Item{{ID: 1, Ref: "FS009", Qty: 1}, {ID: 2, Ref: "FS003", Qty: 1}}, Fishing: Fishing{Grades: map[int]int{1: 2, 2: 2}}}
	if s.village.sellFish(p, "FS009", 2, 1).Code != 1 || p.Gold != 10000 || p.fishCounts("FS003")["s_cnt"] != 1 || p.fishCounts("FS009")["s_cnt"] != 0 {
		t.Fatal("species sale")
	}
}

func TestObservedRewardBoundaries(t *testing.T) {
	for rank, want := range map[int][2]int{1: {2500, 800}, 186: {1400, 325}, 1212: {800, 175}} {
		r := prizeAt(rank)
		if [2]int{r.Chips, r.Manda} != want {
			t.Fatal(rank, r)
		}
	}
	p := &Player{NextID: 1}
	p.Guild.Contribution = 9994250 - captainContribution
	p.claimContribution(Object{})
	if p.Guild.RewardStep != 3 {
		t.Fatal(p.Guild)
	}
	p.Guild.Contribution = 10000050 - captainContribution
	p.claimContribution(Object{})
	before := p.Gold
	p.claimContribution(Object{})
	if p.Guild.RewardStep != 4 || p.Gold != before || p.AP != 360 {
		t.Fatal(p.Guild, p.AP)
	}
	p.Guild.Contribution = 10750000 - captainContribution
	p.claimContribution(Object{})
	if p.Guild.RewardStep != 5 || p.Gold-before != 5000 {
		t.Fatal(p.Guild)
	}
}

func TestGuruRefillLimits(t *testing.T) {
	s := server(t, ":memory:")
	for rank, want := range map[int]int{10: 15, 11: 17, 12: 19} {
		xp := s.fuel.purchases[rank].minimum
		if got := refillLimit + fuelBonus(s.fuel.purchases, xp); got != want {
			t.Fatal(rank, got)
		}
	}
}
