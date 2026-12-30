// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"strconv"
	"strings"
	"testing"
)

// Gameplay 3, 5:24-6:30. Membership by role and base rarity only.
func TestTraceHunterCatalog(t *testing.T) {
	s := server(t, ":memory:")
	var p Player
	seen := map[string]bool{}
	for _, line := range strings.Split(`1 1 006 017 019
1 2 002 021 032
1 3 012 023 028 037 038 040 042 044 045 051 061
1 4 010 047 052 056 066 075 082 086 090 093 096 097
2 1 009 011 018
2 2 005 024 034
2 3 003 027 029 036 041 043 048 053 062
2 4 046 063 071 076 079 081 083 088 091 095
3 1 007 014 020
3 2 015 025
3 3 001 031 033 039 054 055 059
3 4 064 067 068 072 077 084 087 092 098
4 1 004 016 026
4 2 013 022 030
4 3 008 035 049 050 057 058 060
4 4 065 069 070 073 074 078 080 085 089 094`, "\n") {
		fields := strings.Fields(line)
		role, _ := strconv.Atoi(fields[0])
		rank, _ := strconv.Atoi(fields[1])
		for _, id := range fields[2:] {
			if seen[id] || s.birth[id] != rank || s.training.hunters[id].role != role {
				t.Fatalf("invalid role/rank or duplicate %s in %s", id, line)
			}
			seen[id] = true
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
