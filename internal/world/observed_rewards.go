// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"strings"
)

type seasonPrize struct{ Through, Chips, Manda int }

// Only ranks 1, 186 and 1212 were observed. Bracket edges are provisional.
var seasonPrizes = []seasonPrize{{1, 2500, 800}, {200, 1400, 325}, {999999, 800, 175}}

func prizeAt(rank int) seasonPrize {
	for _, r := range seasonPrizes {
		if rank <= r.Through {
			return r
		}
	}
	return seasonPrize{}
}

// Apply the same values to the stock client tables and the validated transactions.
func (s *Server) publishObservedRewards() error {
	if s.itemPrices == nil {
		return nil
	}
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
	s.traces = map[string]searchOffer{}
	rows, _ := items["item"].([]any)
	for _, raw := range rows {
		row, _ := raw.(Object)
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
	for i, st := range s.stages {
		if st.ID == "n_47_05" {
			pool := []string{"local_skill_metal_low", "local_skill_metal_mid", "local_skill_metal_high", "local_metron_fragment"}
			s.stages[i].Items = pool
			stages[i]["item"] = pool
		}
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
