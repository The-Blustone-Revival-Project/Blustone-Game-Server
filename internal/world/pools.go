// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"slices"
)

var bannerTitles = map[string]string{
	"christmas": "Christmas", "valentine": "Valentine's Day", "spring": "Spring",
	"summer": "Summer", "halloween": "Halloween", "lantern": "Lantern", "new-year": "New Year",
}

type recruitmentRules struct {
	FeaturedWeight int                 `json:"featured_weight"`
	Active         []string            `json:"active_banners"`
	Never          []string            `json:"never"`
	Discovery      []string            `json:"after_discovery"`
	Banners        map[string][]string `json:"banners"`
	restricted     map[string]bool
}

func (r *recruitmentRules) validate(s *Server) error {
	if r.FeaturedWeight < 2 || r.FeaturedWeight > 100 {
		return fmt.Errorf("featured_weight must be between 2 and 100")
	}
	if r.Never == nil || r.Discovery == nil || len(r.Banners) != len(bannerTitles) || r.Active == nil {
		return fmt.Errorf("missing recruitment rules or invalid active banner")
	}
	for i, key := range r.Active {
		if bannerTitles[key] == "" || slices.Contains(r.Active[:i], key) {
			return fmt.Errorf("unknown or duplicate active banner %q", key)
		}
	}
	r.restricted = map[string]bool{}
	add := func(ids []string) error {
		for _, id := range ids {
			if len(id) != 3 || id < "001" || id > "899" || id == "009" || r.restricted[id] || (s.birth != nil && (s.birth[id] < 1 || s.birth[id] > 4)) {
				return fmt.Errorf("invalid or duplicate restricted hunter %q", id)
			}
			r.restricted[id] = true
		}
		return nil
	}
	if err := add(r.Never); err != nil {
		return err
	}
	if err := add(r.Discovery); err != nil {
		return err
	}
	for key := range bannerTitles {
		if len(r.Banners[key]) == 0 {
			return fmt.Errorf("missing hunters for %s", key)
		}
		if err := add(r.Banners[key]); err != nil {
			return err
		}
	}
	if s.birth != nil {
		for rank := 1; rank <= 4; rank++ {
			if len(r.pool(s, nil, rank, "")) == 0 {
				return fmt.Errorf("empty general rank %d", rank)
			}
		}
	}
	return nil
}

// An empty banner selects the general pool. Discovery is per save and
// persists through releasing a hunter. Seasonal ownership never unlocks it.
func (r recruitmentRules) pool(s *Server, book map[string]int, rank int, banner string) []string {
	if banner != "" && len(r.Banners[banner]) == 0 {
		return nil
	}
	refs := s.catalogRank(rank)
	return slices.DeleteFunc(refs, func(id string) bool {
		return r.restricted[id] && !slices.Contains(r.Banners[banner], id) &&
			!(book[id] > 0 && slices.Contains(r.Discovery, id))
	})
}

// Weight only the already selected rarity. Other pools keep one entry per hunter.
func (r recruitmentRules) drawPool(s *Server, book map[string]int, rank int, banner string) []string {
	refs := r.pool(s, book, rank, banner)
	for _, id := range r.Banners[banner] {
		if slices.Contains(refs, id) {
			for i := 1; i < r.FeaturedWeight; i++ {
				refs = append(refs, id)
			}
		}
	}
	return refs
}

// Selection tickets always use the unrestricted catalog. Neither discovery
// nor an active banner can add hunters to the menu or authorize redemption.
func (s *Server) selectionPool(rank int) []string {
	return s.balance.recruitment.pool(s, nil, rank, "")
}

func (s *Server) generalPool(p *Player, rank int) []string {
	return s.balance.recruitment.pool(s, p.Book, rank, "")
}
