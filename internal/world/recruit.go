// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"slices"
)

const hunterCapacity = 100

// The stock roster excludes resource cards (trainers).
func (p *Player) hunterCount() int {
	count := 0
	for _, c := range p.Cards {
		if !isTrainer(c.Ref) {
			count++
		}
	}
	return count
}

func (p *Player) hunterSlotsLeft() int { return max(0, hunterCapacity-p.hunterCount()) }

// Check10GatchOverRecruitLimit includes gacha10_over_recruit_limit.
// No inventory expansion offer is published. Coupons instead check
// current occupancy before starting, even for the 10+1 ticket.
func (p *Player) canRecruit(count int, coupon bool) bool {
	const bundleOverflow = 100
	if count == 11 && !coupon {
		return p.hunterCount()+count <= hunterCapacity+bundleOverflow
	}
	return (count == 1 || count == 11) && p.hunterSlotsLeft() > 0
}

// The search map covers only part of the catalog. Birth ranks come from
// the card references. Exclude the Captain and alternate awakened portraits.
func (s *Server) catalogRank(rank int) []string {
	var refs []string
	for ref, base := range s.birth {
		if base == rank && len(ref) == 3 && ref != "009" && s.strength[hunterRank{ref, rank}] != nil {
			refs = append(refs, ref)
		}
	}
	slices.Sort(refs)
	return refs
}

// Ordinary draws use 50/30/15/5 percent. The bonus slot keeps the
// relative odds of the eligible three- and four-star ranks.
func recruitRank(roll int, bonus bool) int {
	if bonus {
		roll = 80 + roll/5
	}
	switch {
	case roll < 50:
		return 1
	case roll < 80:
		return 2
	case roll < 95:
		return 3
	default:
		return 4
	}
}

// Keep diagnostics bounded even when a request contains malformed fields.
func recruitOption(f url.Values, key string, limit int) int {
	value, valid := number(f, key)
	if !valid || value > limit {
		return -1
	}
	return value
}

func (p *Player) recruitmentTicketSlot(ticket int) int {
	return slices.IndexFunc(p.Items, func(row Item) bool { return row.ID == ticket && row.Lock == 0 && row.Qty > 0 })
}

func (p *Player) recruitmentPayment(f url.Values) string {
	if f.Get("item_inst_id") == "" {
		return "omitted"
	}
	ticket, valid := number(f, "item_inst_id")
	switch {
	case !valid:
		return "invalid"
	case ticket == 0:
		return "manda"
	case p.recruitmentTicketSlot(ticket) < 0:
		return "unavailable_ticket"
	default:
		return "ticket"
	}
}

type slingshotRules struct {
	Good          int  `json:"good_rupees"`
	Great         int  `json:"great_rupees"`
	Perfect       int  `json:"perfect_rupees"`
	EnablePerfect bool `json:"enable_perfect"`
}

// Only publish and pay levels the configured client can report.
func (r slingshotRules) rewards() []int {
	amounts := []int{r.Good, r.Great, r.Perfect}
	if !r.EnablePerfect {
		return amounts[:2]
	}
	return amounts
}

func (r slingshotRules) reward(f url.Values, gold int) (int, bool) {
	level, valid := number(f, "bonus_level")
	amounts := r.rewards()
	if !valid || len(f["bonus_level"]) != 1 || level > len(amounts) {
		return 0, false
	}
	if level == 0 {
		return 0, true
	}
	amount := amounts[level-1]
	return amount, gold <= math.MaxInt32-amount
}

// The client only enables the shot when both levels are positive.
func (s *Server) publishSlingshot(r slingshotRules) error {
	if r.Good < 1 || r.Great < r.Good || r.Perfect < r.Great || r.Perfect > math.MaxInt32 {
		return fmt.Errorf("slingshot.json: expected 1 <= good_rupees <= great_rupees <= perfect_rupees <= 2147483647")
	}
	const path = "/reference/GetGacha"
	raw, ok := s.refs[path]
	if !ok {
		return nil
	}
	var table map[string]json.RawMessage
	if json.Unmarshal(raw, &table) != nil || table == nil {
		return fmt.Errorf("invalid recruitment reference")
	}
	var rows []Object
	for i, amount := range r.rewards() {
		rows = append(rows, Object{"level": i + 1, "bonus": amount})
	}
	table["bonus"], _ = json.Marshal(rows)
	s.refs[path], _ = json.Marshal(table)
	return nil
}

// No billing. A ticket request is always bound to its exact inventory row.
// A missing, locked or incompatible ticket cannot fall back to Manda.
func (s *Server) recruit(p *Player, f url.Values, now int64, draws *recruitmentBatch) Reply {
	count, okCount := number(f, "cnt")
	// The reveal grid can re-enter the purchase scene on Android Back.
	// Check before capacity or payment, even if the last ticket was spent.
	if okCount && count == 11 && p.ViewingBundleResults {
		return p.recruitResult(count, 0, p.Mileage, []Object{}, []Object{})
	}
	kind, okKind := number(f, "gacha_type")
	ticket, okTicket := number(f, "item_inst_id")
	if !okCount || !okKind || (!okTicket && f.Get("item_inst_id") != "") || p.Battle != nil || !p.canRecruit(count, ticket != 0) {
		return reject("invalid recruit request")
	}
	cost, rank, slot := 0, 0, -1
	if ticket != 0 {
		slot = p.recruitmentTicketSlot(ticket)
		if slot < 0 {
			return reject("ticket unavailable")
		}
		offer := map[string]struct{ kind, count, rank int }{
			"GC2": {1, 1, 0}, "GC7": {3, 1, 2}, "GC8": {4, 1, 3},
			"GC10": {7, 11, 0}, "GC11": {8, 1, 4},
		}[p.Items[slot].Ref]
		// The 10+1 coupon button and repeat-draw popup use type 7.
		// Keep the existing fixture type 2 limited to that same coupon.
		if kind == 2 && p.Items[slot].Ref == "GC10" {
			kind = 7
		}
		if offer.kind != kind || offer.count != count {
			return reject("wrong recruitment ticket")
		}
		rank = offer.rank
	} else {
		switch {
		case count == 1 && kind == 1:
			cost = 30
		case count == 11 && (kind == 1 || kind == 2):
			// The stock 300-Manda button sends type 1 for ten draws plus a
			// bonus hunter. Keep type 2 for existing bundle callers. Tickets
			// stay on the inventory-only path above.
			cost = 300
		default:
			return reject("unknown recruit option")
		}
		if p.Free < cost {
			return reject("insufficient free Manda")
		}
	}
	// The same reference also enables paid singles. Ticket singles skip the shot.
	bonus := 0
	if (count == 11 || cost > 0) && f.Has("bonus_level") {
		var valid bool
		bonus, valid = s.balance.slingshot.reward(f, p.Gold)
		if !valid {
			return reject("invalid slingshot reward")
		}
	}
	draws.source, draws.cost = "manda", cost
	if slot >= 0 {
		draws.source, draws.ticket = "ticket", p.Items[slot].Ref
	}
	cards := s.drawHunters(p, draws, now, count, rank, "")
	if cards == nil {
		return reject("no eligible recruit")
	}
	consumed := []Object{}
	if slot >= 0 {
		consumed = append(consumed, p.spendRecruitmentTicket(slot))
	}
	before := p.Mileage
	p.Mileage += cost / 3
	p.Free -= cost
	p.Gold += bonus
	if count == 11 {
		p.ViewingBundleResults = true
	}
	return p.recruitResult(count, cost, before, cards, consumed)
}

func (p *Player) recruitResult(count, cost, before int, cards, consumed []Object) Reply {
	out := Object{"cnt": count, "cost": cost, "granted": len(cards), "card": cards, "achievement": p.goals(),
		"user":               Object{"iap_qty": 0, "free_iap_qty": p.Free, "gold": Object{"cur": p.Gold}},
		"consumed_inst_list": consumed, "point": pair(before, p.Mileage)}
	if count == 1 {
		out["card"] = cards[0]
	}
	return p.withDaily(out)
}

func (p *Player) spendRecruitmentTicket(slot int) Object {
	id := p.Items[slot].ID
	p.Items[slot].Qty--
	if p.Items[slot].Qty == 0 {
		p.Items = slices.Delete(p.Items, slot, slot+1)
	}
	return Object{"inst_id": id, "qty": 1}
}

// Selection tickets name a hunter reference. Advancement tickets use the
// same endpoint but name an owned hunter instance and include a quantity.
func (s *Server) selectRecruit(p *Player, f url.Values, now int64, draws *recruitmentBatch) Reply {
	ticket, valid := number(f, "inst_id")
	if !valid || ticket == 0 || f.Has("target_id") || f.Has("qty") || p.loadoutLocked() || p.hunterSlotsLeft() <= 0 {
		return reject("selection unavailable")
	}
	slot := slices.IndexFunc(p.Items, func(row Item) bool { return row.ID == ticket && row.Lock == 0 && row.Qty > 0 })
	if slot < 0 {
		return reject("selection ticket unavailable")
	}
	rank := map[string]int{"GC9": 3, "GC12": 4}[p.Items[slot].Ref]
	ref := f.Get("target_ref_id")
	if rank == 0 || !slices.Contains(s.selectionPool(rank), ref) {
		return reject("hunter outside selection list")
	}
	draws.source, draws.ticket = "selection", p.Items[slot].Ref
	used := p.spendRecruitmentTicket(slot)
	id := draws.issue(p, ref, rank, now)
	return p.withDaily(Object{
		"gacha":              Object{"card": []Object{p.card(id).wire()}},
		"consumed_item_list": []Object{used},
	})
}

// The client draws buttons from GetGacha, but only sends a claim if the
// selected point exists in this object. A missing key disables the click.
func (p *Player) gachaMileage() Object {
	flags := Object{"50": 0, "100": 0}
	if p.MileageHalf {
		flags["50"] = 1
	}
	if p.MileageFull {
		flags["100"] = 1
	}
	return Object{"point": p.Mileage, "list": flags}
}

func (p *Player) claimMileage(f url.Values) Reply {
	target, valid := number(f, "target_point")
	if !valid || p.Mileage < target {
		return reject("insufficient mileage")
	}
	before := p.Mileage
	var ref string
	switch {
	case target == 50 && !p.MileageHalf:
		p.MileageHalf = true
		ref = "GC2"
	case target == 100 && !p.MileageFull:
		p.MileageFull = true
		ref = "GC8"
	default:
		return reject("mileage tier unavailable")
	}
	// Both buttons can be active at once. A decrease clears every receipt
	// on the client, so deduct one cycle only after both tickets are granted.
	if p.MileageHalf && p.MileageFull {
		p.Mileage -= 100
		p.MileageHalf, p.MileageFull = false, false
	}
	return ok(Object{"point": pair(before, p.Mileage), "target_point": target, "achievement": p.goals(), "item": []Object{p.grantStack(ref, 1)}})
}

func (s *Server) drawHunters(p *Player, draws *recruitmentBatch, now int64, count, rank int, banner string) []Object {
	// Draw independently within each rank so every hunter is reachable.
	cards := []Object{}
	for i := 0; i < count; i++ {
		base := rank
		if base == 0 {
			base = recruitRank(rand.IntN(100), i == 10)
		}
		pool := s.balance.recruitment.drawPool(s, p.Book, base, banner)
		if len(pool) == 0 {
			return nil
		}
		ref := pool[rand.IntN(len(pool))]
		duplicate := 0
		if p.Book[ref] > 0 {
			duplicate = 1
		}
		id := draws.issue(p, ref, base, now)
		row := p.card(id).wire()
		row["index_id"], row["is_duplicate"] = i, duplicate
		row["reward"] = Object{"ref_id": ref, "qty": 1}
		if banner != "" {
			row["is_skin"] = 0
		}
		cards = append(cards, row)
		p.RecruitCount++
	}
	return cards
}
