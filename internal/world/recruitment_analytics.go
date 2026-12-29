// SPDX-License-Identifier: GPL-3.0-only
package world

import "log/slog"

// A single request owns this buffer. A rejected draw, rolled-back write or
// tutorial replay without a grant must never look like a successful draw.
type recruitmentBatch struct {
	source, ticket string
	cost           int
	grants         []recruitmentGrant
}

type recruitmentGrant struct {
	hunter    string
	stars     int
	duplicate bool
}

// Snapshot the book before each grant, including earlier slots in this bundle.
func (b *recruitmentBatch) issue(p *Player, ref string, stars int, now int64) int {
	b.grants = append(b.grants, recruitmentGrant{ref, stars, p.Book[ref] > 0})
	p.pulledRefs = append(p.pulledRefs, ref)
	p.advanceDaily("recruit", 1)
	return p.issue(ref, stars, 0, now)
}

// Called only after Store.apply commits. Slot one carries the entire charge
// so summing the events never multiplies a bundle's cost by eleven.
func (b *recruitmentBatch) publish(log *slog.Logger) {
	if log == nil {
		return
	}
	for i, g := range b.grants {
		cost := 0
		if i == 0 {
			cost = b.cost
		}
		log.Info("hunter_recruited", "source", b.source, "ticket", b.ticket,
			"hunter_ref", g.hunter, "stars", g.stars, "duplicate", g.duplicate,
			"batch_size", len(b.grants), "slot", i+1, "bonus", i == 10 && len(b.grants) == 11, "manda_spent", cost)
	}
}
