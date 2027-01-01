// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestClubPrivacy(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := liveServer(t, ":memory:", &now, "")
	enroll(t, s, 42)
	enroll(t, s, 43)
	call(t, s, "/arena/FindRival", 42, 1)
	challenge(t, s, 42, 43, 0, 1)
	victory(t, s, 42, 43, "0", 1)
	for _, id := range []uint64{42, 43} {
		data, e := s.Store.exportPlayer(t.Context(), id)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(data["fight_club"])
		for _, key := range []string{"published_defense", "attacker_won", "final_rank"} {
			if !strings.Contains(string(b), key) {
				t.Fatal(key)
			}
		}
		raw := string(data["save"].(map[string]json.RawMessage)["Club"])
		for _, key := range []string{"rival", "recent", "Last", "Previous", "Active", "Practice"} {
			if strings.Contains(raw, "\""+key+"\"") {
				t.Fatal(key)
			}
		}
	}
	w := ErasureWorker{store: s.Store}
	for range 2 {
		if err := w.erase(t.Context(), map[string]string{"pvid": "42", "type": "player.erasure_requested.v1"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"fc_scores WHERE id=42", "fc_defenses WHERE id=42", "fc_battles WHERE attacker=42 OR defender=42"} {
		var n int
		if err := s.Store.db.QueryRow("SELECT count(*) FROM " + q).Scan(&n); err != nil || n != 0 {
			t.Fatal(q, n, err)
		}
	}
	if r, e := s.Store.apply(t.Context(), 42, func(*Player, int64) Reply { t.Fatal("recreated erased player"); return ok(nil) }); e != nil || r.Code == 1 {
		t.Fatal(r, e)
	}
}
