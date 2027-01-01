// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSearchMap(t *testing.T) {
	s := server(t, ":memory:")
	want := strings.Fields("017 002 003 020 030 001 018 013 023 019 021 050 007 015 029 006 024 033 011 032 035 014 005 012 016 025 031 008 027 028")
	data := call(t, s, "/explore/GetRef", 8, 1).(Object)
	rows := data["ref"].([]any)
	if len(rows) != len(want) || len(s.searchTargets) != len(want) {
		t.Fatalf("advertised %d targets, accepted %d", len(rows), len(s.searchTargets))
	}
	areas := call(t, s, "/reference/GetArea", 8, 1).(Object)["area"].([]any)
	for i, area := range areas {
		a := area.(Object)
		switch {
		case i > areaCount:
			if a["explore_id"] != a["id"] {
				t.Fatalf("lost abyss link for %v", a["id"])
			}
		case i == 0 || i > len(want):
			if a["explore_id"] != "" {
				t.Fatalf("unexpected search on %v", a["id"])
			}
		}
	}
	for i, card := range want {
		row := rows[i].(Object)
		id := "local_search_card_" + card
		if i == 0 {
			id = "017"
		}
		a := areas[i+1].(Object)
		if a["id"] != areaID(i) || a["explore_id"] != id {
			t.Fatalf("area %v links to %v, want %s", a["id"], a["explore_id"], id)
		}
		offer := s.searches[id]
		if row["serial"] != float64(i+1) || row["target_card_id"] != card || row["id"] != id || !s.searchTargets[id] ||
			row["cost"] != float64(offer.Cost) || row["target_stage_id"] != offer.Stage || row["max_play_cnt"] != float64(offer.Limit) {
			t.Fatalf("position %d expected card %s, got %v", i+1, card, row)
		}
		// Isolate each node to check its first host prize.
		player := 100 + i
		if _, err := s.Store.apply(context.Background(), uint32(player), func(p *Player, _ int64) Reply {
			for stage := 1; stage <= 20; stage++ {
				p.Stars[stageID(stage)] = 3
			}
			p.Search.Cleared = map[string]bool{id: true} // previously cleared on another day
			p.grantStack("AIRSHIP_TICKET", offer.Cost)
			return ok(nil)
		}); err != nil {
			t.Fatal(err)
		}
		begun := call(t, s, "/explore/Begin", player, 1, "ref_id", id, "type", "1", "inst_id", "0", "owner", "0", "friend_pvid", "0", "friend_leader_id", "0", "wave_info", "1").(Object)
		waves := begun["wave_info"].([]any)
		if len(waves) != len(offer.Waves) || waves[0].(Object)["stage_id"] != row["target_stage_id"] {
			t.Fatalf("wrong battle for %s", card)
		}
		won := call(t, s, "/explore/End", player, 1, "log_id", "1", "cleared_wave", strconv.Itoa(len(waves)), "play_info", `{"clear":1,"item_use":[]}`)
		checkDailyUpdate(t, s, player, won.(Object), "search", 1)
		inst := call(t, s, "/explore/GetInst", player, 1).(Object)
		if inst["inst"].([]any)[0].(Object)["ref_id"] != id || inst["cleared_explore"].([]any)[0] != id {
			t.Fatalf("wrong clear or host prize for %s", card)
		}
	}
	if !slices.Contains(s.generalPool(&Player{}, 1), "004") {
		t.Fatal("map change shrank the recruitment pool")
	}

	// Input order and serials are independent of the route. Event data
	// belongs to a separate mode and must survive a map rebuild.
	slices.Reverse(rows)
	data["event_ref"] = []any{Object{"id": "seasonal"}}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	s.village.Explore = raw
	if err := s.loadSearchMap(); err != nil {
		t.Fatal(err)
	}
	projected := call(t, s, "/explore/GetRef", 8, 1).(Object)
	if projected["ref"].([]any)[0].(Object)["id"] != guideSearch || projected["event_ref"].([]any)[0].(Object)["id"] != "seasonal" {
		t.Fatal("input ordering or event reference leaked into ordinary route")
	}
	delete(s.searches, "local_search_card_035")
	if s.loadSearchMap() == nil {
		t.Fatal("accepted a map with no playable Joy offer")
	}
}

func TestSearchRouteConfiguration(t *testing.T) {
	s := server(t, ":memory:")
	route := s.balance.searchRoute
	route[1].Card, route[2].Card = route[2].Card, route[1].Card
	route[29].Area = "Z050"
	if err := s.loadSearchMap(); err != nil {
		t.Fatal(err)
	}
	areas := call(t, s, "/reference/GetArea", 8, 1).(Object)["area"].([]any)
	rows := call(t, s, "/explore/GetRef", 8, 1).(Object)["ref"].([]any)
	if rows[1].(Object)["target_card_id"] != "003" || areas[2].(Object)["explore_id"] != "local_search_card_003" || areas[30].(Object)["explore_id"] != "" || areas[50].(Object)["explore_id"] != rows[29].(Object)["id"] {
		t.Fatal("configured map and list disagree")
	}
	for name, change := range map[string]func([]searchNode){
		"guide":          func(r []searchNode) { r[0].Card, r[1].Card = r[1].Card, r[0].Card },
		"duplicate card": func(r []searchNode) { r[2].Card = r[1].Card },
		"duplicate area": func(r []searchNode) { r[2].Area = r[1].Area },
		"tutorial":       func(r []searchNode) { r[0].Area = "Z000" },
		"abyss":          func(r []searchNode) { r[29].Area = "Z900" },
		"unknown":        func(r []searchNode) { r[29].Area = "Z04x" },
	} {
		s.balance.searchRoute = slices.Clone(route)
		change(s.balance.searchRoute)
		if s.loadSearchMap() == nil {
			t.Errorf("accepted %s", name)
		}
	}
	s.balance.searchRoute = route[:29]
	if s.loadSearchMap() == nil {
		t.Error("accepted incomplete route")
	}
}

func TestSearchMapExistingSaves(t *testing.T) {
	db := filepath.Join(t.TempDir(), "previous-map.db")
	s := server(t, db)
	const old = "local_search_card_004"
	const sienna = "local_search_card_020"
	begin := func(player int, id, helper string, code int) Object {
		return call(t, s, "/explore/Begin", player, code, "ref_id", id, "type", "1", "inst_id", "0", "owner", "0", "friend_pvid", "0", "friend_leader_id", "0", "vfid", helper, "wave_info", "1").(Object)
	}
	end := func(player, code int) {
		call(t, s, "/explore/End", player, code, "log_id", "1", "cleared_wave", "4", "play_info", `{"clear":1,"item_use":[]}`)
	}
	// Reproduce the old map with one finished run, two in flight,
	// and a fourth run on a target that remains available.
	s.searchTargets[old] = true
	for player, ref := range map[int]string{21: old, 22: old, 23: old, 24: sienna} {
		opening(t, s, player)
		for i := 1; i <= 10; i++ {
			winStage(t, s, player, i)
		}
		begin(player, ref, lantern, 1)
	}
	end(21, 1)
	s.Store.Close()
	s = server(t, db)
	qty := func(player int, ref string) int {
		for _, v := range call(t, s, "/lobby/GetItemInven", player, 1).(Object)["item"].([]any) {
			item := v.(Object)
			if item["ref_id"] == ref {
				return int(item["qty"].(float64))
			}
		}
		return 0
	}
	// A removed node cannot restart. The normal End request for a
	// battle still on screen can settle before the player re-enters.
	begin(23, old, lantern, 2001)
	end(23, 1)
	if qty(23, s.searches[old].TraceID) != 2 {
		t.Fatal("only earned wave traces should be present")
	}

	for range 2 {
		call(t, s, "/lobby/Enter", 21, 1)
		state := call(t, s, "/explore/GetInst", 21, 1).(Object)
		for _, k := range []string{"play_log", "cleared_explore", "inst", "retry_log"} {
			if len(state[k].([]any)) != 0 {
				t.Fatalf("hidden target in %s", k)
			}
		}
		if qty(21, s.searches[old].TraceID) != 2 {
			t.Fatal("loading the map must not collect an unclaimed host bonus")
		}
		call(t, s, "/lobby/Enter", 22, 1)
		if qty(22, "AIRSHIP_TICKET") != s.searches[old].Cost {
			t.Fatal("retired search should refund its reserved capsules once")
		}
		if len(call(t, s, "/abyss/GetHelperList", 22, 1).(Object)["virtual"].([]any)) != 1 {
			t.Fatal("lobby entry restored the helper")
		}
	}
	end(22, 2001)
	begin(22, old, lantern, 2001)
	call(t, s, "/explore/Entrust", 21, 2001, "ref_id", old, "type", "1", "inst_id", "0", "owner", "0")
	call(t, s, "/explore/Retry", 21, 2001, "ref_id", old, "price_type", "1", "price", "10")

	// A visible search also settles as a zero-wave loss on login.
	for range 2 {
		call(t, s, "/lobby/Enter", 24, 1)
		if qty(24, "AIRSHIP_TICKET") != s.searches[sienna].Cost {
			t.Fatal("expected a single Sienna refund in the login inventory")
		}
	}
	end(24, 2001)
	begin(24, sienna, lantern, 2001)

	// The retired battle must no longer block missions. Stage 11 gives
	// enough capsules to verify that the spent helper stays unavailable today.
	winStage(t, s, 22, 11)
	if qty(22, "AIRSHIP_TICKET") != s.searches[old].Cost+s.searches[sienna].Cost {
		t.Fatal("expected enough capsules for Sienna")
	}
	begin(22, sienna, lantern, 2001)
	tomorrow := s.Store.now().Add(24 * time.Hour)
	s.Store.now = func() time.Time { return tomorrow }
	if begin(22, sienna, lantern, 1)["log_id"] != 2.0 {
		t.Fatal("daily reset must release the helper and preserve the log counter")
	}
}

func TestSearchSwitchToJoy(t *testing.T) {
	s := server(t, ":memory:")
	const first, joy = "local_search_card_008", "local_search_card_035"
	const player = 78
	if _, err := s.Store.apply(t.Context(), player, func(p *Player, _ int64) Reply {
		for stage := 1; stage <= 20; stage++ {
			p.Stars[stageID(stage)] = 3
		}
		p.grantStack("AIRSHIP_TICKET", (s.searches[first].Limit+1)*s.searches[first].Cost+s.searches[joy].Cost)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	begin := func(ref string, code int) Object {
		t.Helper()
		return call(t, s, "/explore/Begin", player, code, "ref_id", ref, "type", "1", "inst_id", "0", "owner", "0", "friend_pvid", "0", "friend_leader_id", "0", "wave_info", "1").(Object)
	}
	win := func(ref string) {
		t.Helper()
		log := begin(ref, 1)["log_id"].(float64)
		call(t, s, "/explore/End", player, 1, "log_id", strconv.Itoa(int(log)), "cleared_wave", strconv.Itoa(len(s.searches[ref].Waves)), "play_info", `{"clear":1,"item_use":[]}`)
	}
	win(first)
	win(joy)
	for i := 1; i < s.searches[first].Limit; i++ {
		win(first)
	}
	begin(first, 2001)
	state := call(t, s, "/explore/GetInst", player, 1).(Object)
	prizes := state["inst"].([]any)
	if len(prizes) != 1 || prizes[0].(Object)["ref_id"] != first || len(state["cleared_explore"].([]any)) != 2 {
		t.Fatal("switching hunters must preserve the first prize and both clears")
	}
}
