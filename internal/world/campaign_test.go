// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTimedRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "campaign.db")
	s := server(t, db)
	const uid = 18
	const menu = "/shop/GetGachaEventRef2"
	const periods = "/gacha_period/GetInst"
	rows := func(path string) []any {
		data := call(t, s, path, uid, 1)
		if path == menu {
			return data.(Object)["event"].([]any)
		}
		return data.(Object)["period_inst"].([]any)
	}
	draw := func(path, id, alias, count, bonus string, code int) Object {
		return call(t, s, path, uid, code, "event_id", id, "ge_id", alias, "cnt", count, "bonus_level", bonus).(Object)
	}
	if len(rows(menu))+len(rows(periods)) != 0 {
		t.Fatal("fresh user offered campaign")
	}
	trainedParty(t, s, uid)
	for i := 6; i <= 8; i++ {
		winStage(t, s, uid, i)
	}
	if len(rows(menu)) != 7 {
		t.Fatal(rows(menu))
	}
	ack(t, s, uid, 34, 0, 1)
	offers := rows(menu)
	if len(offers) != 7 || len(rows(periods)) != 0 || len(call(t, s, menu, uid, 1).(Object)["period"].([]any)) != 0 {
		t.Fatal("unexpected test or period offer")
	}
	const regular = "/shop/GachaEvent"
	ids := []string{}
	for _, v := range offers {
		row := v.(Object)
		ids = append(ids, row["id"].(string))
		price := row["price_list"].([]any)[0].(Object)
		if price["cnt"] != 1.0 || price["price"] != 1.0 || row["is_contain_skin"] != 0.0 {
			t.Fatal(row)
		}
	}
	draw(regular, ids[0], ids[0], "1", "2", 2001)
	seedFreeManda(t, s, uid, 7)
	draw(regular, ids[0], ids[1], "1", "2", 2001)
	draw(regular, ids[0], ids[0], "11", "2", 2001)
	draw(regular, ids[0], ids[0], "1", "-1", 2001)
	for _, path := range []string{"/skin/Gacha", "/gacha_period/DrawGacha"} {
		draw(path, ids[0], ids[0], "1", "0", 2001)
	}
	gold := 0
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply { gold = p.Gold; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	logs := captureRecruitments(s)
	for i, id := range ids {
		result := draw(regular, id, id, "1", "2", 1)
		user := result["user"].(Object)
		gold += s.balance.slingshot.Great
		if user["gold"].(Object)["cur"] != float64(gold) || user["free_iap_qty"] != float64(6-i) || len(result["card_list"].([]any)) != 1 || len(result["skin_list"].([]any)) != 0 {
			t.Fatal(result)
		}
		draw(regular, id, id, "1", "2", 2001)
		if len(rows(menu)) != 6-i {
			t.Fatal("claims not independent", i)
		}
	}
	if events := logs(t); len(events) != 7 || events[0]["source"] != "event" {
		t.Fatal(events)
	}
	s.Store.Close()
	s = server(t, db)
	seedFreeManda(t, s, uid, 1)
	if len(rows(menu)) != 0 {
		t.Fatal("claims lost on restart")
	}
	draw(regular, ids[0], ids[0], "1", "0", 2001)
	end := int64(offers[0].(Object)["end_dtm"].(float64))
	s.Store.now = func() time.Time { return time.Unix(end, 0) }
	draw(regular, ids[0], ids[0], "1", "0", 2001)
	renewed := rows(menu)
	if len(renewed) != 7 {
		t.Fatal("daily reset", renewed)
	}
	newID := renewed[0].(Object)["id"].(string)
	draw(regular, newID, newID, "1", "0", 1)
	s.balance.recruitment.Active = []string{"summer", "christmas"}
	if left := rows(menu); len(left) != 1 || left[0].(Object)["title"] != "Summer" {
		t.Fatal("reordering reset claims", left)
	}
	s.balance.recruitment.Active = []string{}
	if len(rows(menu)) != 0 {
		t.Fatal("disabled banners advertised")
	}
}
