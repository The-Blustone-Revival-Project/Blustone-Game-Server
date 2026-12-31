// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
)

// Set once at startup before accepting requests. The lab keeps its emulator URLs.
var eventRoot = "http://10.0.2.2:18180/resources/events/v2/"
var defaultPhoto = "http://10.0.2.2:18180/profiles/default-v1.png"

func recruitmentArt(key string) string { return "recruit-" + key + "-v4" }

// Serve a fixed allowlist, never a caller-selected path into reference data.
func RegisterEvents(mux *http.ServeMux, log *slog.Logger, root string) {
	names := []string{"stars", "blitz", "supply"}
	for key := range banners {
		names = append(names, recruitmentArt(key))
	}
	for _, name := range names {
		mux.HandleFunc("GET /resources/events/v2/"+name+".png", func(w http.ResponseWriter, r *http.Request) {
			if log != nil {
				log.Info("event_image", "name", name)
			}
			w.Header().Set("Content-Type", "image/png")
			http.ServeFile(w, r, filepath.Join(root, name+".png"))
		})
	}
}
func (s *Server) events(p *Player, now int64) Reply {
	rows := []Object{}
	add := func(id int, name string, end int64) {
		rows = append(rows, Object{"id": id, "img_path": eventRoot + name + ".png", "img_width": 640, "img_height": 280,
			"target_link": "", "detail": 0, "timer": 0, "end_utc": end})
	}
	open, end := s.window(now)
	if p.Guild.Joined > 0 && open <= now && now < end {
		add(3, "blitz", end)
	}
	if p.Chests[2] == 0 {
		add(2, "stars", 0)
	}
	if !p.Supply.LoginClaimed || p.Supply.Day < p.Supply.rewardDay(now) {
		add(1, "supply", p.Supply.dayStart(p.Supply.rewardDay(now)+1))
	}
	// Archive art follows active notices. No countdown or purchase link.
	news := strings.TrimSuffix(eventRoot, "/events/v2/") + "/village/news/"
	for i, poster := range s.posters {
		rows = append(rows, Object{"id": 100 + i, "img_path": news + poster.File, "img_width": 612, "img_height": 560,
			"target_link": "", "detail": 0, "timer": 0, "end_utc": 0})
	}
	return ok(rows)
}
