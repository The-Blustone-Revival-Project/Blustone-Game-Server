// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"maps"
)

// Daily Sign In Supply is the 28-cell login_bonus popup. The Supply Depot's
// attendance, weekly progress and seven-day welcome offers are independent.
type loginReward struct {
	Ref string `json:"ref_id"`
	Qty int    `json:"qty"`
}

type loginCalendar struct {
	Days []struct {
		Day int `json:"day"`
		loginReward
	} `json:"days"`
}

func (c loginCalendar) validate() error {
	if len(c.Days) != 28 {
		return fmt.Errorf("daily sign-in requires 28 days")
	}

	for i, row := range c.Days {
		if row.Day != i+1 || row.Ref == "" || row.Qty < 1 || row.Qty > 1<<31-1 {
			return fmt.Errorf("invalid daily sign-in reward for day %d", i+1)
		}

	}
	return nil
}

func (s *Server) publishLoginCalendar() error {
	c := s.balance.calendar
	for _, day := range c.Days {
		if _, ok := s.itemPrices[day.Ref]; !ok {
			return fmt.Errorf("unknown daily sign-in reward %s on day %d", day.Ref, day.Day)
		}
	}
	supply, err := json.Marshal(supplyReference(c))
	if err != nil {
		return err
	}
	s.refs["/reference/V2_GetSupply"] = supply
	return nil
}

func (r loginReward) reference(day int) Object {
	row := gift{}.reference(day)
	switch r.Ref {
	case "RP1":
		row["gold"] = r.Qty
	case "FMD1":
		row["free_iap"] = r.Qty
	default:
		// The login parser reads a JSON string with ref_id, unlike the
		// attendance parser's id. AP and BP also need item previews here.
		items, _ := json.Marshal([]loginReward{r})
		row["item_list"] = string(items)
	}
	return row
}

func (p *Player) collectLoginReward(r loginReward, now int64) Reply {
	const maxBalance = 1<<31 - 1
	g := gift{}
	bp := 0
	stock := false
	switch r.Ref {
	case "RP1":
		g.gold = r.Qty
	case "FMD1":
		g.free = r.Qty
	case "AP1":
		g.ap = r.Qty
	case "BP1":
		bp = r.Qty
	default:
		for _, item := range p.Items {
			if item.Ref == r.Ref && item.Lock == 0 && item.Qty > maxBalance-r.Qty {
				return reject("login item capacity")
			}
		}
		stock = true
	}
	if p.Gold > maxBalance-g.gold || p.Free > maxBalance-g.free ||
		p.AP > maxBalance-g.ap || p.BP > maxBalance-bp {
		return reject("login balance capacity")
	}

	c := &p.Supply
	beforeVIP := c.veteranXP()
	c.Login++
	c.LoginClaimed = true
	reward := p.collect(g, now)
	if stock {
		reward["item"] = []Object{p.grantStack(r.Ref, r.Qty)}
	}
	user := reward["user"].(Object)
	user["vip_exp"] = pair(beforeVIP, c.veteranXP())
	p.BP += bp
	user["bp"] = pair(p.BP-bp, p.BP)
	// The login callback reads timers inside the corresponding balance pairs.
	user["bp_charge_time"] = p.chargeTime("bp")
	user["bp"].(Object)["bp_charge_time"] = user["bp_charge_time"]
	user["ap"].(Object)["ap_charge_time"] = user["ap_charge_time"]
	out := Object{"reward": reward, "inst": c.bonus()}
	maps.Copy(out, p.quests())
	return ok(out)
}
