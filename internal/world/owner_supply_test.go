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

func TestInboxRewardIcons(t *testing.T) {
	calendar := Calendar{ParcelID: 1, Expires: 200, BoxID: 2, BoxExpires: 200}
	other := calendar.specials(100)
	if len(other) != 2 {
		t.Fatal(other)
	}
	for _, row := range other {
		if gems, ok := row["gem_list"].([]Object); !ok || gems == nil || len(gems) != 0 {
			t.Fatal(row)
		}
	}
	for _, tc := range []struct {
		name        string
		fuel, manda int
	}{
		{"fuel", 50, 0}, {"manda", 0, 20}, {"both", 50, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Player{Inbox: map[int64]supplyReceipt{1: {ID: 9}}, offers: []supplyOffer{{campaign: 1, expires: 200, fuel: tc.fuel, manda: tc.manda}}}
			rows := p.inboxRows(100)
			if len(rows) != 1 {
				t.Fatal(rows)
			}
			raw, err := json.Marshal(rows[0])
			if err != nil {
				t.Fatal(err)
			}
			var parcel struct {
				AP    int      `json:"ap"`
				Free  int      `json:"free_iap"`
				Gems  []Object `json:"gem_list"`
				Items string   `json:"item_list"`
				Cards string   `json:"card_list"`
				Skins string   `json:"skin_list"`
			}
			if err = json.Unmarshal(raw, &parcel); err != nil {
				t.Fatal(err)
			}
			if parcel.AP != tc.fuel || parcel.Free != tc.manda || parcel.Gems == nil || len(parcel.Gems) != 0 || parcel.Items != "[]" || parcel.Cards != "[]" || parcel.Skins != "[]" {
				t.Fatal(string(raw))
			}
		})
	}
}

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
	job := delivery{ID: "bulk", Scheduled: ms, Until: ms + 300000, Expires: ms + 300000, Payload: map[string]string{"message": "", "starts_at": "0", "ends_at": "0", "claim_seconds": "604800", "type": "world.supply.v1", "server_id": "4", "authority": "previous", "audience": "all", "pvid": "0", "fuel": "50", "free_manda": "0"}}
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
	job.ID = "inventory-only"
	job.Payload["fuel"] = "0"
	job.Payload["items"] = "GC2:1"
	job.Payload["message"] = "Separate inventory drop"
	install()
	job.Payload["fuel"] = "50"
	job.Payload["message"] = ""
	delete(job.Payload, "items")
	job.ID = "personal"
	job.Payload["audience"] = "player"
	job.Payload["pvid"] = "14"
	job.Payload["grant_id"] = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	job.Payload["free_manda"] = "20"
	for _, bad := range []string{"", "VIP1:1", "914:1", "GC6:1", "LOCAL_PRACTICE_FISH:1", "local_summit_box:1", "missing:1", "GC2:1,GC2:2", "GC2:0", "GC2:100001"} {
		job.Payload["items"] = bad
		if i.installSupply(ctx, job) != invalidJob {
			t.Fatal("accepted invalid items", bad)
		}
	}
	job.Payload["items"] = "GC2:3,AIRSHIP_TICKET:8,RP1:50,BP1:2,FC1:5"
	install()
	job.ID = "retry-after-broker-retention"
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
	var preview bool
	for _, raw := range call(t, s, "/supply/RefreshSpecialList", 14, 1).(Object)["special"].([]any) {
		row := raw.(Object)
		if row["honor"] == float64(5) {
			preview = row["bp"] == float64(2) && row["gold"] == float64(50) && row["item_list"] == `[{"id":"AIRSHIP_TICKET","qty":8},{"id":"GC2","qty":3}]`
		}
	}
	if !preview {
		t.Fatal("missing bundle preview")
	}
	shown := state()
	claim(ids[0], ids[0], 2001)
	if state() != shown {
		t.Fatal("partial credit")
	}
	claimed := call(t, s, "/supply/SpecialListReward", 14, 1, "id_list", fmt.Sprintf("[%d,%d]", ids[0], ids[1])).(Object)
	var count int
	if err := s.Store.db.QueryRow("SELECT count(*) FROM event_grants WHERE collected IS NOT NULL").Scan(&count); err != nil || count != 1 {
		t.Fatal("grant tracking", count, err)
	}
	if len(claimed["item"].([]any)) != 2 {
		t.Fatal(claimed)
	}
	claim(ids[0], ids[1], 2001)
	var old, newPlayer Player
	if json.Unmarshal([]byte(before), &old) != nil || json.Unmarshal([]byte(state()), &newPlayer) != nil || newPlayer.Free-old.Free != 20 || newPlayer.AP-old.AP != 100 || len(list(14)) != 0 {
		t.Fatal("claim totals")
	}
	if newPlayer.BP-old.BP != 2 || newPlayer.Gold-old.Gold != 50 || newPlayer.Club.Honor-old.Club.Honor != 5 {
		t.Fatal("wallet credits")
	}
	for ref, want := range map[string]int{"GC2": 3, "AIRSHIP_TICKET": 8} {
		for _, item := range old.Items {
			if item.Ref == ref {
				want += item.Qty
			}
		}
		for _, item := range newPlayer.Items {
			if item.Ref == ref {
				want -= item.Qty
			}
		}
		if want != 0 {
			t.Fatal("stack credit", ref, want)
		}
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

func TestAllSupplyDeadline(t *testing.T) {
	s := server(t, ":memory:")
	now := s.Store.now()
	s.Store.now = func() time.Time { return now }
	s.Store.SuppliesEnabled = true
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"world_id":4,"supply_authority":"current"}`)
	}))
	defer auth.Close()
	i := Integration{store: s.Store, world: 4, client: auth.Client(), origin: auth.URL}
	check := func(uid int, deadline int64) int {
		t.Helper()
		for _, v := range call(t, s, "/supply/RefreshSpecialList", uid, 1).(Object)["special"].([]any) {
			row := v.(Object)
			if row["title"] == "Scheduled" {
				if deadline == 0 || int64(row["expire_date"].(float64)) != deadline {
					t.Fatal(uid, row)
				}
				return int(row["id"].(float64))
			}
		}
		if deadline != 0 {
			t.Fatal("missing offer", uid)
		}
		return 0
	}
	check(14, 0)
	ms := now.UnixMilli()
	start := now.Unix() + 60
	end := start + 3600
	job := delivery{ID: "scheduled", Scheduled: ms, Until: ms + 300000, Expires: ms + 300000, Payload: map[string]string{
		"message": "Scheduled", "starts_at": fmt.Sprint(start), "ends_at": fmt.Sprint(start), "claim_seconds": "604800", "type": "world.supply.v1", "server_id": "4", "authority": "current", "audience": "all", "pvid": "0", "fuel": "50", "free_manda": "0"}}
	if i.installSupply(t.Context(), job) != invalidJob {
		t.Fatal("zero length")
	}
	job.Payload["ends_at"] = fmt.Sprint(end)
	if err := i.installSupply(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start-1, 0)
	check(14, 0)
	check(15, 0)
	now = time.Unix(start, 0)
	id := check(14, end)
	now = time.Unix(end-1, 0)
	check(16, 0)
	late := check(15, end)
	call(t, s, "/supply/SpecialListReward", 15, 1, "id_list", fmt.Sprintf("[%d]", late))
	now = time.Unix(end, 0)
	call(t, s, "/supply/SpecialListReward", 14, 2001, "id_list", fmt.Sprintf("[%d]", id))
	check(14, 0)
}

func TestLoginEvent(t *testing.T) {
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

	if s.Store.ConfigureSupplyTiming("0s", "1h") == nil || s.Store.ConfigureSupplyTiming("2h", "-1s") == nil {
		t.Fatal("bad timing")
	}
	if err := s.Store.ConfigureSupplyTiming("1h", "10m"); err != nil || s.Store.supplyCleanup != 10*time.Minute {
		t.Fatal(err)
	}
	start := now.Unix() + 60
	end := start + 7200
	ms := now.UnixMilli()
	job := delivery{ID: "login", Scheduled: ms, Until: ms + 300000, Expires: ms + 300000, Payload: map[string]string{
		"message": "Thank you for testing!", "starts_at": fmt.Sprint(start), "ends_at": fmt.Sprint(end), "claim_seconds": "3600", "type": "world.supply.v1", "server_id": "4", "authority": "current", "audience": "login", "pvid": "0", "fuel": "45", "free_manda": "0"}}
	if err := i.installSupply(ctx, job); err != nil {
		t.Fatal(err)
	}
	check := func(uid int, login bool, deadline int64) int {
		t.Helper()
		path := "/supply/RefreshSpecialList"
		if login {
			path = "/lobby/Enter"
		}
		for _, raw := range call(t, s, path, uid, 1).(Object)["special"].([]any) {
			row := raw.(Object)
			if row["title"] == "Thank you for testing!" {
				if int64(row["expire_date"].(float64)) != deadline {
					t.Fatal(uid, row)
				}
				return int(row["id"].(float64))
			}
		}
		if deadline != 0 {
			t.Fatal("missing event", uid)
		}
		return 0
	}
	check(14, true, 0)
	now = time.Unix(start, 0)
	check(14, false, 0)
	check(14, true, start+3600)
	check(15, true, start+3600)
	q := ErasureWorker{store: s.Store, base: "https://queue.invalid/v1/account-delete-world-4/"}
	reset, err := q.Resetter("4")
	if err != nil {
		t.Fatal(err)
	}
	ms = now.UnixMilli()
	if err = reset.reset(ctx, delivery{ID: "reset", Scheduled: ms, Until: ms + 60000, Expires: ms + 300000, Payload: map[string]string{"type": "fixture.reset.v1", "server_id": "4", "pvid": "15"}}); err != nil {
		t.Fatal(err)
	}
	check(15, true, 0)
	now = now.Add(30 * time.Minute)
	check(14, true, start+3600)
	now = now.Add(30 * time.Minute)
	check(14, true, 0)
	now = time.Unix(end-1, 0)
	id := check(16, true, end-1+3600)
	now = time.Unix(end, 0)
	check(17, true, 0)
	check(16, false, end-1+3600)
	call(t, s, "/supply/SpecialListReward", 16, 1, "id_list", fmt.Sprintf("[%d]", id))
	check(16, true, 0)
}
