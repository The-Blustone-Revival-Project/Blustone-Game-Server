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
	Lifetime totals `json:"lifetime"`
	Run      totals `json:"run"`
	Resets   int64  `json:"resets"`
}
type totals struct {
	Counts  map[string]int64  `json:"counts"`
	Hunters map[string]string `json:"hunters"`
	LastDay string            `json:"last_day"`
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
	path, source    string
	balances        map[string]int
	cards, gems     int
	battle, newSave bool
	book            map[string]int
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
	b := &observation{a.path, "", balances(p), len(p.Cards), len(p.Mine.Owned), p.Battle != nil, fresh, maps.Clone(p.Book)}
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
	return updateJourney(ctx, tx, uint64(p.PVID), func(j *journey) {
		today := time.Unix(now, 0).UTC()
		date := today.Format(time.DateOnly)
		after := balances(p)
		for _, t := range []*totals{&j.Lifetime, &j.Run} {
			if t.Counts == nil {
				t.Counts = map[string]int64{}
				t.Hunters = map[string]string{}
			}
			c := t.Counts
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
			for ref := range p.Book {
				if _, seen := t.Hunters[ref]; !seen {
					first := date
					if _, old := b.book[ref]; old && !b.newSave {
						first = ""
					}
					t.Hunters[ref] = first
				}
			}
			if b.path == "/mission/Complete" && b.battle && p.Battle == nil && p.Last != nil && p.Last.Clear == 1 {
				c["victories"]++
			}
			// Lifetime progress is the furthest distinct campaign progress reached.
			if int64(len(p.Stars)) > c["stages"] {
				var stages, areas int64
				for area := 0; area < 50; area++ {
					n := 0
					for slot := 1; slot <= 10; slot++ {
						if p.Stars[stageID(area*10+slot)] > 0 {
							n++
						}
					}
					stages += int64(n)
					if n == 10 {
						areas++
					}
				}
				c["areas"] = max(c["areas"], areas)
				c["stages"] = max(c["stages"], stages)
			}
			if b.source != "" && len(p.Cards) > b.cards {
				for i, card := range p.Cards[b.cards:] {
					c["pull_"+b.source]++
					// Fixed selections and the guaranteed bonus slot would skew the ratio.
					if i < 10 && (b.source == "manda" || b.source == "GC2" || b.source == "GC10") {
						c["random"]++
						if card.Rank >= 4 {
							c["rare"]++
						}
					}
				}
			}
			if n := int64(len(p.Mine.Owned) - b.gems); n > 0 {
				switch b.path {
				case "/gem/DailyFreeGacha":
					c["gem_daily"] += n
				case "/gem/PaidGacha":
					c["gem_manda"] += n
				case "/gem/MileageGacha":
					c["gem_mileage"] += n
				}
			}
		}
	})
}
func updateJourney(ctx context.Context, tx *sql.Tx, id uint64, change func(*journey)) error {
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
	if err != nil || bytes.Equal(old, data) {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO journeys VALUES(?,1,?,0) ON CONFLICT(pvid) DO UPDATE SET revision=revision+1,body=excluded.body,due=0`, id, data)
	return err
}
func resetJourney(ctx context.Context, tx *sql.Tx, id uint64, enabled bool) error {
	var present bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM players WHERE pvid=?) AND (? OR EXISTS(SELECT 1 FROM journeys WHERE pvid=?))", id, enabled, id).Scan(&present); err != nil || !present {
		return err
	}
	return updateJourney(ctx, tx, id, func(j *journey) { j.Resets++; j.Run = totals{} })
}
