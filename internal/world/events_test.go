// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/content"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventCalendar(t *testing.T) {
	s := server(t, ":memory:")
	open, end := s.window(1800000000)
	clock := open
	s.Store.now = func() time.Time { return time.Unix(clock, 0) }
	mux := http.NewServeMux()
	RegisterEvents(mux, nil, "../../.local/reference")
	content.RegisterVillage(mux, nil, "../../.local/reference")
	list := func(expected int) {
		t.Helper()
		rows := call(t, s, "/lobby/GetFrontbanner", 51, 1).([]any)
		if len(rows) != expected+len(s.posters) {
			t.Fatalf("%d notices wanted %d", len(rows), expected)
		}
		for i, v := range rows {
			row := v.(Object)
			url := row["img_path"].(string)
			if i >= expected {
				if url != strings.TrimSuffix(eventRoot, "/events/v2/")+"/village/news/"+s.posters[i-expected].File || row["timer"] != 0.0 || row["target_link"] != "" {
					t.Fatal(row)
				}
			} else if !strings.HasPrefix(url, eventRoot) {
				t.Fatal("wrong origin")
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
			c, _, err := image.DecodeConfig(w.Body)
			if err != nil || w.Code != 200 || float64(c.Width) != row["img_width"] || float64(c.Height) != row["img_height"] {
				t.Fatal("missing banner", err)
			}
		}
	}
	if len(s.posters) != 8 {
		t.Fatal("missing seasonal artwork")
	}
	list(2)
	opening(t, s, 51)
	call(t, s, "/guild/Apply", 51, 1, "guild_id", "11")
	list(3)
	call(t, s, "/supply/LoginBonusReward", 51, 1, "target_cnt", "1")
	list(2)
	// Unlocking the Boutique must not revive the retired Tyltyl notice.
	ack(t, s, 51, 34, 0, 1)
	list(2)
	clock = end
	list(2)
	for _, name := range []string{"GetCard.json", "outfits.png"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", eventRoot+name, nil))
		if w.Code != 404 {
			t.Fatal("unexpected event resource", name)
		}
	}
}

func TestVillageWebEvent(t *testing.T) {
	s := server(t, ":memory:")
	const origin = "https://accounts.example"
	const icon = "https://assets.example/fc-icon.png"
	const start int64 = 1800000000
	clock := start - 1
	s.Store.now = func() time.Time { return time.Unix(clock, 0) }
	a, b := time.Unix(start, 0).UTC().Format(time.RFC3339), time.Unix(start+60, 0).UTC().Format(time.RFC3339)
	enter := func() []any {
		return call(t, s, "/lobby/Enter", 51, 1).(Object)["web_event"].([]any)
	}
	if len(enter()) != 0 {
		t.Fatal("unexpected default badge")
	}
	for _, bad := range []string{"", "http://assets.example/icon.png", "https://user@assets.example/icon.png"} {
		if s.ConfigureFightEvent(origin, "", bad, a, b) == nil {
			t.Fatal("accepted invalid icon-only configuration")
		}
	}
	if err := s.ConfigureFightEvent(origin, "", icon, a, b); err != nil {
		t.Fatal(err)
	}
	if len(enter()) != 0 {
		t.Fatal("early badge")
	}
	clock = start
	rows := enter()
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	v := rows[0].(Object)
	if len(v) != 5 || v["order"] != float64(1) || v["begin_utc"] != float64(start-1) || v["end_utc"] != float64(start+60) || v["icon_url"] != icon || v["target_url"] != origin+"/web/fight-club?web_token=%s" {
		t.Fatal(v)
	}
	for _, row := range call(t, s, "/lobby/GetFrontbanner", 51, 1).([]any) {
		if row.(Object)["target_link"] != "" {
			t.Fatal("icon-only event added banner")
		}
	}
	clock = start + 60
	if len(enter()) != 0 {
		t.Fatal("expired badge")
	}
}

func TestFightEventWindow(t *testing.T) {
	s := server(t, ":memory:")
	for _, ref := range []string{"GC2", "GC7", "GC8", "local_metron_crystal", "RP1"} {
		if s.Store.supplyItems[ref] == "" {
			t.Fatal("event reward unavailable", ref)
		}
	}
	clock := int64(1800000000)
	s.Store.now = func() time.Time { return time.Unix(clock, 0) }
	a := s.Store.now().Format(time.RFC3339)
	b := s.Store.now().Add(time.Hour).Format(time.RFC3339)
	if err := s.ConfigureFightEvent("https://accounts.example", "https://assets.example/fc.png", "", a, b); err != nil {
		t.Fatal(err)
	}
	rows := call(t, s, "/lobby/GetFrontbanner", 51, 1).([]any)
	if rows[0].(Object)["target_link"] != "https://accounts.example/web/fight-club?web_token=%s" {
		t.Fatal(rows[0])
	}
	clock += 3600
	for _, r := range call(t, s, "/lobby/GetFrontbanner", 51, 1).([]any) {
		if r.(Object)["target_link"] != "" {
			t.Fatal("expired event visible")
		}
	}
}
