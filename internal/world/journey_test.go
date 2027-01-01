// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestJourneySurvivesResetOnly(t *testing.T) {
	now := time.Date(2027, 1, 16, 12, 0, 0, 0, time.UTC)
	s, err := Open(":memory:", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.track = true
	s.hunterNames = map[string]string{"009": "Akasha"}
	ctx := context.Background()
	play := func(path string, run func(*Player, int64) Reply) {
		if _, err := s.apply(withAction(ctx, path, nil), 5, run); err != nil {
			t.Fatal(err)
		}
	}
	enter := func(p *Player, _ int64) Reply { return ok(nil) }
	play("/lobby/Enter", enter)
	play("/lobby/Enter", enter)
	now = now.Add(24 * time.Hour)
	play("/lobby/Enter", enter)
	play("/mission/Complete", func(p *Player, _ int64) Reply { p.Gold += 47; return reject("test") })
	play("/mission/Complete", func(p *Player, _ int64) Reply {
		p.Gold += 9
		p.countEvent("dispatches", 3)
		for i := 1; i <= 10; i++ {
			p.Stars[stageID(i)] = 3
		}
		return ok(nil)
	})
	var j journey
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/gameplay-world-4/submit" || r.Header.Get("Idempotency-Key") == "" {
			t.Error("missing binding")
		}
		var msg struct{ Payload map[string]string }
		if json.NewDecoder(r.Body).Decode(&msg) != nil || msg.Payload["server_id"] != "4" || msg.Payload["pvid"] != "5" {
			t.Error("bad payload")
		}
		raw, e := base64.RawURLEncoding.DecodeString(msg.Payload["projection"])
		j = journey{}
		if e != nil || json.Unmarshal(raw, &j) != nil {
			t.Error("invalid snapshot")
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	q := ErasureWorker{s, srv.Client(), srv.URL + "/v1/account-delete-world-4/"}
	publish := func() {
		j = journey{}
		for {
			err := q.publishJourney(ctx, "4")
			if err == sql.ErrNoRows {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	publish()
	if j.Run.Counts["days"] != 2 || j.Lifetime.Counts["longest"] != 2 || j.Run.Counts["highest_stage"] != 10 || j.Run.Counts["dispatches"] != 3 || j.Names["009"] != "Akasha" || j.Run.Counts["rupees_received"] != 9 || len(j.Run.Hunters) != 2 {
		t.Fatal(j)
	}
	play("/shop/GachaEvent", func(p *Player, at int64) Reply {
		new(recruitmentBatch).issue(p, "009", 2, at)
		return reject("cancelled")
	})
	play("/shop/GachaEvent", func(p *Player, at int64) Reply {
		new(recruitmentBatch).issue(p, "009", 2, at)
		return ok(nil)
	})
	now = time.Date(2027, 1, 17, 23, 59, 0, 0, time.UTC)
	play("/arena/BattleStart", func(p *Player, _ int64) Reply {
		p.BP = 21
		p.countEvent("invites_week_used", 4)
		return ok(nil)
	})
	publish()
	if c := j.Lifetime.Counts; c["invites_held"] != 21 || c["invites_week_used"] != 4 || c["invites_best_week"] != 4 {
		t.Fatal(c)
	}
	resets, err := q.Resetter("4")
	if err != nil {
		t.Fatal(err)
	}
	job := delivery{ID: "one", Scheduled: now.UnixMilli(), Expires: now.UnixMilli() + 300000, Until: now.UnixMilli() + 60000, Payload: map[string]string{"type": "fixture.reset.v1", "server_id": "4", "pvid": "5"}}
	if err = resets.reset(ctx, job); err != nil {
		t.Fatal(err)
	}
	publish()
	if j.Lifetime.HunterPulls["009"] != 1 || len(j.Run.HunterPulls) != 0 {
		t.Fatal("reset or rejected draw corrupted private history", j)
	}
	if j.Lifetime.Counts["invites_held"] != 0 || j.Lifetime.Counts["invites_best_week"] != 4 || j.Resets != 1 || j.Run.Counts["days"] != 0 || j.Lifetime.Counts["days"] != 2 {
		t.Fatal(j)
	}
	play("/lobby/Enter", enter)
	if err = resets.reset(ctx, job); err != nil {
		t.Fatal(err)
	}
	publish()
	if j.Resets != 1 || j.Run.Counts["days"] != 1 || j.Lifetime.Counts["days"] != 2 || j.Lifetime.Counts["invites_week_used"] != 4 || j.Run.Counts["invites_week_used"] != 0 {
		t.Fatal(j)
	}
	now = now.Add(time.Minute)
	play("/arena/Enter", enter)
	publish()
	if c := j.Lifetime.Counts; c["invites_week_used"] != 0 || c["invites_best_week"] != 4 {
		t.Fatal(c)
	}
	if err = q.erase(ctx, map[string]string{"type": "player.erasure_requested.v1", "pvid": "5"}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM journeys").Scan(&n); err != nil || n != 0 {
		t.Fatal("erasure retained statistics")
	}
}

func TestPullMixAndBalances(t *testing.T) {
	s, e := Open(":memory:", time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.track = true
	apply := func(path string, f url.Values, run func(*Player, int64) Reply) {
		r, e := s.apply(withAction(context.Background(), path, f), 5, run)
		if e != nil || r.Code != 1 {
			t.Fatal(r, e)
		}
	}
	apply("/lobby/Enter", nil, func(p *Player, _ int64) Reply {
		p.Tutorial = []Tutorial{{Kind: 2, Step: 1, Done: 1}}
		p.Items = []Item{{ID: 3, Ref: "GC10", Qty: 1}, {ID: 4, Ref: "AIRSHIP_TICKET", Qty: 3}}
		p.NextID = 5
		return ok(nil)
	})
	apply("/shop/GachaPremium", url.Values{"item_inst_id": {"3"}}, func(p *Player, now int64) Reply {
		p.Items = p.Items[1:]
		for i := 0; i < 11; i++ {
			new(recruitmentBatch).issue(p, "009", 4, now)
		}
		return ok(nil)
	})
	for _, path := range []string{"/gem/DailyFreeGacha", "/gem/PaidGacha", "/gem/MileageGacha"} {
		apply(path, nil, func(p *Player, _ int64) Reply {
			p.Mine.Draws++
			p.Mine.Owned = append(p.Mine.Owned, jewel{ID: p.NextID, Level: 1, Part: p.Mine.Draws, Family: 12, Rank: 3})
			p.NextID++
			return ok(nil)
		})
	}
	for _, path := range []string{"/shop/GachaEvent", "/gacha_period/DrawGacha"} {
		apply(path, nil, func(p *Player, now int64) Reply { new(recruitmentBatch).issue(p, "004", 2, now); return ok(nil) })
	}
	var raw []byte
	var j journey
	if e = s.db.QueryRow("SELECT body FROM journeys WHERE pvid=5").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &j); e != nil {
		t.Fatal(e)
	}
	for _, totals := range []totals{j.Lifetime, j.Run} {
		if totals.HunterPulls["009"] != 11 || totals.HunterPulls["004"] != 2 {
			t.Fatal(totals.HunterPulls)
		}
	}
	c := j.Lifetime.Counts
	for _, counts := range []map[string]int64{c, j.Run.Counts} {
		if counts["recruit_rank_4"] != 11 || counts["recruit_rank_2"] != 2 {
			t.Fatal(counts)
		}
		if counts["gem_rank_3"] != 3 || counts["gem_type_12_1"] != 1 || counts["gem_type_12_2"] != 1 || counts["gem_type_12_3"] != 1 || counts["gem_mileage"] != 0 {
			t.Fatal(counts)
		}
	}
	if c["pull_GC10"] != 11 || c["random"] != 10 || c["rare"] != 10 || c["pull_event"] != 1 || c["pull_daily"] != 1 || c["helium_received"] != 3 {
		t.Fatal(c)
	}
}

func journeyCounts(t *testing.T, s *Store, id uint32) map[string]int64 {
	t.Helper()
	var raw []byte
	var j journey
	if e := s.db.QueryRow("SELECT body FROM journeys WHERE pvid=?", id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if e := json.Unmarshal(raw, &j); e != nil {
		t.Fatal(e)
	}
	return j.Lifetime.Counts
}
