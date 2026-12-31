// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"strconv"
)

const apInterval = 360

type inviteRules struct {
	Cap     int   `json:"invite_regeneration_cap"`
	Seconds int64 `json:"seconds_per_invite"`
}

// Standalone stores without a loaded world use the same rules as Test.
func (r inviteRules) withDefaults() inviteRules {
	if r.Cap == 0 {
		return inviteRules{Cap: 6, Seconds: 4 * 3600}
	}
	return r
}

// Anchors record the beginning of the incomplete charging interval. Unspent
// time at or above the cap cannot be banked for a subsequent battle.
func (p *Player) advanceEnergy(now int64) {
	p.clock = now
	accrue := func(amount *int, capacity int, anchor *int64, interval int64) {
		if *amount >= capacity {
			*anchor = 0
			return
		}
		if *anchor == 0 {
			*anchor = now
			return
		}
		if now <= *anchor {
			return
		}
		ticks := (now - *anchor) / interval
		if ticks >= int64(capacity-*amount) {
			*amount = capacity
			*anchor = 0
			return
		}
		*amount += int(ticks)
		*anchor += ticks * interval
	}
	accrue(&p.AP, p.MaxAP, &p.APAnchor, apInterval)
	r := p.invites.withDefaults()
	accrue(&p.BP, r.Cap, &p.BPAnchor, r.Seconds)
}

// The client adds (now + interval - chargeTime) / interval to the balance.
// Send the next tick. Sending the stored interval start invents one unit.
func (p *Player) chargeTime(resource string) int64 {
	amount, capacity, anchor, interval := p.AP, p.MaxAP, p.APAnchor, int64(apInterval)
	if resource == "bp" {
		r := p.invites.withDefaults()
		amount, capacity, anchor, interval = p.BP, r.Cap, p.BPAnchor, r.Seconds
	}
	if amount >= capacity {
		return 0
	}
	if anchor == 0 {
		anchor = p.clock
	}
	return anchor + interval
}

// CSRPlayData::ParseNotiEvent reads four one-byte flags. The defense cursor
// belongs to the requesting client. Polling must not consume its matches.
func (p *Player) villageNotices(f url.Values, now int64) Reply {
	var after, latest int64
	if f.Has("defense_endtime") {
		n, err := strconv.ParseInt(f.Get("defense_endtime"), 10, 64)
		if err != nil || n < 0 {
			return reject("invalid defense cursor")
		}
		after = n
	}
	if a := p.contest; a != nil {
		if err := a.tx.QueryRow("SELECT coalesce(max(finished),0) FROM fc_battles WHERE season=? AND defender=?", a.season, p.PVID).Scan(&latest); err != nil {
			return a.fail(err)
		}
	}
	for _, entry := range p.Club.defenseList() {
		record, _ := entry["defense"].(Object)
		switch v := record["complete_datetime"].(type) {
		case int64:
			latest = max(latest, v)
		case float64:
			latest = max(latest, int64(v))
		}
	}
	flag := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	ready := p.dispatchActive() && (p.Dispatch.Finished > 0 || p.Dispatch.Ends <= now)
	return ok(Object{"find": flag(p.Search.Retry != "" && p.Search.Day == p.Supply.rewardDay(now)),
		"complete": flag(ready), "defense_records": flag(latest > after), "defense_endtime": latest,
		"supply_special": flag(len(p.Supply.specials(now)) > 0), "notice": []Object{}, "popup": []Object{}})
}
