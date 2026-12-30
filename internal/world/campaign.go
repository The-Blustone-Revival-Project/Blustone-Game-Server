// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"strconv"
)

// Use the banner key, not its position, for both requests and daily claims.
// The old three test slots are unrelated and never consume these offers.
func (s *Server) campaign(p *Player, path string, f url.Values, now int64, draws *recruitmentBatch) Reply {
	list := path == "/shop/GetGachaEventRef2"
	instances := path == "/gacha_period/GetInst"
	rows, periods := []Object{}, []Object{}
	rules := s.balance.recruitment
	start := p.Supply.dayStart(p.Journal.Day)
	end := start + daySeconds
	for _, banner := range rules.Active {
		if len(p.Stars) < 8 || !p.done(2, 1) {
			break
		}
		// Reject stale requests from the former one-Manda menu.
		id := "banner_v2_" + strconv.FormatInt(p.Journal.Day, 10) + "_" + banner
		if instances || list {
			if len(p.Cards) >= 100 {
				break
			}
			if instances {
				used := 0
				if p.Journal.BannerDraws[banner] {
					used = 1
				}
				rows = append(rows, Object{"event_id": id, "cnt": used})
				continue
			}
			periods = append(periods, Object{"event_id": id, "binding_event_id": id, "is_skin_gacha": 0,
				"max_cnt_per_day": 1, "price": 0, "price_type": 8, "draw_cnt": 1, "begin_utc": start, "end_utc": end,
				"title": banners[banner].title, "desc": "One free single daily"})
			// The client loads native sprite names directly and appends .png only to URLs.
			resource := banners[banner].sprite
			if resource == "" {
				resource = eventRoot + "recruit-" + banner
			}
			// Type draws feature no individual hunters. Encode their targets as [].
			targets := []Object{}
			for _, ref := range rules.Banners[banner] {
				targets = append(targets, Object{"id": ref})
			}
			encoded, _ := json.Marshal(targets)
			rows = append(rows, Object{"id": id, "title": banners[banner].title, "desc": "One free single daily. Single 30 Manda, 10+1 for 300 Manda.", "option": "",
				"res_id": resource, "uri": "", "end_dtm": end, "is_contain_skin": 0,
				"target_char_id": string(encoded), "price_list": []Object{{"price_type": 8, "price": bannerSingle, "cnt": 1}, {"price_type": 8, "price": bannerBundle, "cnt": 11}}})
			continue
		}

		if f.Get("event_id") == id && f.Get("ge_id") == id {
			return s.drawBanner(p, path, f, now, draws, id, banner)
		}
	}
	if instances {
		return ok(Object{"period_inst": rows})
	}
	if list {
		p.ViewingBundleResults = false
		return ok(Object{"event": rows, "period": periods})
	}
	return reject("event closed or unknown")
}

const (
	bannerSingle = 30
	bannerBundle = 300
)

func (s *Server) drawBanner(p *Player, path string, f url.Values, now int64, draws *recruitmentBatch, id, banner string) Reply {
	count, valid := number(f, "cnt")
	if !valid || len(f["cnt"]) != 1 || len(f["event_id"]) != 1 || len(f["ge_id"]) != 1 {
		return reject("invalid banner request")
	}
	before, points := p.Free, p.Mileage
	cost := 0
	switch {
	case path == "/gacha_period/DrawGacha" && count == 1 && !p.Journal.BannerDraws[banner]:
		draws.source = "daily"
	case path == "/shop/GachaEvent" && count == 1:
		cost = bannerSingle
	case path == "/shop/GachaEvent" && count == 11:
		if p.ViewingBundleResults {
			return p.bannerResult(id, count, 0, before, points, []Object{})
		}
		cost = bannerBundle
	default:
		return reject("event draw unavailable")
	}
	if p.Battle != nil || p.Abyss.Active != nil || p.Free < cost || len(p.Cards)+count > 100 {
		return reject("event draw unavailable")
	}
	bonus := 0
	if f.Has("bonus_level") {
		bonus, valid = s.balance.slingshot.reward(f, p.Gold)
		if !valid {
			return reject("invalid slingshot reward")
		}
	}
	if cost > 0 {
		draws.source, draws.cost = "event", cost
	}
	cards := s.drawHunters(p, draws, now, count, 0, banner)
	if cards == nil {
		return reject("no eligible banner recruit")
	}
	if cost == 0 {
		if p.Journal.BannerDraws == nil {
			p.Journal.BannerDraws = map[string]bool{}
		}
		p.Journal.BannerDraws[banner] = true
	} else {
		p.Free -= cost
		p.Mileage += cost / 3
		p.Gold += bonus
	}
	if count == 11 {
		p.ViewingBundleResults = true
	}
	return p.bannerResult(id, count, cost, before, points, cards)
}

func (p *Player) bannerResult(id string, count, cost, before, points int, cards []Object) Reply {
	return ok(Object{"cnt": count, "cost": cost, "granted": len(cards), "event_id": id, "left_count": 0,
		"user":  Object{"iap_qty": 0, "free_iap_qty": p.Free, "iap": p.manda(before), "gold": Object{"cur": p.Gold}},
		"point": pair(points, p.Mileage), "consumed_inst_list": []Object{},
		"item": []Object{}, "card_list": cards, "skin_list": []Object{},
		"daily_quest": p.dailyRows(), "achievement": p.goals()})
}
