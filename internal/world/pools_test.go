// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestRecruitmentPools(t *testing.T) {
	s := server(t, ":memory:")
	rules := s.balance.recruitment
	all := func(p *Player, key string) []string {
		var result []string
		for rank := 1; rank <= 4; rank++ {
			for _, id := range rules.pool(s, p.Book, rank, key) {
				if s.birth[id] != rank || slices.Contains(result, id) {
					t.Fatal(key, rank, id)
				}
				result = append(result, id)
			}
		}
		slices.Sort(result)
		return result
	}
	p := &Player{Book: map[string]int{}}
	base := all(p, "")
	for rank, want := range []int{0, 10, 9, 31, 27} {
		if rank > 0 && len(s.generalPool(p, rank)) != want {
			t.Fatal("general pool size", rank)
		}
	}
	if len(base) != 77 || !slices.Contains(base, "055") || len(all(p, "bogus")) != 0 {
		t.Fatal(base)
	}
	extras := map[string][]string{
		"christmas": {"097", "082"}, "valentine": {"086", "098"}, "spring": {"088", "087"},
		"summer": {"093", "095", "094"}, "halloween": {"034", "078", "060"}, "lantern": {"059"}, "new-year": {"085"},
	}
	for _, id := range []string{"047", "051", "046", "010", "022", "026"} {
		if slices.Contains(base, id) {
			t.Fatal(id)
		}
		p.Book[id] = 5
	}
	for _, ids := range extras {
		for _, id := range ids {
			p.Book[id] = 5
		}
	}
	unlocked := append(slices.Clone(base), "010", "022", "026")
	slices.Sort(unlocked)
	if !slices.Equal(all(p, ""), unlocked) {
		t.Fatal("incorrect discovery unlocks")
	}
	for key, ids := range extras {
		s.balance.recruitment.Active = []string{key}
		for rank := 1; rank <= 4; rank++ {
			for _, ref := range s.selectionPool(rank) {
				if !slices.Contains(base, ref) {
					t.Fatal("special hunter in selection pool", key, ref)
				}
			}
		}
		for _, player := range []*Player{p, {}} {
			want := append(all(player, ""), ids...)
			slices.Sort(want)
			if !slices.Equal(all(player, key), want) {
				t.Fatal(key, want)
			}
		}
	}
	for _, bad := range []string{"009", "901", "004_1", "999", "047", "097"} {
		broken := rules
		broken.Discovery = append(slices.Clone(rules.Discovery), bad)
		if broken.validate(s) == nil {
			t.Fatal(bad)
		}
	}
	rules.Active = []string{"summer", "summer"}
	if rules.validate(s) == nil {
		t.Fatal("duplicate banner")
	}
	rules.Active = []string{"unknown"}
	if rules.validate(s) == nil {
		t.Fatal("unknown banner")
	}
}

func TestActiveRecruitmentBanner(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 441
	trainedParty(t, s, uid)
	for i := 6; i <= 8; i++ {
		winStage(t, s, uid, i)
	}
	seedFreeManda(t, s, uid, 65)
	menu := func() []any {
		return call(t, s, "/shop/GetGachaEventRef2", uid, 1).(Object)["event"].([]any)
	}
	offers := menu()
	if len(offers) != 7 {
		t.Fatal(offers)
	}
	rules := &s.balance.recruitment
	mux := http.NewServeMux()
	RegisterEvents(mux, nil, "../../.local/reference")
	for i, key := range rules.Active {
		ids := rules.Banners[key]
		row := offers[i].(Object)
		var targets []struct{ ID string }
		if json.Unmarshal([]byte(row["target_char_id"].(string)), &targets) != nil || len(targets) != len(ids) || row["res_id"] != eventRoot+"recruit-"+key {
			t.Fatal(row)
		}
		for i, target := range targets {
			if target.ID != ids[i] {
				t.Fatal(row)
			}
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", row["res_id"].(string)+".png", nil))
		if w.Code == 200 {
			if c, err := png.DecodeConfig(w.Body); err != nil || c.Width != 640 || c.Height != 280 {
				t.Fatal(key, err)
			}
		} else {
			t.Fatal(key, w.Code)
		}
	}
	stale := offers[0].(Object)["id"].(string)
	rules.Active = []string{"summer"}
	draw := func(id string, code int) Object {
		return call(t, s, "/shop/GachaEvent", uid, code, "event_id", id, "ge_id", id, "cnt", "1", "bonus_level", "0").(Object)
	}
	draw(stale, 2001)
	id := menu()[0].(Object)["id"].(string)
	out := draw(id, 1)
	card := out["card_list"].([]any)[0].(Object)
	rank := int(card["rank"].(float64))
	if !slices.Contains(rules.pool(s, nil, rank, "summer"), card["ref_id"].(string)) || out["user"].(Object)["free_iap_qty"] != 35.0 {
		t.Fatal(out)
	}
	if draw(id, 1)["user"].(Object)["free_iap_qty"] != 5.0 {
		t.Fatal("single not repeatable")
	}
	draw(id, 2001)
}

func TestBannerWeights(t *testing.T) {
	s := server(t, ":memory:")
	r := s.balance.recruitment
	for _, banner := range append([]string{""}, r.Active...) {
		for rank := 1; rank <= 4; rank++ {
			counts := map[string]int{}
			for _, ref := range r.drawPool(s, nil, rank, banner) {
				counts[ref]++
			}
			for _, ref := range r.pool(s, nil, rank, banner) {
				want := 1
				if slices.Contains(r.Banners[banner], ref) {
					want = 3
				}
				if counts[ref] != want {
					t.Fatal(banner, rank, ref, counts[ref])
				}
				delete(counts, ref)
			}
			if len(counts) > 0 {
				t.Fatal(counts)
			}
		}
	}
	r.FeaturedWeight = 1
	if r.validate(s) == nil {
		t.Fatal("missing boost accepted")
	}
}
