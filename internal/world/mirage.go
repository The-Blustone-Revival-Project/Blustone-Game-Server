// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"net/url"
	"slices"
)

// State 1 accepts combat. State 2 has a victory waiting to be collected.
// The final claim releases the roster. A completed floor is kept for reads.
type Mirage struct {
	Week                         int64 `json:",omitempty"` // Freeze the local rotation across retries and clock changes.
	Began                        int64
	Floor, Stair, State, Highest int
	ResetAt                      int64 // UTC instant of the next local reset, fixed at enrollment
	Enemy                        int   `json:",omitempty"` // single opponent in pre-rotation saves
	EnemyHP                      []int `json:",omitempty"`
	HP                           map[int]int
	Deck, Healed                 []int
	Last                         *mirageEnd
	Completed                    int64
}
type mirageEnd struct {
	Floor, Stair int
	HP           map[int]int
	Receipt      json.RawMessage
}

func (m Mirage) remaining() []int {
	if len(m.EnemyHP) == 0 {
		return []int{m.Enemy}
	}
	return m.EnemyHP
}

func (m *Mirage) startStage() {
	m.Enemy = 0
	m.EnemyHP = make([]int, mirageTeamSize)
	for i := range m.EnemyHP {
		m.EnemyHP[i] = fullMirageHP
	}
	m.State = 1
}

func (p *Player) validMirage() bool {
	m := p.Mirage
	if m.Floor < 0 || m.Floor > lastMirageFloor || m.Highest < 0 || m.Highest > lastMirageFloor {
		return false
	}
	if m.State == 0 {
		return len(m.HP) == 0 && len(m.Deck) == 0 && m.Highest >= m.Floor && (m.Floor > 0 || m.Highest == 0)
	}
	if p.cruiseProgress() < 25 || m.Floor < 1 || m.Stair < 1 || m.Stair > mirageStairs(m.Floor) || m.Began <= 0 || len(m.HP) == 0 || m.State < 1 || m.State > 2 ||
		(len(m.EnemyHP) != 0 && len(m.EnemyHP) != mirageTeamSize) || m.State == 2 && m.Last == nil {
		return false
	}
	alive := false
	for _, hp := range m.remaining() {
		if hp < 0 || hp > fullMirageHP {
			return false
		}
		alive = alive || hp > 0
	}
	if (m.State == 1) != alive {
		return false
	}
	seen := map[string]bool{}
	for id, hp := range m.HP {
		c := p.card(id)
		if c == nil || isTrainer(c.Ref) || seen[c.Ref] || hp < 0 || hp > fullMirageHP {
			return false
		}
		seen[c.Ref] = true
	}
	for _, id := range m.Deck {
		if _, ok := m.HP[id]; !ok {
			return false
		}
	}
	return true
}

// The client allows explicit consumption of Mirage entries. Reconcile at
// removal time, without replaying enrollment, resetting damage or erasing
// first aid costs and outstanding victory receipts.
func (p *Player) detachMirageHunters(ids []int) {
	m := &p.Mirage
	if m.State == 0 {
		return
	}
	hp := 0
	for _, id := range ids {
		hp = max(hp, m.HP[id])
		delete(m.HP, id)
	}
	m.Deck = slices.DeleteFunc(m.Deck, func(id int) bool { return slices.Contains(ids, id) })
	if len(m.HP) == 0 {
		// A new leader can have joined after enrollment. If the last
		// entries leave, carry their best remaining HP onto the protected
		// leader. Zero stays zero so selling cannot grant a free revive.
		m.HP[p.Leader] = hp
	}
}

func (m Mirage) resetTime(clock Calendar) int64 {
	if m.ResetAt != 0 || m.Floor == 0 {
		return m.ResetAt
	}
	// Older saves stored just the start time. Recover their next local midnight.
	return clock.dayStart(clock.rewardDay(m.Began) + 1)
}

func (p *Player) enterRuins(now int64, floor int, best map[string]int) {
	m := Mirage{
		Week: monday(p.Supply.rewardDay(now) * daySeconds), Began: now, ResetAt: p.Supply.dayStart(p.Supply.rewardDay(now) + 1),
		Floor: floor, Highest: p.Mirage.Highest, Stair: 1, HP: map[int]int{},
	}
	m.startStage()
	for _, id := range best {
		m.HP[id] = fullMirageHP
	}
	for _, id := range p.Deck {
		if id > 0 && m.HP[id] > 0 {
			m.Deck = append(m.Deck, id)
		}
	}
	p.Mirage = m
}

func (m Mirage) firstAid() int {
	if m.State == 0 || len(m.Healed) >= 3 {
		return -1
	}
	return 5 * (len(m.Healed) + 1)
}

// Build 28010 enables Retry when local time is strictly greater than
// begin_ltime + 86400. Project the boundary without losing the actual start.
func (m Mirage) beginLocal(clock Calendar) int64 {
	if m.Floor == 0 {
		return 0
	}
	return clock.localTime(m.resetTime(clock)) - daySeconds - 1
}

// Hide absent hunters without removing their saved HP, first aid or progress.
// End must validate against the same lineup the client received in GetInfo.
func (p *Player) availableMirageDeck() []int {
	return slices.DeleteFunc(append([]int{}, p.Mirage.Deck...), p.onDispatch)
}

func (r mirageRef) info(p *Player, f url.Values, now int64, busy bool, stats hunterStats) Reply {
	fields := map[string]string{"entry": "entry", "inst_base": "inst_base", "inst_enemy": "inst_enemy", "ref_stair_list": "ref_stair", "ref_hero": "ref_hero"}
	for _, key := range []string{"entry", "inst_base", "inst_enemy", "ref_stair_list", "ref_hero", "reset", "stay"} {
		if f.Has(key) && f.Get(key) != "0" && f.Get(key) != "1" {
			return reject("invalid Mirage flag")
		}
	}
	selected := map[string]bool{}
	filtered := false
	for key, field := range fields {
		if f.Has(key) {
			filtered = true
		}
		if f.Get(key) == "1" {
			selected[field] = true
		}
	}
	if filtered && len(selected) == 0 {
		return reject("no floor fields requested")
	}
	m := &p.Mirage
	if f.Get("reset") == "1" {
		if busy || m.State == 2 || now < m.resetTime(p.Supply) {
			return reject("re-entry unavailable")
		}
		best, target := p.mirageRoster(stats)
		floor := max(1, m.Floor)
		if f.Get("stay") != "1" {
			floor = m.destination(target)
		}
		p.enterRuins(now, floor, best)
	} else if m.Floor == 0 && (!filtered || selected["entry"] || selected["inst_enemy"] || selected["ref_stair"]) {
		if busy {
			return reject("party busy")
		}
		best, _ := p.mirageRoster(stats)
		p.enterRuins(now, 1, best)
	}
	entries := []Object{}
	for _, id := range slices.Sorted(maps.Keys(m.HP)) {
		if p.onDispatch(id) {
			continue
		}
		entries = append(entries, Object{"id": id, "mirage_remain_hp": m.HP[id]})
	}
	base := Object{
		"bg_res": r.Background, "dlg_begin": "", "dlg_end": "", "new_record": 0,
		"floor": m.Floor, "stair": m.Stair, "state": m.State, "deck": p.availableMirageDeck(),
		"tier_percent": 0, "highest": m.Highest, "revive_price": m.firstAid(),
		"begin_ltime": m.beginLocal(p.Supply),
	}
	out := Object{"entry": entries, "inst_base": base, "inst_enemy": r.enemies(*m),
		"ref_stair": r.board(m.Floor),
		"ref_hero":  mirageHeroes(now, p.Supply)}
	if filtered {
		maps.DeleteFunc(out, func(k string, _ any) bool { return !selected[k] })
	}
	return ok(out)
}

func (r mirageRef) handle(p *Player, path string, f url.Values, now int64, stats hunterStats) Reply {
	m := &p.Mirage
	busy := p.Battle != nil || p.Club.Active != 0 || p.Abyss.Active != nil || p.Search.Active != nil || (p.dispatchActive() && p.Dispatch.Count == 0)
	switch path {
	case "/mirage/GetInfo":
		return r.info(p, f, now, busy, stats)
	case "/mirage/GetNextFloor":
		_, target := p.mirageRoster(stats)
		return ok(Object{"next_floor": m.destination(target)})
	}
	if busy || m.State == 0 {
		return reject("no available floor")
	}
	switch path {
	case "/mirage/RegisterDeck":
		var ids []int
		if m.State != 1 || json.Unmarshal([]byte(f.Get("inst_list")), &ids) != nil || len(ids) > mirageTeamSize {
			return reject("invalid Mirage formation")
		}
		seen := map[int]bool{}
		next := []int{}
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if seen[id] || m.HP[id] <= 0 || p.onDispatch(id) {
				return reject("ineligible Mirage hunter")
			}
			seen[id] = true
			next = append(next, id)
		}
		if len(next) == 0 {
			return reject("empty formation")
		}
		m.Deck = next
		m.Last = nil
		return ok(next)
	case "/mirage/Revive":
		id, v := number(f, "target_inst_id")
		hp, eligible := m.HP[id]
		price := m.firstAid()
		if !v || !eligible || m.State != 1 || p.onDispatch(id) {
			return reject("first aid unavailable")
		}
		if hp == 0 && price > 0 && p.Free >= price {
			p.Free -= price
			m.HP[id] = fullMirageHP
			m.Healed = append(m.Healed, id)
			m.Last = nil
		} else if hp != fullMirageHP || !slices.Contains(m.Healed, id) {
			return reject("first aid unavailable")
		}
		return ok(Object{"inst_id": id, "mirage_remain_hp": m.HP[id], "revive_price": m.firstAid(), "user": Object{"iap": p.manda(p.Free)}})
	}
	floor, a := number(f, "floor")
	stair, b := number(f, "stair")
	if !a || !b || floor != m.Floor || stair != m.Stair {
		return reject("stale floor")
	}
	switch path {
	case "/mirage/End":
		return p.finishRuins(f)
	case "/mirage/Reward":
		if m.State != 2 {
			return reject("no outstanding victory")
		}
		gold := m.Stair * goldPerStair
		p.Gold += gold
		items := []Object{}
		// Every third stage is a chest. Only this actual claim pays out.
		if m.Stair%3 == 0 {
			items = append(items, p.grantStack("EM02", fragmentsPerChest+(m.Floor-1)*fragmentsPerFloor))
		}
		gems := []Object{}
		if m.Stair == mirageStairs(m.Floor) {
			if m.Floor == 250 {
				if p.Mine.spare() >= 300 {
					return reject("make room for a Mirage jewel")
				}
				items = append(items, p.grantStack("local_metron_crystal", 1), p.grantStack("local_toolbox_advanced", 16))
				j := jewel{ID: p.NextID, Part: 1 + rand.IntN(3), Family: 1 + rand.IntN(12), Rank: 1 + rand.IntN(5), Level: 1}
				p.NextID++
				p.Mine.Draws++
				p.Mine.Owned = append(p.Mine.Owned, j)
				gems = append(gems, j.view())
			}
			m.Highest = max(m.Highest, m.Floor)
			m.Completed = now
			m.HP, m.Deck, m.State = nil, nil, 0
			m.EnemyHP = nil
		} else {
			m.Stair++
			m.startStage()
			m.Deck = slices.DeleteFunc(m.Deck, func(id int) bool { return m.HP[id] == 0 })
		}
		m.Last = nil
		return p.withDaily(Object{"cur_stair": m.Stair, "state": m.State, "inst_enemy": r.enemies(*m), "user": Object{"gold": pair(p.Gold-gold, p.Gold)}, "item": items, "gem": gems})
	}
	return reject("unsupported Mirage request")
}

func (p *Player) finishRuins(f url.Values) Reply {
	m := &p.Mirage
	var actors []struct {
		ID int  `json:"inst_id"`
		HP *int `json:"hp_percent"`
	}
	var enemies []*int
	current := m.remaining()
	party := p.availableMirageDeck()
	if json.Unmarshal([]byte(f.Get("remain_deck_hp")), &actors) != nil || len(actors) == 0 || len(actors) != len(party) ||
		json.Unmarshal([]byte(f.Get("remain_enemy_hp")), &enemies) != nil || len(enemies) != len(current) {
		return reject("incomplete Mirage result")
	}
	hp := map[int]int{}
	alive := false
	for _, row := range actors {
		_, duplicate := hp[row.ID]
		if duplicate || !slices.Contains(party, row.ID) || row.HP == nil || *row.HP < 0 || *row.HP > fullMirageHP {
			return reject("invalid Mirage health")
		}
		hp[row.ID] = *row.HP
		alive = alive || *row.HP > 0
	}
	remaining := make([]int, len(enemies))
	enemiesAlive := false
	for i, v := range enemies {
		// Build 28010 reports final HP / max HP, including healing during
		// a rematch. Capping it at the previous defeat's HP can leave the
		// client retrying End indefinitely after returning to the village.
		if v == nil || *v < 0 || *v > fullMirageHP {
			return reject("Mirage enemy health outside range")
		}
		if current[i] == 0 && *v != 0 {
			return reject("defeated Mirage enemy returned")
		}
		remaining[i] = *v
		enemiesAlive = enemiesAlive || *v > 0
	}
	if m.Last != nil && m.Last.Stair == m.Stair && m.Last.Floor == m.Floor && slices.Equal(current, remaining) && maps.Equal(m.Last.HP, hp) {
		return p.goalReceipt(m.Last.Receipt)
	}
	if m.State != 1 || alive == enemiesAlive {
		return reject("nonterminal or stale result")
	}
	deck := []Object{}
	for _, id := range party {
		if m.HP[id] <= 0 {
			return reject("unconscious hunter")
		}
		deck = append(deck, Object{"inst_id": id, "remain_hp_percent": hp[id]})
	}
	maps.Copy(m.HP, hp)
	if len(m.EnemyHP) == 0 {
		m.Enemy = remaining[0]
	} else {
		m.EnemyHP = remaining
	}
	if alive {
		m.State = 2
		// The client parses goals on End. Reward only collects the chest,
		// which may happen after the next daily reset.
		if m.Stair == mirageStairs(m.Floor) {
			p.advanceDaily("mirage", 1)
		}
	}
	out := p.quests()
	out["deck"], out["state"], out["achievement"] = deck, m.State, p.goals()
	raw, err := json.Marshal(out)
	if err != nil {
		return Reply{14, nil}
	}
	m.Last = &mirageEnd{m.Floor, m.Stair, hp, raw}
	return ok(m.Last.Receipt)
}
