// SPDX-License-Identifier: GPL-3.0-only
package world

// Login rebuilds the village without restoring these fights. Settle them
// after season rollover and before serializing fuel, standings and goals.
// The same transaction commits the refunds and clears the reservations
// before subsequent GetItemInven and GetAbyss requests read the save.
// Never run on notification polls. Dispatch and Mirage persist by design,
// and Blitz owns its own timeouts.
func (s *Server) recoverBattles(p *Player, now int64) Reply {
	if b := p.Battle; b != nil {
		if !b.ForfeitFuel {
			p.AP += b.Stage.Cost
		}
		p.Battle = nil
		p.loopCruise()
	}
	if b := p.Abyss.Active; b != nil {
		if !b.ForfeitFuel {
			p.AP += b.Stage.Cost
		}
		if !b.ForfeitEntry {
			for i := range s.abysses {
				m := &s.abysses[i]
				if m.slot(b.Stage.ID) >= 0 {
					p.Abyss.progress(i).refundEntry(p.Supply.rewardDay(now), m.free)
					break
				}
			}
		}
		p.Abyss.Active = nil
	}
	if run := p.Search.Active; run != nil {
		// Zero completed waves refunds paid helium without inventing loot.
		// Guided searches stay free and retain their tutorial partner.
		if result := p.endSearch(run.Play.Log, 0, false); result.Code != 1 {
			return result
		}
	}
	if p.Club.Active != 0 {
		// A zero-win result uses the same ranking and history transaction
		// as a reported loss. The invitation was spent at battle start.
		return p.settleClub([10]float64{}, now)
	}
	return ok(nil)
}
