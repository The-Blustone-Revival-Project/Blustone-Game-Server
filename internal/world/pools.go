// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"slices"
)

// A nonzero role filters the general catalog. Only seasonal banners add hunters.
var banners = map[string]struct {
	title, sprite string
	role          int
}{
	"christmas": {title: "Christmas"}, "valentine": {title: "Valentine's Day"},
	"spring": {title: "Spring", sprite: "E_SPRING"}, "summer": {title: "Summer"},
	"halloween": {title: "Halloween"}, "new-year": {title: "New Year"},
	"attack": {"Attack", "E_JOB_ATT", 1}, "defense": {"Defense", "E_JOB_DEF", 2},
	"gunner": {"Gunner", "E_JOB_GUN", 3}, "support": {"Support", "E_JOB_SUP", 4},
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
	if r.Never == nil || r.Discovery == nil || r.Banners == nil || r.Active == nil {
		return fmt.Errorf("missing recruitment rules or invalid active banner")
	}
	for i, key := range r.Active {
		if banners[key].title == "" || slices.Contains(r.Active[:i], key) {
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
	for key := range r.Banners {
		if b, ok := banners[key]; !ok || b.role != 0 {
			return fmt.Errorf("invalid seasonal banner %q", key)
		}
	}
	for key, b := range banners {
		if b.role != 0 {
			continue
		}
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
	b, known := banners[banner]
	if banner != "" && !known {
		return nil
	}
	refs := s.catalogRank(rank)
	return slices.DeleteFunc(refs, func(id string) bool {
		if b.role != 0 && s.training.hunters[id].role != b.role {
			return true
		}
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

// Legend 1 is the thirteenth ranked Veteran step. Full rosters defer the gift.
func (s *Server) grantLegendHunter(p *Player, now int64) {
	const vincent = "010"
	if p.VincentGranted || len(p.Cards) >= 100 || len(s.fuel.purchases) <= 13 || p.Supply.veteranXP() < s.fuel.purchases[13].minimum || s.birth[vincent] != 4 {
		return
	}
	p.issue(vincent, s.birth[vincent], 0, now)
	p.VincentGranted = true
}
