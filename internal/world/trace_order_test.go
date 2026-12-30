// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"strconv"
	"strings"
	"testing"
)

// Gameplay 3, 5:24–6:30. Separate Recruit (R) from Items Collected (C).
// The score checks below preserve provisional tuning only. The client
// copies previews before sorting, so these checks cannot predict UI order.
func TestTraceHunterOrder(t *testing.T) {
	s := server(t, ":memory:")
	p := Player{skillRules: s.training.hunters}
	seen := map[string]bool{}
	for _, line := range strings.Split(`1 4 R 047
1 3 R 040 042 044 045 038 051 037 012 028 023
1 2 R 021 002
1 1 R 019 017 006
1 4 C 097 096 010 093 090 086 082 075 066 056 052
1 3 C 061
1 2 C 032
2 3 R 041 043 048 053 003 029 027
2 2 R 024
2 1 R 018 011
2 4 C 046 091 088 083 081 079 076 071 063 095
2 3 C 036 062
2 2 C 005 034
2 1 C 009
3 4 R 068
3 3 R 054 001 039 033 031 055
3 1 R 020 007
3 4 C 098 092 087 084 077 072 067 064
3 3 C 059
3 2 C 015 025
3 1 C 014
4 4 R 074 070
4 3 R 057 058 050 049 035 008
4 1 R 016
4 4 C 094 089 085 080 078 073 069 065
4 3 C 060
4 2 C 030 022 013
4 1 C 026 004`, "\n") {
		fields := strings.Fields(line)
		role, _ := strconv.Atoi(fields[0])
		rank, _ := strconv.Atoi(fields[1])
		var prev float32
		for j, id := range fields[3:] {
			if seen[id] || s.birth[id] != rank || s.training.hunters[id].role != role {
				t.Fatalf("invalid role/rank or duplicate %s in %s", id, line)
			}
			seen[id] = true
			// Raised one-star baselines must survive their first promotion.
			if id == "017" || id == "019" {
				previous := 0
				for r := 1; r <= 5; r++ {
					promoted := Card{Ref: id, Rank: r}
					p.unlockSkills(&promoted, nil)
					_, power := s.strength.project(promoted, "")
					if power <= previous {
						t.Errorf("%s power fell at rank %d", id, r)
					}
					previous = power
				}
			}
			if id != "009" {
				found := false
				for _, trace := range s.traces {
					if trace.CardID == id {
						found = true
						if trace.Collect != 20<<(rank-1) || trace.Rank != rank {
							t.Errorf("wrong trace cost %s", id)
						}
					}
				}
				if !found {
					t.Errorf("missing traces for %s", id)
				}
			}
			c := Card{Ref: id, Rank: rank}
			p.unlockSkills(&c, nil)
			view, shown := s.strength.project(c, "")
			stat := func(k string) float32 { n, _ := strconv.Atoi(view[k].(string)); return float32(n) }
			score := combatPower(rank, c.skillLevels(), s.strength[hunterRank{id, rank}].base, stat("hp"), stat("atk"), stat("def"))
			if j > 0 && prev < score {
				t.Errorf("%s %.4f before %s %.4f in %s", fields[j+2], prev, id, score, line)
			}
			if j > 0 && prev == score {
				t.Logf("tie %s and %s", fields[j+2], id)
			}
			if want := map[string]int{"017": 622, "024": 1574, "021": 1475, "022": 1288, "013": 1275, "025": 1251}[id]; want != 0 && shown != want {
				t.Errorf("%s got %d want %d", id, shown, want)
			}
			prev = score
		}
	}
	if len(seen) != 98 {
		t.Fatal(len(seen))
	}
	// Compare the actual client catalog against the evidence, including extras
	// that the server's recruitment and trace indexes would silently skip.
	var counts [5]int
	published := map[string]bool{}
	for _, raw := range call(t, s, "/reference/GetCard", 77, 1).([]any) {
		row := raw.(Object)
		id := row["id"].(string)
		if isTrainer(id) {
			continue
		}
		if !seen[id] || published[id] {
			t.Fatalf("unexpected or duplicate Trace Hunter card %s", id)
		}
		published[id] = true
		counts[int(row["base"].(Object)["role"].(float64))]++
	}
	if counts != [5]int{0, 29, 25, 21, 23} {
		t.Fatal("published role counts", counts)
	}
	for _, raw := range call(t, s, "/reference/GetItem", 77, 1).(Object)["item"].([]any) {
		item := raw.(Object)
		if item["use_type"] == float64(3) {
			ref := item["effect"].(string)
			if !seen[ref] && !isTrainer(ref) {
				t.Fatal("unexpected trace target", ref)
			}
		}
	}
	for id := range seen {
		alias := id + "_1"
		trace := "local_library_trace_" + alias
		if _, ok := s.itemPrices[trace]; ok || s.Store.supplyItems[trace] != "" || s.Store.hunterNames[alias] != "" {
			t.Fatal("awakened alias in inventory or supply catalog", alias)
		}
	}
	for rank := 1; rank <= 4; rank++ {
		ids := s.selectionPool(rank)
		ids = append(ids, s.generalPool(&p, rank)...)
		for banner := range banners {
			ids = append(ids, s.balance.recruitment.drawPool(s, p.Book, rank, banner)...)
		}
		for _, id := range ids {
			if !seen[id] {
				t.Fatal("non-catalog recruit", id)
			}
		}
	}
}

func TestAwakenedHunterKeepsBaseIdentity(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 77
	const trace = "local_library_trace_017"
	call(t, s, "/lobby/GetCardInven", uid, 1)
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		id := p.issue("017", 5, 2900, now)
		p.card(id).Awake = 1
		p.Book["017_1"] = 5
		p.grantStack(trace+"_1", 1)
		p.grantStack(trace, 20)
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, field := range map[string]string{"/lobby/GetCardInven": "awk_step", "/lobby/GetCardBook": "rank", "/lobby/GetItemInven": "qty"} {
		data := call(t, s, path, uid, 1)
		ref, want := "017", 1
		if field == "qty" {
			data = data.(Object)["item"]
			ref, want = trace, 20
		} else if field == "rank" {
			want = 5
		}
		found := false
		for _, v := range data.([]any) {
			row := v.(Object)
			if row["ref_id"] == ref+"_1" {
				t.Fatal(path, "returned awakened alias")
			}
			if row["ref_id"] == ref && row[field] == float64(want) {
				found = true
			}
		}
		if !found {
			t.Fatal(path, "missing base identity", ref, field)
		}
	}
	player, err := saved(t.Context(), s.Store.db, uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range player.Items {
		if it.Ref == trace+"_1" && it.Qty == 1 {
			return
		}
	}
	t.Fatal("inventory read removed a stored item")
}
