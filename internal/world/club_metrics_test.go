// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/http"
	"testing"
	"time"
)

func TestRankingWindow(t *testing.T) {
	var m rankingCounters
	m.observe(false, "", 60*time.Millisecond)
	m.observe(false, "", 2*time.Millisecond)
	for _, cause := range []string{"timeout", "unavailable", "http", "conflict", "invalid", "cooldown"} {
		m.observe(false, cause, rankDeadline)
	}
	m.observe(true, "conflict", time.Millisecond)
	m.observe(true, "", time.Millisecond)
	v := m.take()
	if v.Hits != 2 || v.Fallbacks != 6 || v.Updates != 2 || v.MissedUpdates != 1 || v.NearDeadline != 1 || v.MaxReadMS != 80 || v.Timeout != 1 || v.Unavailable != 1 || v.Conflict != 1 || v.Cooldown != 1 || v.Invalid != 1 || v.OtherHTTP != 1 {
		t.Fatal(v)
	}
	if next := m.take(); next != (rankingWindow{Schema: "blustone_ranking.v1"}) {
		t.Fatal(next)
	}
}

type stalledRankingTransport struct{}

func (stalledRankingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestRankingDeadlineAndCooldown(t *testing.T) {
	var m rankingCounters
	index := &clubIndex{metrics: &m, http: &http.Client{Transport: stalledRankingTransport{}}}
	// Isolate the lookup from asynchronous snapshot recovery.
	index.rebuilding.Store(true)
	for _, q := range []indexRequest{{ID: 9}, {Limit: 10}, {Change: &scoreEntry{ID: 9}}, {Version: "probe"}} {
		if _, ok := index.query(q); ok {
			t.Fatal("unexpected ranking result")
		}
	}
	v := m.take()
	if v.Timeout != 1 || v.Cooldown != 1 || v.Fallbacks != 2 || v.MissedUpdates != 1 || v.MaxReadMS < rankDeadline.Milliseconds() {
		t.Fatal(v)
	}
}

func TestRankingSQLOnly(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := liveServer(t, ":memory:", &now, "")
	enroll(t, s, 53)
	call(t, s, "/arena/GetMyRank", 53, 1)
	v := s.Store.competition.metrics.take()
	if v.DirectSQL == 0 || v.Fallbacks != 0 || v.MissedUpdates != 0 {
		t.Fatal(v)
	}
}
