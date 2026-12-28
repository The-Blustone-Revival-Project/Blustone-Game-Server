// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"testing/fstest"
)

func testEconomy(t *testing.T) economy {
	t.Helper()
	s := &Server{refs: map[string]json.RawMessage{}}
	if err := s.readBalance(balance.Defaults); err != nil {
		t.Fatal(err)
	}
	return s.balance
}

func TestPolishBatch(t *testing.T) {
	e := testEconomy(t)
	p := &Player{Gold: 100000}
	p.Mine.Owned = []jewel{{ID: 3, Level: 14, Rank: 1, Part: 1, Family: 1}}
	f := url.Values{"inst_id": {"3"}, "max_tries": {"10"}}
	var b polishBatch
	draw := 55
	r := e.polish(p, f, &b, func() (int, error) { v := draw; draw = 60; return v, nil })
	j := &p.Mine.Owned[0]
	if r.Code != 1 || r.Data.(Object)["tries"] != 2 || !b.success || b.initial != 55 || b.final != 61 || j.Level != 15 || j.Failed != 0 || p.Gold != 92500 {
		t.Fatal(r, b, j, p.Gold)
	}
	if e.polish(p, f, &b, rollPolish).Code == 1 {
		t.Fatal("exceeded cap")
	}
	j.Level = 14
	r = e.polish(p, f, &b, func() (int, error) { return 999, nil })
	if r.Code != 1 || b.success || b.attempts != 10 || j.Failed != 10 || j.Level != 14 || p.Gold != 55000 {
		t.Fatal(r, b, j, p.Gold)
	}
	e.Bonus.units = 10
	r = e.polish(p, f, &b, func() (int, error) { return 124, nil })
	if r.Code != 1 || b.initial != 125 || b.attempts != 1 || j.Failed != 0 || j.Level != 15 || p.Gold != 51250 {
		t.Fatal(r, b, j, p.Gold)
	}
	if e.Levels[13].chance(^uint32(0), e.Bonus) != 1000 {
		t.Fatal("probability overflow")
	}
}

func TestPolishAtomic(t *testing.T) {
	e := testEconomy(t)
	p := &Player{Gold: 37499}
	p.Mine.Owned = []jewel{{ID: 3, Level: 14}}
	f := url.Values{"inst_id": {"3"}, "max_tries": {"10"}}
	var b polishBatch
	calls := 0
	roll := func() (int, error) {
		calls++
		if calls == 1 {
			return 999, nil
		}
		return 0, errors.New("draw failed")
	}
	if e.polish(p, f, &b, roll).Code == 1 || calls != 0 {
		t.Fatal("insufficient budget")
	}
	p.Gold++
	if e.polish(p, f, &b, roll).Code == 1 || calls != 2 || p.Gold != 37500 || p.Mine.Owned[0].Failed != 0 || b.attempts != 0 {
		t.Fatal("partial debit")
	}
}

func TestGuildPricing(t *testing.T) {
	e := testEconomy(t)
	var p Player
	p.Guild.Joined = 11
	for _, tc := range []struct{ points, price, seconds int }{{15000, 1000, 150}, {3120000, 975, 145}, {15620000, 970, 145}, {135620000, 970, 145}} {
		p.Guild.Contribution = tc.points - captainContribution
		g := e.guild(&p)
		if tc.points == 135620000 && *g.Level != 8 {
			t.Fatal("missing guild level 8")
		}
		if g.Gem.cost(1000) != tc.price || g.Dispatch.cost(runSeconds) != tc.seconds {
			t.Fatal(tc, g)
		}
	}
	p.Guild.Joined = 0
	if e.guild(&p).Gem.cost(1000) != 1000 {
		t.Fatal("nonmember discount")
	}
}

func TestInvalidBalance(t *testing.T) {
	var s Server
	for _, data := range []string{`{"bonus_percentage_points":0.01}`, `{"extra":0}`, `{}`} {
		fs := fstest.MapFS{"gem-polishing.json": {Data: []byte(data)}, "guild-benefits.json": {Data: []byte("[]")}}
		if s.readBalance(fs) == nil {
			t.Fatal(data)
		}
	}
}
