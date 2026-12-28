// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDefeatRefundPolicies(t *testing.T) {
	dir := t.TempDir()
	files, err := balance.Defaults.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		raw, e := balance.Defaults.ReadFile(file.Name())
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, file.Name()), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("WORLD_BALANCE_DIR", dir)
	for _, fuel := range []bool{true, false} {
		for _, entry := range []bool{true, false} {
			t.Run(fmt.Sprintf("fuel=%t/entry=%t", fuel, entry), func(t *testing.T) {
				policy := fmt.Sprintf(`{"cruise_fuel":%t,"abyss_fuel":%t,"abyss_entry":%t}`, !fuel, fuel, entry)
				if err := os.WriteFile(filepath.Join(dir, "defeat-refunds.json"), []byte(policy), 0600); err != nil {
					t.Fatal(err)
				}
				s := server(t, ":memory:")
				s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
				const id = 83
				openAbyss(t, s, id)
				read := func() *Player {
					p, err := saved(t.Context(), s.Store.db, id)
					if err != nil || p == nil {
						t.Fatal(err)
					}
					return p
				}
				before := read().AP
				start := call(t, s, startPath, id, 1, "stage_id", stageID(1)).(Object)
				want := before
				if fuel {
					want = int(start["ap"].(float64))
				}
				for range 2 {
					call(t, s, endPath, id, 1, "stage_id", stageID(1), "play_info", `{"clear":0}`)
					if got := read().AP; got != want {
						t.Fatalf("Cruise fuel %d want %d", got, want)
					}
				}
				call(t, s, "/abyss/Start", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "friend_pvid", "0", "friend_leader_id", "0", "vfid", "")
				if !fuel {
					want -= 30
				}
				// A policy edit during combat must not change already reserved terms.
				s.balance.refunds = defeatRefunds{abyssFuel: !fuel, abyssEntry: !entry}
				finish := func() any {
					return call(t, s, "/abyss/Complete", id, 1, "abyss_id", cavern, "stage_id", "a_01_01", "log_id", "1", "play_info", `{"clear":0}`)
				}
				if !reflect.DeepEqual(finish(), finish()) {
					t.Fatal("receipt changed")
				}
				p := read()
				if p.AP != want || (p.Abyss.Remaining == 1) != entry {
					t.Fatalf("fuel %d want %d, entries %d", p.AP, want, p.Abyss.Remaining)
				}
			})
		}
	}
}
