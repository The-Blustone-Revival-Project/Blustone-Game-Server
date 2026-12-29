// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
	"strconv"
)

type Journal struct {
	WheelDrawn             bool
	Ad                     adVisit
	RecruitDraws           [3]bool
	SummaryClaimed         bool
	Wins                   int
	Day                    int64
	WonToday, DailyClaimed bool
	CruiseGoal             int
	Claimed                map[string]bool
}

type goal struct {
	id, group, npc, title, desc string
	current, target, gold       int
}

func (p *Player) objectives() []goal {
	hunters := 0
	for id := range p.Book {
		if !isTrainer(id) {
			hunters++
		}
	}
	return []goal{
		{"snowfields", "expedition", "N001", "Snowfields scout", "Clear 5 areas in the Snowfields.", len(p.Stars), 5, 200},
		{"company", "hunters", "N007", "New recruits", "Collect 4 different hunters.", hunters, 4, 250},
		{"summit", "expedition", "N008", "Over the pass", "Clear Area 10.", len(p.Stars), 10, 300},
	}
}

func (p *Player) goals() []Object {
	rows := []Object{}
	for _, g := range p.objectives() {
		last := 0
		if p.Journal.Claimed[g.id] {
			last = 1
		}
		rows = append(rows, Object{"id": g.id, "group": g.group, "npc_id": g.npc,
			"inst": Object{"cur_val": min(g.current, g.target), "target_step": 1, "last_step": last},
			"ref":  Object{"title": g.title, "desc": g.desc, "step": 1, "max_step": 1, "target_val": g.target, "gold": g.gold, "ap": 0, "bp": 0, "free_iap": 0, "iap": 0, "item_list": "[]", "card_list": "[]"}})
	}
	return rows
}

func (p *Player) quests() Object {
	current, claimed := 0, 0
	if p.Journal.WonToday {
		current = 1
	}
	if p.Journal.DailyClaimed {
		claimed = 1
	}
	summary, progress := 0, claimed
	if p.Journal.SummaryClaimed {
		// CSRCellAchieveBonus enables Receive on cur_val >= target_val
		// independently of is_rewarded. Retire only the bonus counter.
		summary, progress = 1, 0
	}
	daily := []Object{{"daily_quest_id": "fixture_expedition", "is_rewarded": claimed, "cur_val": current},
		{"daily_quest_id": "TODAY_QUEST", "is_rewarded": summary, "cur_val": progress}}
	linear := []Object{}
	if len(p.Stars) > 0 || p.PreviousCruise != nil {
		linear = append(linear, p.cruiseGoal())
	}
	return Object{"dailyquest_min_stage": "n_01_01", "daily_quest": daily, "linear_quest": linear}
}

const cruiseGoalGold = 7000

// Use the area number as the persistent goal serial. Zero identifies saves
// from before this series, and areaCount+1 means permanently retired.
func (p *Player) initCruiseGoal() {
	if p.Journal.CruiseGoal == 0 {
		p.Journal.CruiseGoal = p.cruiseProgress()/10 + 1
	}
}

func (p *Player) cruiseProgress() int {
	// Test rewinds to stage 400. Unclaimed milestones survive that rewind.
	if p.PreviousCruise != nil {
		return stageCount
	}
	return len(p.Stars)
}

func (p *Player) cruiseGoal() Object {
	serial := p.Journal.CruiseGoal
	id, title, desc, npc, shortcut, gold := "", "", "", "", "", 0
	if serial >= 1 && serial <= areaCount {
		id, title, desc = "cruise_area", "Clear Stage "+strconv.Itoa(serial*10), "You need to do more expeditions!"
		npc, shortcut, gold = "N001", "MISSION_CLEAR", cruiseGoalGold
	} else {
		// The client removes its cached linear goal only on an empty-ID row.
		serial = 0
	}
	target := serial * 10
	reward, _ := json.Marshal(Object{"gold": gold, "vip_exp": 0, "ap": 0, "bp": 0, "exp": 0, "honor": 0, "free_iap": 0, "iap": 0, "item_list": []any{}, "card_list": []any{}})
	return Object{"id": id, "serial": serial, "title": title, "desc": desc, "npc_id": npc, "go_to": shortcut, "target_val": target, "option_val": 0, "cur_val": min(p.cruiseProgress(), target), "reward": string(reward)}
}

func (p *Player) claimGoal(path string, f url.Values) Reply {
	gold := 0
	switch path {
	case "/dailyquest/RequestReward":
		if f.Get("daily_quest_id") == "TODAY_QUEST" {
			if f.Get("target_val") != "1" || !p.Journal.DailyClaimed {
				return reject("daily summary unavailable")
			}
			if p.Journal.SummaryClaimed {
				// A later linear claim can trigger another summary request.
				out := p.quests()
				out["reward"] = Object{"gold": pair(p.Gold, p.Gold)}
				return ok(out)
			}
			p.Journal.SummaryClaimed = true
			gold = 100
			break
		}
		if f.Get("daily_quest_id") != "fixture_expedition" || f.Get("target_val") != "1" || !p.Journal.WonToday || p.Journal.DailyClaimed {
			return reject("daily quest unavailable")
		}
		p.Journal.DailyClaimed = true
		gold = 50
	case "/linearquest/Reward":
		serial := p.Journal.CruiseGoal
		if serial < 1 || serial > areaCount || f.Get("id") != "cruise_area" || f.Get("serial") != strconv.Itoa(serial) || f.Get("target_val") != strconv.Itoa(serial*10) || p.cruiseProgress() < serial*10 {
			return reject("quest unavailable")
		}
		p.Journal.CruiseGoal++
		gold = cruiseGoalGold
	case "/achievement/Reward":
		for _, g := range p.objectives() {
			if g.id != f.Get("achievement_id") || f.Get("target_step") != "1" || p.Journal.Claimed[g.id] || g.current < g.target {
				continue
			}
			if p.Journal.Claimed == nil {
				p.Journal.Claimed = map[string]bool{}
			}
			p.Journal.Claimed[g.id] = true
			gold = g.gold
			break
		}
	}
	if gold <= 0 {
		return reject("goal unavailable")
	}
	// Only changed balances belong in this reward. In this client build
	// CreateAchievementReward also passes a non-null BP field to SyncAP.
	before := p.Gold
	p.Gold += gold
	u := Object{"gold": pair(before, p.Gold)}
	out := p.quests()
	out["reward"] = Object{"user": u, "gold": u["gold"], "item": []Object{}, "card": []Object{}}
	goals := p.goals()
	out["achievement"] = goals
	// Keep the reward and its newly claimed goal in the same result. The
	// individual goal parser expects id, inst and ref together.
	if path == "/achievement/Reward" {
		for _, row := range goals {
			if row["id"] == f.Get("achievement_id") {
				maps.Copy(out, row)
				break
			}
		}
	}
	return ok(out)
}
