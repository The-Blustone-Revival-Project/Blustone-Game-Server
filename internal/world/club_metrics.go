// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Only fixed aggregate counters leave the process. Never log request bodies,
// player identifiers, queue keys or ranking generations.
type rankingWindow struct {
	Schema          string `json:"schema"`
	Enabled         int64
	Hits            int64
	Fallbacks       int64
	DirectSQL       int64
	Conflict        int64
	Timeout         int64
	Unavailable     int64
	Cooldown        int64
	Invalid         int64
	OtherHTTP       int64
	Updates         int64
	MissedUpdates   int64
	NearDeadline    int64
	MaxReadMS       int64
	MaxUpdateMS     int64
	MaxSQLMS        int64
	Restored        int64
	Superseded      int64
	RestoreFailures int64
	Rebuilding      int64
	MaxRestoreMS    int64
}
type rankingCounters struct {
	sync.Mutex
	window rankingWindow
}

func (m *rankingCounters) take() rankingWindow {
	m.Lock()
	v := m.window
	m.window = rankingWindow{}
	m.Unlock()
	v.Schema = "blustone_ranking.v1"
	return v
}

const rankDeadline = 80 * time.Millisecond

func (m *rankingCounters) observe(change bool, cause string, elapsed time.Duration) {
	m.Lock()
	defer m.Unlock()
	w := &m.window
	ms := elapsed.Milliseconds()
	if change {
		w.Updates++
		if cause != "" {
			w.MissedUpdates++
		}
		w.MaxUpdateMS = max(w.MaxUpdateMS, ms)
		return
	}
	w.MaxReadMS = max(w.MaxReadMS, ms)
	if cause == "" {
		w.Hits++
		if elapsed >= rankDeadline*3/4 {
			w.NearDeadline++
		}
		return
	}
	w.Fallbacks++
	switch cause {
	case "conflict":
		w.Conflict++
	case "timeout":
		w.Timeout++
	case "unavailable":
		w.Unavailable++
	case "cooldown":
		w.Cooldown++
	case "invalid":
		w.Invalid++
	default:
		w.OtherHTTP++
	}
}

func (a *contest) recordSQL(start time.Time) {
	m := &a.metrics
	m.Lock()
	defer m.Unlock()
	if a.index == nil {
		m.window.DirectSQL++
	}
	m.window.MaxSQLMS = max(m.window.MaxSQLMS, time.Since(start).Milliseconds())
}

// Run once per integrated world, outside the request and database paths.
func (s *Store) ReportRanking() {
	c := s.competition
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	enc := json.NewEncoder(os.Stdout)
	for range ticker.C {
		v := c.metrics.take()
		if c.index != nil {
			v.Enabled = 1
			if c.index.rebuilding.Load() {
				v.Rebuilding = 1
			}
		}
		_ = enc.Encode(v)
	}
}
