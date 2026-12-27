// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"crypto/rand"
	"log/slog"
	"math/big"
	"net/url"
)

func rollPolish() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

// Keep the full decimal compensation from the resource. The stock UI
// truncates it to whole points and cannot display a server event bonus.
func (p polishPrice) chance(failed uint32, bonus *percent) int {
	return int(min(int64(1000), int64(p.Base.units+bonus.units)+int64(failed)*int64(p.Step.units)))
}

type polishBatch struct {
	level, attempts, fee, initial, final int
	success                              bool
}

func (b polishBatch) publish(log *slog.Logger) {
	if log == nil || b.attempts == 0 {
		return
	}
	log.Info("gem_polishing", "target_level", b.level, "attempts", b.attempts, "success", b.success,
		"failures", b.attempts-boolCount(b.success), "rupees", b.fee*b.attempts,
		"first_chance_per_thousand", b.initial, "last_chance_per_thousand", b.final)
}
func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (e economy) polish(p *Player, f url.Values, batch *polishBatch, roll func() (int, error)) Reply {
	id, valid := number(f, "inst_id")
	limit, okLimit := number(f, "max_tries")
	if !valid || !okLimit || limit < 1 || limit > 100 {
		return reject("invalid polish request")
	}
	for i := range p.Mine.Owned {
		j := p.Mine.Owned[i]
		if id != j.ID {
			continue
		}
		if j.Level < 1 || j.Level > len(e.Levels) || j.Hunter != 0 && p.loadoutLocked() {
			return reject("polish unavailable")
		}
		price := e.Levels[j.Level-1]
		fee := e.guild(p).Gem.cost(price.Fee)
		// Like the popup, check the full budget before rolling. Only debit
		// completed rolls. An unlucky batch is a valid, committed transaction.
		if fee <= 0 || p.Gold < fee*limit {
			return reject("polish unavailable")
		}
		b := polishBatch{level: price.Level, fee: fee, initial: price.chance(j.Failed, e.Bonus)}
		for b.attempts < limit {
			b.attempts++
			b.final = price.chance(j.Failed, e.Bonus)
			draw, err := roll()
			if err != nil {
				return Reply{14, nil}
			}
			if draw < b.final {
				j.Level++
				j.Failed = 0
				b.success = true
				break
			}
			if j.Failed < 1<<32-1 {
				j.Failed++
			}
		}
		p.Mine.Owned[i] = j
		p.Gold -= fee * b.attempts
		*batch = b
		return ok(Object{"user": Object{"gold": Object{"cur": p.Gold}, "item": []Object{}}, "achievement": nil, "tries": b.attempts, "gem": j.view()})
	}
	return reject("unknown jewel")
}
