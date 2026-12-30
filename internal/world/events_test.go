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
