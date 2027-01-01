// SPDX-License-Identifier: GPL-3.0-only
package world

import "slices"

// These checks apply to losing an instance, never to using it as the
// recipient of an upgrade. The client's lock field is only the padlock.
// Its other labels come from leader, deck and activity state independently.
type hunterUse uint8

const (
	releaseHunter hunterUse = iota
	gymMaterial
	groupMaterial
	transcendMaterial
)

func (p *Player) onDispatch(id int) bool {
	return id > 0 && p.dispatchActive() && slices.Contains(p.Dispatch.Deck[:], id)
}

// Only the departure lineup is away until collection. Check instance IDs,
// including reserves, not hunter references or the saved dispatch preset.
// The scripted dispatch lesson remains exclusive until its tutorial ends.
func (p *Player) dispatchConflict(deck [5]int) bool {
	if !p.dispatchActive() {
		return false
	}
	return p.Dispatch.Count == 0 || slices.ContainsFunc(deck[:], p.onDispatch)
}

func (p *Player) tutorialReserved(id int) bool {
	// The guided gym calls require the original captain by instance ID.
	// After promotion an unlocked former leader follows normal rules.
	if id == 1 {
		c := p.card(id)
		return c != nil && c.Rank == 1 && p.Lessons[1] == nil
	}
	return p.tutorialRecruitLocked(id)
}

// Return a diagnostic reason without exposing player or instance identifiers.
// Test every slot, including reserves. The saved dispatch deck is advertised
// even when idle. The departure snapshot must also survive until settlement.
func (p *Player) hunterLock(c *Card, use hunterUse) string {
	if c == nil {
		return "missing hunter"
	}
	id := c.ID
	switch {
	case id == p.Leader:
		return "team leader"
	case slices.Contains(p.Club.Defense[:], id):
		return "Fight Club defense"
	case slices.Contains(p.Club.Attack[:], id):
		return "Fight Club offense"
	case slices.Contains(p.Deck[:], id):
		return "exploration deck"

	// Cruise may override individual slots when starting the battle.
	// Search and Abyss normally use the saved exploration deck.
	case p.Battle != nil && slices.Contains(p.Battle.Deck[:], id),
		p.Search.Active != nil && slices.Contains(p.Search.Active.Party[:], id),
		p.Abyss.Active != nil && slices.Contains(p.Abyss.Active.Deck[:], id):
		return "active battle"
	case p.onDispatch(id):
		return "active dispatch"
	case slices.Contains(p.Preset[:], id):
		return "dispatch deck"
	case c.Lock != 0:
		return "locked hunter"
	case p.tutorialReserved(id) || slices.Contains(p.Trainers[:], id):
		return "tutorial hunter"
	}
	// A Mirage label or Blitz deployment is not a veto on a direct
	// selection. Automatic group advancement does exclude Mirage entries.
	// Blitz uses frozen copies and never needs an instance reservation.
	if _, entered := p.Mirage.HP[id]; entered && use == groupMaterial {
		return "Mirage entry"
	}
	if (use == releaseHunter || use == groupMaterial) && isTrainer(c.Ref) {
		return "training material"
	}
	if use == groupMaterial {
		if c.Awake != 0 || c.Overcome != 0 {
			return "advanced training material"
		}
		for _, j := range p.Mine.Owned {
			if j.Hunter == id {
				return "equipped jewels"
			}
		}
	}
	return ""
}
