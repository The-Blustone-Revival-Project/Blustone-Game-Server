// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"testing"
)

func TestCardClientRegdate(t *testing.T) {
	t.Setenv("WORLD_SUPPRESS_QUICK_RANK_UP", "")
	const now int64 = 1800000000
	for rank := 1; rank <= 5; rank++ {
		card := Card{Rank: rank, Registered: now}
		old := Card{Rank: rank, Registered: now - 1}
		date := card.wire()["regdate"].(int64)
		if date != now-3601 || old.wire()["regdate"] != date-1 || card.wire()["regdate"] != date {
			t.Fatalf("rank %d has inconsistent client dates, got %d", rank, date)
		}
		data, err := json.Marshal(card)
		if err != nil {
			t.Fatal(err)
		}
		var saved Card
		if err := json.Unmarshal(data, &saved); err != nil || saved.Registered != now || saved.wire()["regdate"] != date {
			t.Fatalf("rank %d registration changed across reload, got %d, err %v", rank, saved.Registered, err)
		}
	}
	card := Card{Rank: 4, Registered: now}
	t.Setenv("WORLD_SUPPRESS_QUICK_RANK_UP", "0")
	if card.wire()["regdate"] != now {
		t.Fatal("suppression disabled but acquisition time changed")
	}
	t.Setenv("WORLD_SUPPRESS_QUICK_RANK_UP", "1")
	if card.wire()["regdate"] != now-3601 {
		t.Fatal("explicit suppression did not expire offer")
	}
	for _, stamp := range []int64{0, 1} {
		if (Card{Registered: stamp}).wire()["regdate"] != stamp {
			t.Fatal("changed placeholder date")
		}
	}
	t.Setenv("WORLD_SUPPRESS_QUICK_RANK_UP", "invalid")
	if new(Server).loadBalance() == nil {
		t.Fatal("accepted invalid Quick Rank Up setting")
	}
}
