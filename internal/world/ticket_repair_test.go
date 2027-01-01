// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestRepairMandaTickets(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s, err := Open(":memory:", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seed := func(id uint32, n, paid int) {
		p := fresh(id, now.Unix())
		p.ensureNamespace()
		p.Free = 123
		p.Market.Lots = map[string]lot{"local_market_manda/914": {Sequence: paid}}
		p.issue("914", 4, 0, now.Unix()-1)
		p.grantStack("GC2", 3)
		if n > 0 {
			p.grantStack("914", n)
			p.Items[1].Lock = 1
		}
		p.grantStack("local_metron_fragment", 90)
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw[:len(raw)-1], []byte(`,"future":{"keep":true}}`)...)
		if _, err = s.db.Exec("INSERT OR REPLACE INTO players VALUES(?,?)", id, raw); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id uint32) []byte {
		var raw []byte
		if err := s.db.QueryRow("SELECT state FROM players WHERE pvid=?", id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	repair := func(n int) (int, int, error) { return RepairMandaTickets(t.Context(), s.db, n, now) }
	seed(1, 2, 3)
	seed(2, 0, 1)
	seed(3, 1, 0)
	before, unaffected := read(1), read(2)
	if _, _, err := repair(3); err == nil || !bytes.Equal(read(1), before) {
		t.Fatal("unverified stack must roll back all saves")
	}
	seed(3, 1, 1)
	if p, n, err := repair(-1); err != nil || p != 2 || n != 3 || !bytes.Equal(read(1), before) {
		t.Fatal("preview", p, n, err)
	}
	if _, _, err := repair(2); err == nil || !bytes.Equal(read(1), before) {
		t.Fatal("count mismatch did not roll back")
	}
	if p, n, err := repair(3); err != nil || p != 2 || n != 3 {
		t.Fatal("apply", p, n, err)
	}
	after := read(1)
	var p Player
	if json.Unmarshal(after, &p) != nil || !p.valid(1) || len(p.Cards) != 5 || len(p.Items) != 2 || p.Items[0].Ref != "GC2" || p.Items[1].Qty != 90 || p.Free != 123 || p.Market.Lots["local_market_manda/914"].Sequence != 3 || !bytes.Contains(after, []byte(`"future":{"keep":true}`)) {
		t.Fatal("unexpected save changes")
	}
	for _, c := range p.Cards[3:] {
		if c.Ref != "914" || c.Rank != 4 || c.Lock != 1 {
			t.Fatal(c)
		}
	}
	if _, n, err := repair(0); err != nil || n != 0 || !bytes.Equal(read(1), after) || !bytes.Equal(read(2), unaffected) {
		t.Fatal("repeat or unrelated write", err)
	}
}
