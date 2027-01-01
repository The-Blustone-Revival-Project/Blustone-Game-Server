// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/stages"
	"encoding/json"
	"fmt"
	"strings"
)

type seasonPrize struct{ Through, Chips, Manda int }

// Only ranks 1, 186 and 1212 were observed. Bracket edges are provisional.
var seasonPrizes = []seasonPrize{{1, 2500, 800}, {200, 1400, 325}, {2147483647, 800, 175}}

func prizeAt(rank int) seasonPrize {
	for _, r := range seasonPrizes {
		if rank <= r.Through {
			return r
		}
	}
	return seasonPrize{}
}

// Apply the same values to the stock client tables and the validated transactions.
func (s *Server) publishObservedRewards(powers []int, enemies cruiseEnemyRules, table stages.Table) error {
	if s.itemPrices == nil {
		return nil
	}
	var book []struct {
		Role   int    `json:"card_role"`
		Count  int    `json:"target_cnt"`
		Effect string `json:"effect"`
	}
	const bookPath = "/reference/GetCardBook"
	if err := json.Unmarshal(s.refs[bookPath], &book); err != nil {
		return err
	}
	for i, r := range book {
		if r.Role < 0 || r.Role > 4 || r.Count < 0 {
			return fmt.Errorf("invalid hunter book threshold")
		}
		effect := map[string]int{"atk": 0, "def": 0, "hp": 0, "crt_chance": 0, "crt_dmg": 0}
		// The client divides by 10,000 to display a percentage.
		if r.Role > 0 {
			effect[[5]string{"", "crt_dmg", "def", "atk", "hp"}[r.Role]] = r.Count * 10000
		}
		raw, _ := json.Marshal(effect)
		book[i].Effect = string(raw)
	}
	s.refs[bookPath], _ = json.Marshal(book)
	s.refs["/reference/GetGuildContributionReward"], _ = json.Marshal(contributionRefs())
	var battle, items, levels Object
	var stages []Object
	for name, dst := range map[string]any{"GetBattle": &battle, "GetItem": &items, "GetLevel": &levels, "GetStage": &stages} {
		if err := json.Unmarshal(s.refs["/reference/"+name], dst); err != nil {
			return err
		}
	}
	rewards := []Object{}
	from := 1
	for _, r := range seasonPrizes {
		rewards = append(rewards, Object{"min_ranking": from, "max_ranking": r.Through, "honor": r.Chips, "free_iap": r.Manda, "gold": 0, "user_exp": 0, "item_list": []Object{}})
		from = r.Through + 1
	}
	battle["weekly_reward"] = rewards

	for i := range s.stock {
		shop := &s.stock[i]
		if shop.ID != "local_market_secret" || shop.Currency != "LCOIN" {
			continue
		}
		for _, page := range shop.Pages {
			for j, offer := range page {
				switch offer.Item {
				case "local_burning_heart", "local_frozen_heart", "local_sparkling_heart":
					page[j].Price = 799
					page[j].Qty = 1
				}
			}
		}
	}
	offers, _ := items["global_item"].([]any)
	for _, raw := range offers {
		offer, _ := raw.(Object)
		if offer["item_id"] != "local_ap" && offer["item_id"] != "local_bp" {
			continue
		}
		prices := []Object{}
		for payment := 1; payment <= 2; payment++ {
			for i := 1; i <= maxRefills; i++ {
				prices = append(prices, Object{"price_type": payment, "buy_cnt": i, "price": refillPrices[payment]})
			}
		}
		offer["price_list"] = prices
	}
	// The gold popup resolves use type 11, then multiplies effect by provide_qty.
	rupeePrices := []Object{}
	for i := 1; i <= rupeeLimit+16; i++ {
		rupeePrices = append(rupeePrices, Object{"price_type": 1, "buy_cnt": i, "price": refillPrices[1]})
	}
	items["global_item"] = append(offers, Object{"item_id": rupeeID, "buy_limit": rupeeLimit, "provide_qty": 1, "type": 1, "ticket_ref_id": "local_rupee_coupon", "ticket_qty": 1, "price_list": rupeePrices})
	s.traces = map[string]searchOffer{}
	rows, _ := items["item"].([]any)
	for _, raw := range rows {
		row, _ := raw.(Object)
		switch row["id"] {
		case rupeeID:
			row["use_type"], row["effect"] = 11, fmt.Sprint(rupeeAmount)
		case "local_rupee_coupon":
			row["desc"] = "Exchange for 5,000 rupees at the Rupee shop."
		}
		if row["use_type"] != 3.0 {
			continue
		}
		ref, _ := row["effect"].(string)
		id, _ := row["id"].(string)
		rank := s.birth[ref]
		if rank < 1 || rank > 4 || strings.Contains(ref, "_") || isTrainer(ref) {
			continue
		}
		if ref == "009" {
			continue
		}
		qty := 20 << (rank - 1)
		s.traces[id] = searchOffer{CardID: ref, Rank: rank, TraceID: id, Collect: qty}
		row["rank"], row["collect_qty"] = rank, qty
		row["desc"] = fmt.Sprintf("Collect %d traces to recruit this Hunter.", qty)
		if rank == 1 {
			row["sell_price"] = 50
			s.itemPrices[id] = 50
		}
		if offer, ok := s.searches[ref]; ok && offer.TraceID == id {
			offer.Rank, offer.Collect = rank, qty
			s.searches[ref] = offer
		}
	}
	user := make([]Object, teamCap)
	for i, xp := range teamThresholds {
		user[i] = Object{"min_exp": xp}
	}
	levels["user"] = user
	fees, _ := levels["skill"].([]any)
	for _, raw := range fees {
		row, _ := raw.(Object)
		n, _ := row["level"].(float64)
		if n >= 2 && n <= 5 {
			row["gold"] = 100
			row["source_1_ref_id"] = "local_metron_fragment"
			row["source_1_qty"] = 1
		}
	}
	if len(stages) < stageCount+tutorialLinks {
		return fmt.Errorf("missing Cruise stage references")
	}
	for i, power := range powers {
		stages[i]["power"] = power
		if i < tutorialLinks {
			stages[stageCount+i]["power"] = power
		}
	}
	for i, st := range s.stages {
		if st.ID == "n_47_05" {
			pool := []string{"local_skill_metal_low", "local_skill_metal_mid", "local_skill_metal_high", "local_metron_fragment"}
			s.stages[i].Items = pool
			stages[i]["item"] = pool
			if err := s.silentForestArea(); err != nil {
				return err
			}
		}
	}
	for n, enc := range enemies.Encounters {
		idx := n - 1
		stages[idx]["ap_cost"] = enc.Fuel
		s.stages[idx].Cost = enc.Fuel
		if err := s.configureEncounter(stageID(n), enc); err != nil {
			return err
		}
	}
	if err := s.publishStageEnemies(stages, powers, enemies, table); err != nil {
		return err
	}
	for name, src := range map[string]any{"GetBattle": battle, "GetItem": items, "GetLevel": levels, "GetStage": stages} {
		data, err := json.Marshal(src)
		if err != nil {
			return err
		}
		s.refs["/reference/"+name] = data
	}
	return nil
}

// At level one the client has already added one growth increment.
func teddyBaseline(data []byte) ([]byte, error) {
	var cards []json.RawMessage
	if err := json.Unmarshal(data, &cards); err != nil {
		return nil, err
	}
	for i, raw := range cards {
		var key struct{ ID string }
		if err := json.Unmarshal(raw, &key); err != nil {
			return nil, err
		}
		if key.ID != "025" {
			continue
		}
		var c Object
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, err
		}
		rows, _ := c["stat"].([]any)
		for _, v := range rows {
			row, _ := v.(Object)
			if row["rank"] != 2.0 || row["awk_step"] != 0.0 {
				continue
			}
			for k, target := range map[string]int{"hp": 349, "atk": 428, "def": 289} {
				var increment int
				if _, err := fmt.Sscan(fmt.Sprint(row[k+"_up"]), &increment); err != nil {
					return nil, err
				}
				row[k] = fmt.Sprint(target - increment)
			}
			cards[i], _ = json.Marshal(c)
			return json.Marshal(cards)
		}
	}
	return data, nil
}

func (s *Server) silentForestArea() error {
	const areaPath = "/reference/GetArea"
	var areas Object
	if err := json.Unmarshal(s.refs[areaPath], &areas); err != nil {
		return err
	}
	rows, _ := areas["area"].([]any)
	if len(rows) <= 47 {
		return fmt.Errorf("missing Silent Forest")
	}
	region, _ := rows[47].(Object)
	if region["id"] != "Z047" {
		return fmt.Errorf("unexpected Silent Forest region")
	}
	region["title"] = "Deep in the Silent Forest"
	s.refs[areaPath], _ = json.Marshal(areas)
	return nil
}

// The template supplies combat parameters only. Use a private copy for
// each spawn so repeated portraits can have different power and levels.
func (s *Server) configureEncounter(stage string, enc cruiseEncounter) error {
	const monsterPath = "/reference/GetMonster"
	var monsters map[string]json.RawMessage
	if err := json.Unmarshal(s.refs[monsterPath], &monsters); err != nil {
		return err
	}
	var old struct {
		Preview []string `json:"show_thumbnail"`
	}
	if json.Unmarshal(s.waves[stage], &old) != nil || len(old.Preview) == 0 {
		return fmt.Errorf("invalid %s encounter template", stage)
	}
	preview := make([]string, len(enc.Lineup))
	waves := make([][]Object, min(2, len(preview)))
	for i, u := range enc.Lineup {
		id := fmt.Sprintf("lineup_%s_%d_%s_%d_%d_%d", stage, i+1, u.Prefix, u.Rank, u.Level, u.Overcome)
		preview[i] = id
		source, group, delay := old.Preview[0], 0, 1800
		if i == len(preview)-1 {
			source = old.Preview[len(old.Preview)-1]
			group = len(waves) - 1
			delay = 0
		}
		var m Object
		if json.Unmarshal(monsters[source], &m) != nil || m == nil {
			return fmt.Errorf("missing monster %q", source)
		}
		m["_server"], m["id"], m["ref_id"] = id, id, id
		m["title"], m["res_prefix"], m["attr"] = u.Title, u.Prefix, u.Attr
		m["rank"], m["level"], m["overcome"] = u.Rank, u.Level, u.Overcome
		monsters[id], _ = json.Marshal(m)
		waves[group] = append(waves[group], Object{"_id": stage + "_" + id, "ref_id": id, "group": group, "next_spawn_ms": delay, "show_thumbnail": preview})
	}
	s.waves[stage], _ = json.Marshal(Object{"_id": waves, "wave_list": waves, "show_thumbnail": preview})
	s.refs[monsterPath], _ = json.Marshal(monsters)
	return nil
}
