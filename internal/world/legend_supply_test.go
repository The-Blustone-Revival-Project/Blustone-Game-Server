// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLegendGift(t *testing.T) {
	db := filepath.Join(t.TempDir(), "vincent.db")
	now := abyssSunday
	var xp uint32
	open := func() *Server {
		s := server(t, db)
		s.Store.now = func() time.Time { return time.Unix(now, 0) }
		s.Validate = func(_ context.Context, id uint32, _ string) (Identity, error) {
			return Identity{Valid: true, PVID: id, VIP: &xp}, nil
		}
		return s
	}
	s := open()
	xp = uint32(s.fuel.purchases[13].minimum) - 1
	const uid = 83
	list := func() []any { return call(t, s, "/supply/RefreshSpecialList", uid, 1).(Object)["special"].([]any) }
	read := func() int { return len(call(t, s, "/lobby/GetCardInven", uid, 1).([]any)) }
	notice := func() any { return call(t, s, "/lobby/GetNotiInfo", uid, 1).(Object)["supply_special"] }
	if len(list()) != 0 || read() != 2 || notice() != 0.0 {
		t.Fatal("early parcel")
	}
	xp++
	if notice() != 1.0 {
		t.Fatal("missing notification")
	}
	lobby := call(t, s, "/lobby/Enter", uid, 1).(Object)["special"].([]any)
	if len(lobby) != 1 || len(list()) != 1 || read() != 2 {
		t.Fatal("expected an unclaimed parcel", lobby)
	}
	row := lobby[0].(Object)
	if row["expire_date"] != 0.0 || row["card_list"] != `[{"id":"010","qty":1}]` || row["item_list"] != "[]" || row["title"] == "" {
		t.Fatal(row)
	}
	id := int(row["id"].(float64))
	check := func(claimed bool) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
			if p.VincentGranted != claimed || (p.Book["010"] > 0) != claimed || slices.Contains(s.generalPool(p, 4), "010") != claimed {
				t.Fatal("discovery or pool changed at wrong time")
			}
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	s.Store.Close()
	now += 365 * daySeconds
	s = open()
	if len(list()) != 1 || list()[0].(Object)["id"] != row["id"] {
		t.Fatal("parcel expired or changed")
	}
	claim := func(ids string, code int) Object {
		return call(t, s, "/supply/SpecialListReward", uid, code, "id_list", ids).(Object)
	}
	ids := fmt.Sprintf("[%d]", id)
	claim(fmt.Sprintf("[%d,%d]", id, id), 2001)
	claim(fmt.Sprintf("[%d,99999]", id), 2001)
	check(false)
	res := claim(ids, 1)
	card := res["card"].([]any)[0].(Object)
	if card["ref_id"] != "010" || card["rank"] != 4.0 || card["exp"] != 0.0 || card["skill_1_level"] != 1.0 || len(res["card"].([]any)) != 1 {
		t.Fatal(res)
	}
	check(true)
	claim(ids, 2001)
	s.Store.Close()
	s = open()
	if read() != 3 || len(list()) != 0 || notice() != 0.0 {
		t.Fatal("gift replayed")
	}
}

func TestLegendCollectAll(t *testing.T) {
	s := server(t, ":memory:")
	const id = 85
	xp := uint32(s.fuel.purchases[13].minimum)
	s.Validate = func(_ context.Context, id uint32, _ string) (Identity, error) {
		return Identity{Valid: true, PVID: id, VIP: &xp}, nil
	}
	mutate := func(edit func(*Player, int64)) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply { edit(p, now); return ok(nil) }); err != nil {
			t.Fatal(err)
		}
	}
	mutate(func(p *Player, now int64) {
		p.Supply.ParcelID = p.NextID
		p.NextID++
		p.Supply.Expires = now + daySeconds
		for len(p.Cards) < 100 {
			p.issue("017", 1, 0, now)
		}
	})
	list := func() []any { return call(t, s, "/supply/RefreshSpecialList", id, 1).(Object)["special"].([]any) }
	rows := list()
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	all := fmt.Sprintf("[%v,%v]", rows[0].(Object)["id"], rows[1].(Object)["id"])
	call(t, s, "/supply/SpecialListReward", id, 2001, "id_list", all)
	if len(list()) != 2 {
		t.Fatal("lost parcel on failed batch")
	}
	mutate(func(p *Player, _ int64) {
		if p.VincentGranted || p.Gold != 10000 || len(p.Cards) != 100 {
			t.Fatal("partial claim")
		}
		p.Cards = p.Cards[:99]
	})
	out := call(t, s, "/supply/SpecialListReward", id, 1, "id_list", all).(Object)
	if len(out["card"].([]any)) != 1 || len(out["target_inst_id"].([]any)) != 2 || len(list()) != 0 {
		t.Fatal(out)
	}
	mutate(func(p *Player, _ int64) {
		if !p.VincentGranted || p.Gold != 10250 || len(p.Cards) != 100 || p.Book["010"] != 4 {
			t.Fatal("missing mixed rewards")
		}
		p.Cards = p.Cards[:99]
	})
	if len(list()) != 0 {
		t.Fatal("gift reissued after release")
	}
}
