// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestEpisodeRewards(t *testing.T) {
	db := filepath.Join(t.TempDir(), "chapter.db")
	s := server(t, db)
	read := func(id string, code int) { call(t, s, "/episode/Read", 14, code, "id", id) }
	claim := func(id string, code int) Object { return call(t, s, "/episode/Reward", 14, code, "id", id).(Object) }
	read("E01_S01", 2001)
	opening(t, s, 14)
	for i := 1; i <= 13; i++ {
		winStage(t, s, 14, i)
	}
	read("E01_S02", 2001)
	claim("unknown", 2001)
	if len(s.episodes.IDs) != 147 || len(s.episodes.Chapters) != 18 {
		t.Fatal("S01 catalog")
	}
	for _, chapter := range s.episodes.Chapters {
		for _, id := range chapter.Stories {
			read("r_"+id, 1)
		}
		claim(chapter.ID, 2001)
		for _, id := range chapter.Stories {
			read(id, 1)
		}
		out := claim(chapter.ID, 1)
		switch chapter.ID {
		case "E02", "E18":
			if out["user"] != nil || len(out["item"].([]any)) != 0 {
				t.Fatal("episode receipt must skip wallet and inventory sync", out)
			}
		default:
			rows := out["item"].([]any)
			if len(rows) != len(chapter.Items) {
				t.Fatal(out)
			}
			for j, want := range chapter.Items {
				row := rows[j].(Object)
				if row["ref_id"] != want.Ref || row["added"] != float64(want.Qty) || row["inst_id"] == nil {
					t.Fatal(row)
				}
			}
		}
		claim(chapter.ID, 2001)
	}
	s.Store.Close()
	s = server(t, db)
	claim("E01", 2001)
	claim("E18", 2001)
	list := func() []any {
		return call(t, s, "/supply/RefreshSpecialList", 14, 1).(Object)["special"].([]any)
	}
	var ids []int
	for _, entry := range list() {
		row := entry.(Object)
		var gold, free float64
		switch row["title"] {
		case "Episode 02 Reward":
			free = 30
		case "Episode 18 Reward":
			gold = 100000
		default:
			continue
		}
		if row["gold"] != gold || row["free_iap"] != free || row["expire_date"] != float64(0) {
			t.Fatal(row)
		}
		ids = append(ids, int(row["id"].(float64)))
	}
	if len(ids) != 2 {
		t.Fatal(list())
	}
	collect := func(a, b, code int) Object {
		return call(t, s, "/supply/SpecialListReward", 14, code, "id_list", fmt.Sprintf("[%d,%d]", a, b)).(Object)
	}
	collect(ids[0], ids[0], 2001)
	user := collect(ids[0], ids[1], 1)["user"].(Object)
	for key, qty := range map[string]float64{"gold": 100000, "free_iap": 30} {
		pair := user[key].(Object)
		if pair["cur"].(float64)-pair["prev"].(float64) != qty {
			t.Fatal(user)
		}
	}
	s.Store.Close()
	s = server(t, db)
	collect(ids[0], ids[1], 2001)
	claim("E02", 2001)
	claim("E18", 2001)
	for id, want := range map[int]int{14: 18, 15: 0} {
		log := call(t, s, "/episode/GetLog", id, 1).(Object)
		if len(log["reward_log"].([]any)) != want {
			t.Fatal("reward history")
		}
	}
}

func TestEpisodeCurrencyCollectedWithWelcome(t *testing.T) {
	s := server(t, ":memory:")
	p := Player{Gold: 123456, Free: 250, NextID: 2, Supply: Calendar{ParcelID: 1, Expires: 200}}
	for _, chapter := range s.episodes.Chapters {
		if chapter.ID == "E18" {
			p.Episodes = append(p.Episodes, chapter.Stories...)
		}
	}
	if r := s.episodes.update(&p, "/episode/Reward", "E18"); r.Code != 1 || p.Gold != 123456 || p.Free != 250 || len(p.Items) != 0 || len(p.Supply.EpisodeParcels) != 1 {
		t.Fatal("must reserve exactly one parcel without immediate credit", r)
	}
	id := p.Supply.EpisodeParcels[0].ID
	if r := p.claimInbox([]int{id, 1}, 100); r.Code != 1 || p.Gold != 223706 || p.Free != 250 || len(p.Supply.EpisodeParcels) != 0 {
		t.Fatal("collect all must add both amounts", r)
	}
}
