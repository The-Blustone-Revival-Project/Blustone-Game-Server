// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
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

type fightBanner struct {
	link, image string
	start, end  int64
}

func (s *Server) ConfigureFightEvent(origin, image, start, end string) error {
	if origin == "" && image == "" && start == "" && end == "" {
		return nil
	}
	u, e := url.Parse(origin)
	img, ie := url.Parse(image)
	a, ae := time.Parse(time.RFC3339, start)
	b, be := time.Parse(time.RFC3339, end)
	if e != nil || u.Hostname() == "" || origin != "https://"+u.Host || ie != nil || img.Scheme != "https" || img.Hostname() == "" || img.User != nil || ae != nil || be != nil || b.Unix() <= a.Unix() {
		return errors.New("invalid fight event settings")
	}
	s.fightEvent = &fightBanner{origin + "/web/fight-club?web_token=%s", image, a.Unix(), b.Unix()}
	return nil
}
func (s *Server) events(p *Player, now int64) Reply {
	rows := []Object{}
	add := func(id int, name string, end int64) {
		rows = append(rows, Object{"id": id, "img_path": eventRoot + name + ".png", "img_width": 640, "img_height": 280,
			"target_link": "", "detail": 0, "timer": 0, "end_utc": end})
	}
	if f := s.fightEvent; f != nil && now >= f.start && now < f.end {
		rows = append(rows, Object{"id": 4, "img_path": f.image, "img_width": 640, "img_height": 280, "target_link": f.link, "detail": 0, "timer": 0, "end_utc": f.end})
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
