// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"slices"
)

type marketSchedule struct {
	Shop        string
	RandomCount int `json:"random_count"`
	Hours       int `json:"refresh_hours"`
	First       int `json:"first_hour_local"`
	Offers      []struct {
		marketBundle
		Alternate *marketBundle
	}
}

type marketBundle struct {
	Item            string
	Quantity, Price int
	Disabled        bool
	Daily, Shared   int
}

// Keep the generated shop identities and currencies. Publish one schedule
// to both the reference endpoint and the purchase validator.
func (s *Server) configureMarkets(settings []marketSchedule) error {
	if len(settings) != 2 {
		return fmt.Errorf("markets.json: expected Rupee and Mirage schedules")
	}
	var ref map[string]json.RawMessage
	var shops []Object
	if s.stock != nil {
		if err := json.Unmarshal(s.refs["/reference/GetShop"], &ref); err != nil {
			return err
		}
		if err := json.Unmarshal(ref["list"], &shops); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, cfg := range settings {
		id := cfg.Shop
		validHours := cfg.Hours > 0 && cfg.Hours <= 24 && 24%cfg.Hours == 0 && cfg.First >= 0 && cfg.First < cfg.Hours
		if (id != "local_market_rupee" && id != "local_market_mirage") || seen[id] ||
			!validHours || len(cfg.Offers) == 0 || len(cfg.Offers) > 32 {
			return fmt.Errorf("markets.json: invalid schedule for %q", id)
		}
		seen[id] = true
		var pages [2][]marketOffer
		for page := range pages {
			listed := map[string]bool{}
			for pos, slot := range cfg.Offers {
				b := slot.marketBundle
				if page == 1 && slot.Alternate != nil {
					b = *slot.Alternate
				}
				if slot.Alternate != nil && cfg.RandomCount != 0 {
					return fmt.Errorf("markets.json: use one pool for random stock")
				}
				_, known := s.itemPrices[b.Item]
				if b.Item == "" || listed[b.Item] || (s.itemPrices != nil && !known && b.Item != "901") ||
					b.Daily < 0 || b.Shared < 0 || b.Quantity < 1 || b.Quantity > 1000000 ||
					b.Price < 1 || b.Price > 2147483647 || (b.Item == "local_evaluation_request" && !b.Disabled) {
					return fmt.Errorf("markets.json: invalid %s offer %d (%q)", id, pos+1, b.Item)
				}
				if i := slices.Index(refillNames[:], b.Item); i >= 0 && (id != "local_market_rupee" || b.Quantity != refillAmounts[i]) {
					return fmt.Errorf("markets.json: incompatible refill %q", b.Item)
				}
				listed[b.Item] = true
				if b.Disabled {
					continue
				}
				r := marketOffer{Serial: pos + 1, Item: b.Item, Price: b.Price, Qty: b.Quantity, Daily: b.Daily, Shared: b.Shared}
				if b.Item == "901" {
					r.Product, r.Rank = 1, 1
				}
				pages[page] = append(pages[page], r)
			}
		}
		for _, page := range pages {
			if len(page) == 0 || cfg.RandomCount < 0 || cfg.RandomCount > len(page) {
				return fmt.Errorf("markets.json: invalid pool size for %s", id)
			}
		}
		// Standalone balance validation can run without loaded references.
		if s.stock == nil {
			continue
		}
		i := slices.IndexFunc(s.stock, func(v shelf) bool { return v.ID == id })
		j := slices.IndexFunc(shops, func(v Object) bool { return v["id"] == id })
		if i < 0 || j < 0 {
			return fmt.Errorf("missing market %s in references", id)
		}
		shop := &s.stock[i]
		shop.RandomCount = cfg.RandomCount
		shop.Interval = int64(cfg.Hours) * 3600
		shop.Offset = int64(cfg.First) * 3600
		shop.Pages = pages
		shops[j]["refresh_interval"] = shop.Interval
	}
	if s.stock != nil {
		for i := range s.stock {
			s.stock[i].normalizeTickets()
		}
		// Only replace the schedule rows. The client needs reset_price before
		// it can show the paid refresh confirmation.
		rows, err := json.Marshal(shops)
		if err != nil {
			return err
		}
		ref["list"] = rows
		data, err := json.Marshal(ref)
		if err != nil {
			return err
		}
		s.refs["/reference/GetShop"] = data
	}
	return nil
}
