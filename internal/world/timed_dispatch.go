// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
)

// Capture the complete terms when spending fuel. Existing jobs must still
// settle at their quoted rates if a reference export changes mid-flight.
func (s *Server) ordinaryDispatch(p *Player, f url.Values, now int64, instant bool) Reply {
	n, valid := number(f, "cnt")
	stage := f.Get("stage_id")
	if !valid || n < 1 || n > s.balance.dispatch.MaxRuns || len(p.Stars) < 5 || p.Stars[stage] != 3 ||
		f.Get("deck_type") != "2" || !p.formation(p.Preset) ||
		p.Battle != nil || p.Search.Active != nil || p.Abyss.Active != nil || p.Club.Active != 0 {
		return reject("dispatch unavailable")
	}
	if instant && (f.Has("is_tuto") || p.AutoPassUntil <= now) || !instant && f.Get("is_tuto") != "0" {
		return reject("invalid dispatch mode")
	}
	reply := func() Object {
		out := p.Dispatch.view(now)
		out["user"] = Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap")}
		return out
	}
	if p.dispatchActive() {
		j := p.Dispatch
		if instant || j.Count != n || j.Stage != stage || j.Deck != p.Preset {
			return reject("dispatch in progress")
		}
		return ok(reply())
	}
	i := slices.IndexFunc(s.stages[:stageCount], func(r Stage) bool { return r.ID == stage })
	if i < 0 || s.stages[i].Cost < 1 || n > p.AP/s.stages[i].Cost {
		return reject("insufficient fuel")
	}
	terms := s.stages[i]
	terms.Gold = min(terms.Gold, 155)
	id := p.Attempt + 1
	if p.Dispatch != nil {
		id = max(id, p.Dispatch.ID+1)
	}
	p.AP -= n * terms.Cost
	seconds := s.balance.guild(p).Dispatch.cost(runSeconds)
	p.Dispatch = &Dispatch{ID: id, Stage: stage, Deck: p.Preset, Started: now, Ends: now + int64(n*seconds), Count: n, Terms: terms, RunsPerManda: s.balance.dispatch.RunsPerManda}
	for range n {
		p.Dispatch.Drops = append(p.Dispatch.Drops, dispatchLoot(terms.Items, rand.IntN))
	}
	if !instant {
		return ok(reply())
	}
	p.Dispatch.Finished = now
	start := reply()
	skip := p.finishView(now)
	end := p.settleDispatch(n)
	if end.Code != 1 {
		return end
	}
	return ok(Object{"entrust": Object{"data": start}, "skip": Object{"data": skip}, "end": Object{"data": end.Data}})
}

// Cancellation and Quick Finish must agree on which runs are unfinished.
func (j *Dispatch) unfinished(now int64) int {
	if j.Finished != 0 || now >= j.Ends {
		return 0
	}
	completed := max(int64(0), now-j.Started) / int64(j.seconds())
	return max(0, j.Count-int(completed))
}

func (j *Dispatch) runsPerManda() int {
	if j.RunsPerManda == 0 {
		return 8
	} // jobs saved before pricing was configurable
	return j.RunsPerManda
}

func (j *Dispatch) quote(now int64) int {
	n := j.runsPerManda()
	return (j.unfinished(now) + n - 1) / n
}

// The stock client floors seconds left / rate and adds one. On an
// exact boundary, increase the divisor by one second to avoid an extra
// Manda in the refreshed preview. Never shift actual job timestamps.
func (j *Dispatch) previewRate(now int64) int {
	if j.unfinished(now) == 0 {
		return 0
	}
	rate := j.seconds() * j.runsPerManda()
	if (j.Ends-now)%int64(rate) == 0 {
		rate++
	}
	return rate
}

// Derive the per-run duration from saved terms, including pre-discount jobs.
func (j *Dispatch) seconds() int {
	if j.Count > 0 && j.Ends > j.Started {
		return max(1, int((j.Ends-j.Started)/int64(j.Count)))
	}
	return runSeconds
}
func (j *Dispatch) timedView(now int64) Object {
	seconds := j.seconds()
	list := make([]Object, 0, j.Count)
	for i := 0; i < j.Count; i++ {
		start := j.Started + int64(i*seconds)
		end := start + int64(seconds)
		if j.Finished != 0 {
			start, end = min(start, j.Finished), min(end, j.Finished)
		} else if start > now {
			start, end = 0, 0
		}
		list = append(list, Object{"serial": i, "gold": j.Terms.Gold, "user_exp": j.Terms.Team, "card_exp": j.Terms.Hunter, "item": "[]", "begin_utc": start, "end_utc": end})
	}
	return Object{"entrust_id": j.ID, "stage_id": j.Stage, "cnt": j.Count, "complete_second": seconds, "skip_price": j.quote(now), "entrust_second_per_cost": j.previewRate(now), "list": list}
}
func (p *Player) finishView(now int64) Object {
	out := p.Dispatch.view(now)
	out["user"] = Object{"iap_qty": 0, "free_iap_qty": p.Free}
	return out
}

func (p *Player) timedAction(path string, f url.Values, now int64) Reply {
	j := p.Dispatch
	if now < j.Started {
		return reject("clock precedes dispatch")
	}
	switch path {
	case "/mission/RefreshEntrust":
		return ok(j.view(now))
	case "/mission/SkipEntrust":
		fee, okFee := number(f, "use_iap_qty")
		pass := f.Get("is_iap_pass")
		if !okFee || f.Get("serial") != "-1" || f.Get("is_tuto") != "0" || (pass != "0" && pass != "1") {
			return reject("invalid finish request")
		}
		if j.Finished != 0 {
			if j.Fee == fee && (pass == "1") == (fee == 0) {
				return ok(p.finishView(now))
			}
			return reject("dispatch finished")
		}
		if now >= j.Ends {
			return reject("collect finished dispatch")
		}
		if pass == "1" {
			if p.AutoPassUntil <= now || fee != 0 {
				return reject("pass unavailable")
			}
		} else if fee != j.quote(now) || p.Free < fee {
			return reject("invalid finish price")
		}
		p.Free -= fee
		j.Finished, j.Fee = now, fee
		return ok(p.finishView(now))
	case "/mission/EndEntrust":
		// EndEntrust carries only a job ID. Before the deadline it cancels
		// the remainder. Use the saved schedule, never client-reported progress.
		return p.settleDispatch(j.Count - j.unfinished(now))
	}
	return reject("unknown dispatch action")
}
func (p *Player) settleDispatch(completed int) Reply {
	j := p.Dispatch
	// Fuel was reserved up front. Refund every unfinished run, including
	// the one in progress. Only complete runs earn gold and experience.
	refund := (j.Count - completed) * j.Terms.Cost
	if p.Gold > 2147483647-j.Terms.Gold*completed {
		return reject("wallet capacity")
	}
	user := p.rewardUser(j.Terms.Gold*completed, j.Terms.Team*completed, refund)
	xp := user["exp"].(Object)
	xp["ap"] = Object{"cur": p.AP, "ap_charge_time": p.chargeTime("ap")}
	cards := []Object{}
	for _, id := range j.Deck {
		if id == 0 {
			continue
		}
		c := p.card(id)
		if c == nil {
			return reject("dispatch member unavailable")
		}
		before := c.XP
		c.XP = max(before, min(2900, before+completed*j.Terms.Hunter))
		cards = append(cards, Object{"inst_id": id, "prev": before, "cur": c.XP})
	}
	totals := map[string]int{}
	for _, run := range j.Drops[:min(completed, len(j.Drops))] {
		for _, ref := range run {
			totals[ref]++
		}
	}
	items := []Object{}
	for _, ref := range slices.Sorted(maps.Keys(totals)) {
		items = append(items, p.grantStack(ref, totals[ref]))
	}
	receipt, err := json.Marshal(Object{"user": nil, "result": Object{"gold": user["gold"], "user_exp": xp, "card_exp": cards, "item": items}})
	if err != nil {
		return Reply{14, nil}
	}
	j.Receipt = receipt
	p.countEvent("dispatches", completed)
	p.advanceDaily("areas", completed)
	return p.goalReceipt(j.Receipt)
}

// Independent provisional rates per completed run. Store the rolls privately
// until settlement so a cancelled run neither pays nor reveals its drops.
func dispatchLoot(pool []string, roll func(int) int) []string {
	out := []string{}
	add := func(id string, perThousand int) {
		if roll(1000) < perThousand {
			out = append(out, id)
		}
	}
	for _, ref := range pool {
		if !strings.HasPrefix(ref, "local_skill_") {
			continue
		}
		switch {
		case strings.HasSuffix(ref, "_low"):
			add(ref, 500)
		case strings.HasSuffix(ref, "_mid"):
			add(ref, 750)
		case strings.HasSuffix(ref, "_high"):
			add(ref, 60)
		}
	}
	add("local_metron_fragment", 720)
	add("STP1", 440)
	add("AIRSHIP_TICKET", 280)
	add("local_rupee_coupon", 10)
	return out
}
