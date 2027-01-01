// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/url"
	"strconv"
	"time"
)

// One durable cumulative snapshot per player doubles as a coalescing outbox.
// A confirmed reset drops the run only. Account erasure removes the entire row.
type journey struct {
	Names    map[string]string `json:"hunter_names,omitempty"`
	Lifetime totals            `json:"lifetime"`
	Run      totals            `json:"run"`
	Resets   int64             `json:"resets"`
}
type totals struct {
	Best        *clubRecord       `json:"club_best,omitempty"`
	Counts      map[string]int64  `json:"counts"`
	Hunters     map[string]string `json:"hunters"`
	HunterPulls map[string]int64  `json:"hunter_pulls,omitempty"`
	LastDay     string            `json:"last_day"`
}
type actionKey struct{}
type action struct {
	path string
	form url.Values
}

func withAction(ctx context.Context, path string, f url.Values) context.Context {
	return context.WithValue(ctx, actionKey{}, action{path, f})
}

type observation struct {
	path, source string
	balances     map[string]int
	cards, gems  int
	names        map[string]string
	newSave      bool
	book         map[string]int
}

func (p *Player) countEvent(key string, n int) {
	if n <= 0 {
		return
	}
	if p.statEvents == nil {
		p.statEvents = map[string]int64{}
	}
	p.statEvents[key] += int64(n)
}
func (t *totals) counters() map[string]int64 {
	if t.Counts == nil {
		t.Counts = map[string]int64{}
	}
	return t.Counts
}
func balances(p *Player) map[string]int {
	m := map[string]int{"fuel": p.AP, "rupees": p.Gold, "invites": p.BP, "manda": p.Free, "helium": 0}
	for _, i := range p.Items {
		if i.Ref == "AIRSHIP_TICKET" {
			m["helium"] += i.Qty
		}
	}
	return m
}
func observe(ctx context.Context, s *Store, p *Player, fresh bool) *observation {
	a, ok := ctx.Value(actionKey{}).(action)
	if !s.track || !ok {
		return nil
	}
	b := &observation{a.path, "", balances(p), len(p.Cards), len(p.Mine.Owned), s.hunterNames, fresh, maps.Clone(p.Book)}
	switch a.path {
	case "/shop/GachaPremium", "/world/UseItem":
		key := "item_inst_id"
		if a.path == "/world/UseItem" {
			key = "inst_id"
		} else if p.done(2, 1) {
			b.source = "manda"
		} else {
			return b
		}
		id, _ := strconv.Atoi(a.form.Get(key))
		for _, i := range p.Items {
			if i.ID == id {
				b.source = i.Ref
			}
		}
	case "/shop/GachaEvent":
		b.source = "event"
	case "/gacha_period/DrawGacha":
		b.source = "daily"
	}
	return b
}
func (b *observation) record(ctx context.Context, tx *sql.Tx, p *Player, now int64) error {
	return recordProgress(ctx, tx, uint64(p.PVID), now, p.attackEvent, func(j *journey) {
		today := time.Unix(p.Supply.rewardDay(now)*daySeconds, 0).UTC()
		date := today.Format(time.DateOnly)
		after := balances(p)
		for _, t := range []*totals{&j.Lifetime, &j.Run} {
			if t.Hunters == nil {
				t.Hunters = map[string]string{}
			}
			if best := p.clubResult; best != nil && (t.Best == nil || best.Rank < t.Best.Rank) {
				t.Best = best
			}
			// Count each granted slot, even if the player already owns the hunter.
			if len(p.pulledRefs) > 0 && t.HunterPulls == nil {
				t.HunterPulls = map[string]int64{}
			}
			for _, ref := range p.pulledRefs {
				t.HunterPulls[ref]++
			}
			c := t.counters()
			c["invites_held"] = int64(p.BP)
			if week := clubSeason(now); c["invites_week"] != week {
				c["invites_week"] = week
				c["invites_week_used"] = 0
			}
			for k, n := range p.statEvents {
				c[k] += n
			}
			c["invites_best_week"] = max(c["invites_best_week"], c["invites_week_used"])
			if b.path == "/lobby/Enter" && date > t.LastDay {
				c["days"]++
				if today.AddDate(0, 0, -1).Format(time.DateOnly) != t.LastDay {
					c["streak"] = 0
				}
				c["streak"]++
				c["longest"] = max(c["longest"], c["streak"])
				t.LastDay = date
			}
			for k, v := range after {
				delta := int64(v - b.balances[k])
				if delta > 0 {
					c[k+"_received"] += delta
				} else if delta < 0 {
					c[k+"_used"] -= delta
				}
			}
			for ref, rank := range p.Book {
				if rank <= 0 {
					continue
				}
				if _, seen := t.Hunters[ref]; !seen {
					first := time.Unix(now, 0).UTC().Format(time.DateOnly)
					if _, old := b.book[ref]; old && !b.newSave {
						first = ""
					}
					t.Hunters[ref] = first
				}
			}
			// Campaign stars are sequential. Preserve the previous high across the stage 500 rewind.
			c["highest_stage"] = max(c["highest_stage"], c["stages"], int64(len(p.Stars)))
			c["mirage_depth"] = max(c["mirage_depth"], int64(p.Mirage.Highest), int64(p.Mirage.Floor))
			delete(c, "stages")
			delete(c, "areas")
			delete(c, "victories")
			if b.source != "" && len(p.Cards) > b.cards {
				for i, card := range p.Cards[b.cards:] {
					c["pull_"+b.source]++
					if card.Rank >= 1 && card.Rank <= 5 {
						c["recruit_rank_"+strconv.Itoa(card.Rank)]++
					}
					// Fixed selections and the guaranteed bonus slot would skew the ratio.
					if i < 10 && (b.source == "manda" || b.source == "GC2" || b.source == "GC10") {
						c["random"]++
						if card.Rank >= 4 {
							c["rare"]++
						}
					}
				}
			}
			// Aggregate all newly acquired jewels, irrespective of the acquisition path.
			if len(p.Mine.Owned) > b.gems {
				for _, gem := range p.Mine.Owned[b.gems:] {
					c["gem_rank_"+strconv.Itoa(gem.Rank)]++
					c["gem_type_"+strconv.Itoa(gem.Family)+"_"+strconv.Itoa(gem.Part)]++
				}
			}

		}
		if j.Names == nil {
			j.Names = map[string]string{}
		}
		for ref := range j.Lifetime.Hunters {
			if name := b.names[ref]; name != "" {
				j.Names[ref] = name
			}
		}
	})
}
func updateJourney(ctx context.Context, tx *sql.Tx, id uint64, change func(*journey)) error {
	return recordProgress(ctx, tx, id, time.Now().Unix(), nil, change)
}

type attackFact struct {
	bid, season  int64
	win, revenge bool
}

func recordProgress(ctx context.Context, tx *sql.Tx, id uint64, at int64, fact *attackFact, change func(*journey)) error {
	var old []byte
	var j journey
	err := tx.QueryRowContext(ctx, "SELECT body FROM journeys WHERE pvid=?", id).Scan(&old)
	if err == nil {
		if err = json.Unmarshal(old, &j); err != nil {
			return err
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	change(&j)
	data, err := json.Marshal(j)
	if err != nil || fact == nil && bytes.Equal(old, data) {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO journeys VALUES(?,1,?,0) ON CONFLICT(pvid) DO UPDATE SET revision=revision+1,body=excluded.body`, id, data)
	if err != nil {
		return err
	}
	if fact == nil {
		fact = &attackFact{}
	}
	// A committed gameplay update and its private My Page projection are inseparable.
	_, err = tx.ExecContext(ctx, `INSERT INTO gameplay_outbox(pvid,revision,body,at,bid,season,won,revenge)
 SELECT pvid,revision,body,?,?,?,?,? FROM journeys WHERE pvid=?`, at, fact.bid, fact.season, fact.win, fact.revenge, id)
	return err
}
func resetJourney(ctx context.Context, tx *sql.Tx, id uint64, enabled bool) error {
	var present bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM players WHERE pvid=?) AND (? OR EXISTS(SELECT 1 FROM journeys WHERE pvid=?))", id, enabled, id).Scan(&present); err != nil || !present {
		return err
	}
	return updateJourney(ctx, tx, id, func(j *journey) {
		j.Resets++
		delete(j.Lifetime.Counts, "invites_held")
		j.Run = totals{}
	})
}
