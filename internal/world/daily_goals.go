// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"strconv"
)

type dailyGoal struct {
	ID, NPC, Title, Desc, Shortcut, Item string
	Target, Qty, Gold, AP, Honor, Free   int
}

func (s *Server) publishDaily(list []dailyGoal) error {
	allowed := map[string]bool{"areas": true, "challenge": true, "skills": true, "recruit": true, "fish": true, "abyss": true, "mirage": true, "search": true, "fuel": true, "TODAY_QUEST": true}
	rows := []Object{}
	for i, g := range list {
		if !allowed[g.ID] || g.Target < 1 || g.Target > 10000 || g.Title == "" || g.NPC == "" || g.Desc == "" {
			return fmt.Errorf("invalid daily goal %q", g.ID)
		}
		delete(allowed, g.ID)
		for _, v := range []int{g.Qty, g.Gold, g.AP, g.Honor, g.Free} {
			if v < 0 || v > 1000000 {
				return fmt.Errorf("invalid reward for %s", g.ID)
			}
		}
		items := []Object{}
		if g.Item != "" {
			_, ok := s.itemPrices[g.Item]
			if (!ok && s.itemPrices != nil) || g.Qty == 0 {
				return fmt.Errorf("invalid daily item %s", g.Item)
			}
			items = append(items, Object{"ref_id": g.Item, "qty": g.Qty})
		} else if g.Qty != 0 {
			return fmt.Errorf("missing daily item")
		}
		kind, xp := 2, 0
		if g.ID == "TODAY_QUEST" {
			if i != len(list)-1 || g.Target >= len(list) {
				return fmt.Errorf("invalid daily summary")
			}
			kind, xp = 1, dailyVeteranXP
		}
		reward, _ := json.Marshal(Object{"vip_exp": xp, "gold": g.Gold, "ap": g.AP, "bp": 0, "honor": g.Honor, "exp": 0, "free_iap": g.Free, "iap": 0, "item_list": items, "card_list": []Object{}})
		// Reference order starts with Receive Supplies. The client's full list
		// shows higher serials first within each status and type group.
		rows = append(rows, Object{"id": g.ID, "type": kind, "serial": i + 1, "npc_id": g.NPC, "title": g.Title, "desc": g.Desc, "desc_noti": "", "target_val": g.Target, "option_val": 0, "go_to": g.Shortcut, "reward": string(reward)})
	}
	if len(allowed) > 0 {
		return fmt.Errorf("incomplete daily goals")
	}
	s.refs["/dailyquest/GetRefList"], _ = json.Marshal(rows)
	return nil
}

func (p *Player) advanceDaily(id string, n int) {
	if n <= 0 {
		return
	}
	for _, g := range p.daily {
		if g.ID == id {
			if p.Journal.Progress == nil {
				p.Journal.Progress = map[string]int{}
			}
			p.Journal.Progress[id] = min(g.Target, p.Journal.Progress[id]+n)
			return
		}
	}
}

// Send progress in the same object the client parses for the action,
// including the inner result of instant dispatch and Hunter Search.
func (p *Player) withDaily(out Object) Reply {
	out["daily_quest"] = p.dailyRows()
	return ok(out)
}

// Preserve the original settlement, but never replay stale goal state
// after a claim, another action or the local daily reset.
func (p *Player) goalReceipt(raw json.RawMessage) Reply {
	var data map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil || data == nil {
		return reject("unavailable receipt")
	}
	data["daily_quest"], _ = json.Marshal(p.dailyRows())
	if _, present := data["linear_quest"]; present {
		data["linear_quest"], _ = json.Marshal(p.quests()["linear_quest"])
	}
	updated, err := json.Marshal(data)
	if err != nil {
		return reject("unavailable receipt")
	}
	return ok(json.RawMessage(updated))
}

// Both goal views preview the previous bonus count plus one on collection.
// Count distinct paid goals so an uncollected reward is never counted twice.
func (p *Player) collectedDaily() int {
	n := 0
	for _, g := range p.daily {
		if g.ID != "TODAY_QUEST" && p.Journal.Paid[g.ID] {
			n++
		}
	}
	return n
}

func (p *Player) dailyRows() []Object {
	rows := []Object{}
	for _, g := range p.daily {
		value, paid := min(g.Target, p.Journal.Progress[g.ID]), p.Journal.Paid[g.ID]
		if g.ID == "TODAY_QUEST" {
			value, paid = min(g.Target, p.collectedDaily()), p.Journal.SummaryClaimed
			// The client checks only progress when enabling the bonus button.
			if paid {
				value = 0
			}
		}
		flag := 0
		if paid {
			flag = 1
		}
		rows = append(rows, Object{"daily_quest_id": g.ID, "cur_val": value, "is_rewarded": flag})
	}
	return rows
}

func (p *Player) claimDaily(f url.Values) Reply {
	for _, g := range p.daily {
		if g.ID != f.Get("daily_quest_id") || strconv.Itoa(g.Target) != f.Get("target_val") {
			continue
		}
		user := Object{}
		if g.ID == "TODAY_QUEST" {
			if p.Journal.SummaryClaimed {
				out := p.quests()
				out["reward"] = Object{"gold": pair(p.Gold, p.Gold)}
				return ok(out)
			}
			if p.collectedDaily() < g.Target {
				return reject("daily bonus unavailable")
			}
			p.Journal.SummaryClaimed = true
			if p.Supply.PlatformVIP == nil {
				before := p.Supply.veteranXP()
				p.Supply.GoalXP += dailyVeteranXP
				user["vip_exp"] = pair(before, p.Supply.veteranXP())
			}
		} else {
			if p.Journal.Progress[g.ID] < g.Target || p.Journal.Paid[g.ID] {
				return reject("daily goal unavailable")
			}
			if p.Journal.Paid == nil {
				p.Journal.Paid = map[string]bool{}
			}
			p.Journal.Paid[g.ID] = true
		}
		items := []Object{}
		if g.Item != "" {
			for _, it := range p.Items {
				if it.Ref == g.Item && it.Lock == 0 && it.Qty > 2147483647-g.Qty {
					return reject("daily inventory capacity")
				}
			}
			items = append(items, p.grantStack(g.Item, g.Qty))
		}
		for key, d := range map[string]struct {
			balance *int
			amount  int
		}{"ap": {&p.AP, g.AP}, "gold": {&p.Gold, g.Gold}, "honor": {&p.Club.Honor, g.Honor}, "free_iap": {&p.Free, g.Free}} {
			if d.amount == 0 {
				continue
			}
			if *d.balance > 2147483647-d.amount {
				return reject("daily wallet capacity")
			}
			user[key] = pair(*d.balance, *d.balance+d.amount)
			*d.balance += d.amount
		}
		if g.AP > 0 {
			user["ap"].(Object)["ap_charge_time"] = p.chargeTime("ap")
		}
		if g.Free > 0 {
			user["iap"] = p.manda(p.Free - g.Free)
		}
		reward := Object{"user": user, "item": items, "card": []Object{}}
		maps.Copy(reward, user)
		out := p.quests()
		out["reward"], out["achievement"] = reward, p.goals()
		return ok(out)
	}
	return reject("daily goal unavailable")
}
