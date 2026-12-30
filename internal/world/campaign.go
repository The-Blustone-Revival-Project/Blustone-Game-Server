// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"strconv"
)

// Use the banner key, not its position, for both requests and daily claims.
// The old three test slots are unrelated and never consume these offers.
func (s *Server) campaign(p *Player, path string, f url.Values, now int64, draws *recruitmentBatch) Reply {
	if path == "/gacha_period/GetInst" {
		return ok(Object{"period_inst": []Object{}})
	}
	list := path == "/shop/GetGachaEventRef2"
	rows := []Object{}
	rules := s.balance.recruitment
	end := p.Supply.dayStart(p.Journal.Day) + daySeconds
	const cost = 1
	for _, banner := range rules.Active {
		if len(p.Stars) < 8 || !p.done(2, 1) || len(p.Cards) >= 100 || p.Journal.BannerDraws[banner] {
			continue
		}
		id := "local_" + strconv.FormatInt(p.Journal.Day, 10) + "_" + banner
		if list {
			// The client parses targets as a JSON string and appends .png to res_id.
			targets := []Object{}
			for _, ref := range rules.Banners[banner] {
				targets = append(targets, Object{"id": ref})
			}
			encoded, _ := json.Marshal(targets)
			rows = append(rows, Object{"id": id, "title": bannerTitles[banner], "desc": "One draw per day", "option": "",
				"res_id": eventRoot + "recruit-" + banner, "uri": "", "end_dtm": end, "is_contain_skin": 0,
				"target_char_id": string(encoded), "price_list": []Object{{"price_type": 8, "price": cost, "cnt": 1}}})
			continue
		}
		if path != "/shop/GachaEvent" || f.Get("event_id") != id || f.Get("ge_id") != id {
			continue
		}
		bonus, valid := s.balance.slingshot.reward(f, p.Gold)
		if !valid || f.Get("cnt") != "1" || p.Battle != nil || p.Abyss.Active != nil || p.Free < cost {
			return reject("event draw unavailable")
		}
		rank := recruitRank(rand.IntN(100), false)
		pool := rules.pool(s, p.Book, rank, banner)
		if len(pool) == 0 {
			return reject("no eligible banner recruit")
		}
		ref := pool[rand.IntN(len(pool))]
		before := p.Free
		p.Free -= cost
		p.Gold += bonus
		if p.Journal.BannerDraws == nil {
			p.Journal.BannerDraws = map[string]bool{}
		}
		p.Journal.BannerDraws[banner] = true
		duplicate := 0
		if p.Book[ref] > 0 {
			duplicate = 1
		}
		draws.source, draws.cost = "event", cost
		key := draws.issue(p, ref, rank, now)
		card := p.card(key).wire()
		card["index_id"], card["is_duplicate"], card["is_skin"] = 0, duplicate, 0
		card["reward"] = Object{"ref_id": ref, "qty": 1}
		return ok(Object{"cnt": 1, "cost": cost, "granted": 1, "event_id": id, "left_count": 0,
			"user":  Object{"iap_qty": 0, "free_iap_qty": p.Free, "iap": p.manda(before), "gold": Object{"cur": p.Gold}},
			"point": pair(p.Mileage, p.Mileage), "consumed_inst_list": []Object{},
			"item": []Object{}, "card_list": []Object{card}, "skin_list": []Object{},
			"daily_quest": p.dailyRows(), "achievement": p.goals()})
	}
	if list {
		p.ViewingBundleResults = false
		return ok(Object{"event": rows, "period": []Object{}})
	}
	return reject("event closed or unknown")
}
