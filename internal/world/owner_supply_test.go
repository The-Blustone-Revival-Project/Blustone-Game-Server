// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSupplyDistribution(t *testing.T) {
	s := server(t, ":memory:")
	ctx := context.Background()
	s.Store.SuppliesEnabled = true
	now := s.Store.now()
	s.Store.now = func() time.Time { return now }
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/accounts/v1/world-ready" {
			t.Error(r.URL.Path)
		}
		fmt.Fprint(w, `{"world_id":4,"supply_authority":"current"}`)
	}))
	defer auth.Close()
	i := Integration{store: s.Store, world: 4, client: auth.Client(), origin: auth.URL}
	list := func(id int) []int {
		rows := call(t, s, "/supply/RefreshSpecialList", id, 1).(Object)["special"].([]any)
		var ids []int
		for _, row := range rows {
			if row.(Object)["title"] == "World supplies" {
				ids = append(ids, int(row.(Object)["id"].(float64)))
			}
		}
		return ids
	}
	state := func() string {
		var raw string
		if err := s.Store.db.QueryRow("SELECT state FROM players WHERE pvid=14").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	list(14)
	list(15)
	before := state()
	now = now.Add(time.Second)
	ms := now.UnixMilli()
	job := delivery{ID: "bulk", Scheduled: ms, Until: ms + 300000, Expires: ms + 300000, Payload: map[string]string{"type": "world.supply.v1", "server_id": "4", "authority": "previous", "audience": "all", "pvid": "0", "fuel": "50", "free_manda": "0"}}
	if i.installSupply(ctx, job) != invalidJob {
		t.Fatal("stale authority")
	}
	job.Payload["authority"] = "current"
	install := func() {
		if err := i.installSupply(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	install()
	install()
	job.ID = "personal"
	job.Payload["audience"] = "player"
	job.Payload["pvid"] = "14"
	job.Payload["free_manda"] = "20"
	install()
	if state() != before {
		t.Fatal("distribution modified save")
	}
	now = now.Add(time.Second)
	ids := list(14)
	if len(ids) != 2 || len(list(15)) != 1 || len(list(16)) != 0 {
		t.Fatal(ids)
	}
	claim := func(a, b, want int) {
		call(t, s, "/supply/SpecialListReward", 14, want, "id_list", fmt.Sprintf("[%d,%d]", a, b))
	}
	shown := state()
	claim(ids[0], ids[0], 2001)
	if state() != shown {
		t.Fatal("partial credit")
	}
	claim(ids[0], ids[1], 1)
	claim(ids[0], ids[1], 2001)
	var old, newPlayer Player
	if json.Unmarshal([]byte(before), &old) != nil || json.Unmarshal([]byte(state()), &newPlayer) != nil || newPlayer.Free-old.Free != 20 || newPlayer.AP-old.AP != 100 || len(list(14)) != 0 {
		t.Fatal("claim totals")
	}
	tx, err := s.Store.db.Begin()
	if err != nil || deletePlayer(ctx, tx, 14) != nil || tx.Commit() != nil {
		t.Fatal("erase")
	}
	if len(list(14)) != 0 {
		t.Fatal("reset inherited offers")
	}
	now = now.Add(7 * 24 * time.Hour)
	if len(list(15)) != 0 {
		t.Fatal("expired")
	}
}
