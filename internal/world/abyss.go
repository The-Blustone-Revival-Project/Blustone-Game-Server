// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

// Keep the original fields at their old JSON keys for Cryogenic. Decoding
// a three-slot save into the larger array leaves stages 4 through 8 locked.
// Other maps have their own clocks, attempts and permanent chest claims.
type AbyssProgress struct {
	Cleared          [abyssStages]bool
	Chests           [3]int
	Day              int64
	Remaining, Reset int  // Reset is the total, including legacy Rupee purchases.
	MandaResets      int  `json:"manda_resets,omitempty"`
	FreeSpent        *int `json:"free_spent,omitempty"`
}

type Excavation struct {
	AbyssProgress
	Others [abyssCount - 1]AbyssProgress
	// A player can be in only one battle. Share the log sequence and the
	// most recent settlement across all maps to disambiguate retries.
	Log    int
	Active *Battle
	Helper string
	Last   *Settlement
}

func (x *Excavation) progress(area int) *AbyssProgress {
	if area == 0 {
		// Very early saves kept only the last settlement.
		if x.Last != nil && x.Last.Clear == 1 {
			if slot := slices.Index([]string{"a_01_01", "a_01_02", "a_01_03"}, x.Last.Stage); slot >= 0 {
				x.Cleared[slot] = true
			}
		}
		return &x.AbyssProgress
	}
	return &x.Others[area-1]
}

// Track usage separately so changing limits cannot refund a spent entry.
// Preserve any purchased entries already in the save until the next day.
func (a *AbyssProgress) roll(day int64, free int) {
	if a.Day < day {
		a.Day, a.Reset, a.MandaResets, a.FreeSpent = day, 0, 0, new(int)
	}
	if a.Reset > 0 {
		return
	}
	if a.FreeSpent == nil {
		// Saves predating configuration received three free entries per map.
		spent := max(0, 3-a.Remaining)
		a.FreeSpent = &spent
	}
	a.Remaining = max(0, free-*a.FreeSpent)
}

// Restore the reserved entry before rolling the day. Legacy saves infer
// free usage from Remaining. Returning a paid entry never undoes its purchase.
func (a *AbyssProgress) refundEntry(day int64, free int) {
	a.Remaining++
	if a.Reset == 0 && a.FreeSpent != nil && *a.FreeSpent > 0 {
		(*a.FreeSpent)--
	}
	a.roll(day, free)
}

func (a *AbyssProgress) stars() int {
	n := 0
	for _, clear := range a.Cleared {
		if clear {
			n += 3
		}
	}
	return n
}

func (a *AbyssProgress) row(id string) Object {
	return Object{"abyss_id": id, "remain_try_cnt": a.Remaining, "reset_cnt_gold": a.Reset - a.MandaResets, "reset_cnt_iap": a.MandaResets}
}

func (p *Player) validExcavation() bool {
	x := &p.Abyss
	activeKnown := false
	for i := range abyssIDs {
		a := x.progress(i)
		if a.Reset < 0 || a.Reset > maxAbyssEntries+maxAbyssBonus || a.MandaResets < 0 || a.MandaResets > a.Reset || a.Remaining < 0 || a.Remaining > maxAbyssEntries || (a.FreeSpent != nil && (*a.FreeSpent < 0 || *a.FreeSpent > maxAbyssEntries)) || a.Day < 0 {
			return false
		}
		for _, claimed := range a.Chests {
			if claimed != 0 && claimed != 1 {
				return false
			}
		}
		if x.Active != nil {
			for j := range a.Cleared {
				if x.Active.Stage.ID == abyssStageID(i, j) {
					activeKnown = true
				}
			}
		}
	}
	b := x.Active
	return x.Log >= 0 && (b == nil || (activeKnown && x.Log > 0 && x.Log == b.ID && b.Deck == p.Deck &&
		p.Battle == nil && p.Search.Active == nil && p.Club.Active == 0 && !p.dispatchConflict(b.Deck)))
}

// Roll attempts independently. A reserved battle keeps its original terms
// until completion, including when its map closes at the local reset.
func (s *Server) excavate(p *Player, path string, f url.Values, now int64, who Identity) Reply {
	x := &p.Abyss
	day := p.Supply.rewardDay(now)
	weekday := (day + 4) % 7 // Unix epoch was Thursday, Sunday is zero.
	unlocked := p.cruiseProgress() >= 17
	list := []Object{}
	if unlocked {
		for i, id := range abyssIDs {
			a := x.progress(i)
			if day < a.Day {
				return reject("invalid excavation day")
			}
			m := &s.abysses[i]
			if x.Active == nil || m.slot(x.Active.Stage.ID) < 0 {
				a.roll(day, m.free)
			}
			// The reference list draws every map. A live counter of zero
			// offers a refill, so send counters only for today's maps.
			if path == "/lobby/GetAbyss" && m.days[weekday] {
				list = append(list, a.row(id))
			}
		}
	}
	if path == "/lobby/GetAbyss" {
		return ok(Object{"target_day": weekday, "list": list})
	}
	id := f.Get("abyss_id")
	area := slices.Index(abyssIDs[:], id)
	if !unlocked || area < 0 {
		return reject("unknown or locked excavation")
	}
	a, m := x.progress(area), &s.abysses[area]
	if path == "/abyss/Reset" {
		bonus := fuelBonus(s.fuel.abyssResets, p.Supply.veteranXP())
		if !m.days[weekday] || x.Active != nil || a.Remaining != 0 || m.paid == 0 || a.Reset >= m.paid+bonus {
			return reject("no reset available")
		}
		// The retry popup chooses each quote by currency, but checks the sum against one limit.
		gold, free := p.Gold, p.Free
		switch f.Get("price_type") {
		case "2":
			cost := m.price(a.Reset - a.MandaResets).Rupees
			if p.Gold < cost {
				return reject("insufficient rupees")
			}
			p.Gold -= cost
		case "1":
			cost := m.price(a.MandaResets).Manda
			if p.Free < cost {
				return reject("insufficient manda")
			}
			p.Free -= cost
			a.MandaResets++
		default:
			return reject("unknown reset currency")
		}
		a.Reset++
		a.Remaining = 1
		return ok(Object{"abyss": a.row(id), "user": Object{"gold": pair(gold, p.Gold), "iap": p.manda(free)}, "achievement": p.goals()})
	}
	stage := f.Get("stage_id")
	index := m.slot(stage)
	if index < 0 {
		return reject("invalid excavation stage")
	}
	switch path {
	case "/abyss/Start":
		if index > 0 && !a.Cleared[index-1] {
			return reject("previous excavation incomplete")
		}
		helper, leader, valid := p.helper(f, who)
		if !valid {
			return reject("unknown expedition helper")
		}
		p.Search.roll(day)
		if x.Active != nil {
			if x.Active.Stage.ID != stage || helper != x.Helper {
				return reject("different excavation in progress")
			}
		} else {
			terms := m.stages[index]
			if !m.days[weekday] || p.AP < terms.Cost || a.Remaining <= 0 || p.Battle != nil || p.dispatchConflict(p.Deck) || p.Search.Active != nil || p.Club.Active != 0 || p.Search.spent(helper) {
				return reject("excavation unavailable")
			}
			x.Log++
			a.Remaining--
			if a.Reset == 0 {
				(*a.FreeSpent)++
			}
			x.Helper = helper
			p.Search.useHelper(helper)
			p.AP -= terms.Cost
			x.Active = &Battle{ID: x.Log, Deck: p.Deck, Stage: terms, Started: now, ForfeitFuel: !s.balance.refunds.abyssFuel, ForfeitEntry: !s.balance.refunds.abyssEntry}
		}
		row := a.row(id)
		row["log_id"], row["reward"] = x.Log, []Object{}
		out := Object{"user": Object{"ap": p.AP, "bp": p.BP, "ap_charge_time": p.chargeTime("ap"), "bp_charge_time": p.chargeTime("bp")}, "achievement": p.goals(), "abyss": row, "friend_leader": nil}
		if helper != "" {
			out["friend_leader"] = leader
		}
		return ok(out)
	case "/abyss/Complete":
		log, valid := number(f, "log_id")
		var play struct {
			Clear any
			Items []Object `json:"item_use"`
		}
		if !valid || log != x.Log || json.Unmarshal([]byte(f.Get("play_info")), &play) != nil || len(play.Items) > 0 {
			return reject("invalid excavation result")
		}
		win := 0
		switch play.Clear {
		case true, float64(1):
			win = 1
		case false, float64(0):
		default:
			return reject("missing excavation outcome")
		}
		if x.Active == nil {
			if x.Last != nil && x.Last.Stage == stage && x.Last.Clear == win {
				return p.goalReceipt(x.Last.Receipt)
			}
			return reject("no excavation")
		}
		if x.Active.Stage.ID != stage {
			return reject("excavation mismatch")
		}
		b := x.Active
		x.Active = nil
		refund := 0
		p.advanceDaily("abyss", 1)
		if win == 0 && !b.ForfeitFuel {
			refund = b.Stage.Cost
		}
		if win == 0 && !b.ForfeitEntry {
			a.refundEntry(day, m.free)
		}
		items := []Object{}
		cards := Object{}
		gold := 0
		if win == 1 {
			a.Cleared[index] = true
			// Use the current catalog for pre-upgrade battles too. Old saves
			// may still carry the original practice metal drops.
			terms := m.stages[index]
			gold = terms.Gold
			cards = p.hunterXP(b.Deck, b.Stage.Hunter)
			for _, ref := range terms.Items {
				items = append(items, p.grantStack(ref, abyssItemQuantity))
			}
		}
		out := p.quests()
		out["achievement"], out["achieve"], out["stage_id"] = p.goals(), stars(win*3), stage
		out["abyss"], out["user"] = a.row(id), p.rewardUser(gold, 0, refund)
		out["card"], out["item"], out["scenario"], out["consumed_inst_list"] = cards, items, []Object{}, []Object{}
		receipt, err := json.Marshal(out)
		if err != nil {
			return Reply{14, nil}
		}
		x.Last = &Settlement{Stage: stage, Clear: win, Receipt: receipt}
		return ok(out)
	}
	return reject("unknown excavation action")
}
