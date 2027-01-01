// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
	"strconv"
	"time"
)

type ClubResult struct {
	Target  uint32
	Metrics [10]float64
	Honor   int
	Receipt json.RawMessage
}

type clubTeam struct {
	Refs  []string `json:"refs"`
	Power int      `json:"power"`
}
type clubRecord struct {
	Rank int      `json:"rank"`
	Date string   `json:"date"`
	Team clubTeam `json:"team"`
}

// Keep the formation across reconnects, even if equipment changes mid-battle.
// Missing projection data must not prevent the player from fighting.
func (p *Player) attackTeam(stats hunterStats) *clubTeam {
	var team clubTeam
	for _, id := range p.Club.Attack {
		if id == 0 {
			continue
		}
		c := p.card(id)
		if c == nil {
			return nil
		}
		skin, _ := p.cardView(c)["skin_ref_id"].(string)
		if skin == "" {
			skin = "Default_" + c.Ref
		}
		_, power := stats.projectHunter(*c, skin, p.Mine.Owned, p.Book)
		if power <= 0 {
			return nil
		}
		team.Refs = append(team.Refs, c.Ref)
		team.Power += power
	}
	if len(team.Refs) == 0 {
		return nil
	}
	return &team
}
func (p *Player) clubStart(f url.Values, stats hunterStats) Reply {
	if p.Search.Active != nil || p.dispatchConflict(p.Club.Attack) {
		return reject("attack party unavailable")
	}
	c := &p.Club
	id, valid := clubID(f, "target_pvid")
	if !valid || uint32(id) != p.guildLeader(guilds[c.Next]) || f.Get("bid") != "0" || f.Get("is_revenge") != "0" || f.Get("is_friendship") != "0" || f.Has("deck_info") || p.Battle != nil {
		return reject("invalid Fight Club target or mode")
	}
	if c.Active == 0 {
		if p.BP < 1 {
			return reject("no invitations")
		}
		c.ActiveTeam = p.attackTeam(stats)
		c.Active = uint32(id)
		p.BP--
		p.countEvent("invites_week_used", 1)
	} else if c.Active != uint32(id) {
		return reject("opponent changed")
	}
	return p.combatPreview(c.Next)
}
func (p *Player) combatPreview(index int) Reply {
	return p.preview(p.defender(index, ""))
}
func (p *Player) preview(opponent any) Reply {
	return ok(Object{"user": Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap"), "bp": p.BP, "bp_charge_time": p.chargeTime("bp")}, "arena": Object{"combat_info": opponent}, "refresh_price": clubPrice(), "achievement": []Object{}})
}
func readClubResult(raw string) ([10]float64, bool) {
	var r [10]float64
	var data Object
	if json.Unmarshal([]byte(raw), &data) != nil {
		return r, false
	}
	for i, key := range []string{"is_win", "clear_time", "dead_cnt", "player_total_hp", "player_total_hp_max", "enemy_total_hp", "enemy_total_hp_max", "atk_max", "atk_total", "atk_cnt"} {
		switch v := data[key].(type) {
		case float64:
			r[i] = v
		case bool:
			if i != 0 {
				return r, false
			}
			if v {
				r[i] = 1
			}
		default:
			return r, false
		}
		if r[i] < 0 || r[i] > 9007199254740991 {
			return r, false
		}
	}
	return r, (r[0] == 0 || r[0] == 1) && r[2] <= 5 && r[3] <= r[4] && r[5] <= r[6]
}
func (p *Player) clubComplete(f url.Values, now int64) Reply {
	c := &p.Club
	target, k := clubID(f, "target_pvid")
	metrics, m := readClubResult(f.Get("play_info"))
	revenge := "0"
	if c.Live && (c.Active != 0 && c.Revenge > 0 || c.Active == 0 && c.LastRevenge) {
		revenge = "1"
	}
	if !k || !m || f.Get("is_revenge") != revenge {
		return reject("invalid Fight Club result")
	}
	if c.Active == 0 {
		last := c.Last
		if last != nil && last.Target == uint32(target) && last.Metrics == metrics && last.Honor == c.Honor {
			return p.goalReceipt(last.Receipt)
		}
		return reject("no matching battle")
	}
	if c.Active != uint32(target) {
		return reject("wrong opponent")
	}
	return p.settleClub(metrics, now)
}

func (p *Player) settleClub(metrics [10]float64, now int64) Reply {
	c := &p.Club
	before := c.profile(p.PVID)
	honor := c.Honor
	p.advanceDaily("challenge", 1)
	if metrics[0] == 1 {
		c.Wins++
		p.countEvent("club_attack_wins", 1)
		c.Honor += 10
		c.Rating += 15
	} else {
		c.Losses++
		p.countEvent("club_attack_losses", 1)
		c.Rating = max(0, c.Rating-10)
	}
	after := c.profile(p.PVID)
	diff := Object{}
	for _, key := range []string{"league_level", "win", "lose", "league_win", "rating_point"} {
		diff[key] = pair(before[key].(int), after[key].(int))
	}
	cards := Object{}
	for _, id := range c.Attack {
		if card := p.card(id); card != nil {
			cards[strconv.Itoa(id)] = pair(card.XP, card.XP)
		}
	}
	receipt, err := json.Marshal(Object{"achievement": []Object{}, "user": Object{"battle": diff, "honor": pair(honor, c.Honor)}, "card": cards})
	if err != nil {
		return reject("unavailable receipt")
	}
	c.Last = &ClubResult{c.Active, metrics, c.Honor, receipt}
	if p.contest != nil {
		if e := p.contest.finish(p, metrics[0] == 1, before["rating_point"].(int)); e != nil {
			return p.contest.fail(e)
		}
	} else if metrics[0] == 1 {
		p.practiceDefense(now)
	}
	if c.ActiveTeam != nil {
		p.clubResult = &clubRecord{Rank: c.rank(), Date: time.Unix(now, 0).UTC().Format(time.DateOnly), Team: *c.ActiveTeam}
	}
	c.ActiveTeam = nil
	c.Active = 0
	c.Next = 1 - c.Next
	return p.goalReceipt(c.Last.Receipt)
}

// A defeated local NPC tests the guest's saved defense once in an unranked
// spar. Keep the snapshot independent of later party or leaderboard edits.
func (p *Player) practiceDefense(now int64) {
	c := &p.Club
	rival := p.defender(c.Next, "")
	// Compare the total star counts of the registered formations.
	stars := func(actor *Player) int {
		total := 0
		for _, id := range actor.Club.Defense {
			if card := actor.card(id); card != nil {
				total += card.Rank
			}
		}
		return total
	}
	won := 0
	if stars(p) >= stars(p.localHunter(c.Active)) {
		won = 1
	}
	rival["defense"] = Object{"start_datetime": now, "complete_datetime": now, "is_win": won, "is_friendship": 1, "is_revenge": 0, "delta_rating_point": 0}
	rival["bid"], rival["revenged"], rival["tried_revenge"] = c.Wins, 0, 0
	c.Practice = append([]Object{rival}, c.Practice[:min(len(c.Practice), 19)]...)
}

func (c *Club) defenseList() []Object {
	rows := make([]Object, 0, len(c.Practice))
	for _, row := range c.Practice {
		// First local snapshots put the opponent inside defense. Project
		// them through the guide shape without changing the saved match.
		if old, ok := row["defense"].(Object); ok && old["battle"] != nil && row["battle"] == nil {
			flat := maps.Clone(row)
			match := Object{}
			for k, v := range old {
				switch k {
				case "start_datetime", "complete_datetime", "is_win", "is_friendship", "is_revenge", "delta_rating_point":
					match[k] = v
				default:
					flat[k] = v
				}
			}
			flat["defense"] = match
			row = flat
		}
		rows = append(rows, row)
	}
	return rows
}
