// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/stages"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var enemyRoles = []string{"", "attacker", "defender", "gunner", "supporter"}

type enemyProfile struct {
	HP  int `json:"hp"`
	Atk int `json:"atk"`
	Def int `json:"def"`
}

type cruiseOpponent struct {
	Prefix   string `json:"prefix"`
	Title    string `json:"title"`
	Attr     int    `json:"attr"`
	Rank     int    `json:"rank"`
	Level    int    `json:"level"`
	Overcome int    `json:"overcome"`
}
type cruiseEncounter struct {
	Fuel   int              `json:"fuel"`
	Lineup []cruiseOpponent `json:"lineup"`
}
type cruiseEnemyRules struct {
	Encounters       map[int]cruiseEncounter `json:"encounters"`
	preserveTutorial bool
	RemainingPercent int                     `json:"remaining_percent"`
	Profiles         map[string]enemyProfile `json:"profiles"`
	Beasts           map[string]string       `json:"beast_roles"`
	hunters          map[string]int
}

func (r cruiseEnemyRules) validate() error {
	if r.RemainingPercent < 51 || r.RemainingPercent > 99 {
		return fmt.Errorf("remaining_percent must be 51 to 99")
	}
	if len(r.Profiles) != 4 || r.Beasts == nil {
		return fmt.Errorf("expected four profiles and beast_roles")
	}
	for _, role := range enemyRoles[1:] {
		p := r.Profiles[role]
		if min(p.HP, p.Atk, p.Def) < 1 || max(p.HP, p.Atk, p.Def) > 1000 {
			return fmt.Errorf("invalid %s weights", role)
		}
	}
	for stage, enc := range r.Encounters {
		if stage < 1 || stage > stageCount || enc.Fuel < 1 || enc.Fuel > 1000 || len(enc.Lineup) < 1 || len(enc.Lineup) > 3 {
			return fmt.Errorf("invalid cruise encounter %d", stage)
		}
		for _, u := range enc.Lineup {
			if len(u.Prefix) != 4 || !strings.ContainsAny(u.Prefix[:1], "MC") || strings.Trim(u.Prefix[1:], "0123456789") != "" || u.Title == "" || u.Attr < 1 || u.Attr > 3 || u.Rank < 1 || u.Rank > 5 || u.Level < 1 || u.Level > 30 || u.Overcome < 0 || u.Overcome > 3 {
				return fmt.Errorf("invalid opponent at stage %d", stage)
			}
		}
	}
	for ref, role := range r.Beasts {
		if len(ref) != 4 || ref[0] != 'M' || strings.Trim(ref[1:], "0123456789") != "" || slices.Index(enemyRoles, role) < 1 {
			return fmt.Errorf("invalid beast assignment %q", ref)
		}
	}
	return nil
}

func (r cruiseEnemyRules) profile(m Object) (enemyProfile, error) {
	prefix, _ := m["res_prefix"].(string)
	role, _ := m["role"].(float64)
	id := int(role)
	if strings.HasPrefix(prefix, "C") {
		id = r.hunters[prefix]
	} else if name, ok := r.Beasts[prefix]; ok {
		id = slices.Index(enemyRoles, name)
	}
	if id < 1 || id >= len(enemyRoles) {
		return enemyProfile{}, fmt.Errorf("unknown role for %s", prefix)
	}
	m["role"] = id
	return r.Profiles[enemyRoles[id]], nil
}

// Split in reverse spawn order across all waves. Round to the nearest point,
// with ties going to the later enemy. The first enemy receives everything left.
func enemyPowers(total, count, percent int) ([]int, error) {
	if count < 1 {
		return nil, fmt.Errorf("empty encounter")
	}
	shares := make([]int, count)
	for i := count - 1; i > 0; i-- {
		shares[i] = int((int64(total)*int64(percent) + 50) / 100)
		total -= shares[i]
	}
	if total < 1 {
		return nil, fmt.Errorf("insufficient power for %d enemies", count)
	}
	shares[0] = total
	for i := 1; i < count; i++ {
		if shares[i] <= shares[i-1] {
			return nil, fmt.Errorf("power split ties or decreases at enemy %d", i+1)
		}
	}
	return shares, nil
}

// Monster templates have final stats and no trained skill levels. Scale the
// core stats together, then solve for integer HP with the game's float32
// strength calculation. Leave enough HP resolution to hit every target.
func tuneEnemy(m Object, target int, profile enemyProfile) error {
	stat := func(key string) int {
		v, _ := m[key].(string)
		n, _ := strconv.Atoi(v)
		return n
	}
	rank, _ := m["rank"].(float64)
	hp, atk, def := stat("hp"), stat("atk"), stat("def")
	if rank < 1 || rank > 5 || hp <= 0 || atk <= 0 || def <= 0 {
		return fmt.Errorf("invalid monster stats")
	}
	// Relative weights shape the template before normalization to the
	// allocated power. They never increase the stage budget.
	hp = max(1, (hp*profile.HP+50)/100)
	atk = max(1, (atk*profile.Atk+50)/100)
	def = max(1, (def*profile.Def+50)/100)
	row := map[string]float32{}
	for _, key := range []string{"crt_chance", "crt_dmg", "block_chance", "block_dec_dmg"} {
		row[key] = float32(stat(key))
	}
	power := func(h int) int {
		return int(combatPower(int(rank), [5]int{}, row, float32(h), float32(atk), float32(def)))
	}
	// Before the fixed subtraction, squared strength is proportional
	// to (hp+100)*atk*def, with rank, critical and block stats fixed.
	product := float64(combatProduct(int(rank), row, float32(hp), float32(atk), float32(def)))
	raw := float64(target) + combatPowerOffset
	scale := math.Cbrt(raw * raw / product)
	// Limit the attack and defense increase so one HP changes power
	// by less than a point even for a high-power, low-HP template.
	scale = min(scale, math.Sqrt(raw*float64(hp+100)/product))
	atk = max(1, int(math.Round(float64(atk)*scale)))
	def = max(1, int(math.Round(float64(def)*scale)))
	hp = sort.Search(math.MaxInt32, func(h int) bool { return power(h) >= target })
	if hp < 1 || hp == math.MaxInt32 || power(hp) != target {
		return fmt.Errorf("cannot represent enemy power %d", target)
	}
	m["hp"], m["atk"], m["def"] = strconv.Itoa(hp), strconv.Itoa(atk), strconv.Itoa(def)
	m["power"] = target
	return nil
}

type cruiseSpawn struct {
	ID      string   `json:"_id"`
	Ref     string   `json:"ref_id"`
	Group   int      `json:"group"`
	Delay   int      `json:"next_spawn_ms"`
	Preview []string `json:"show_thumbnail"`
}

func (s *Server) publishStageEnemies(rows []Object, powers []int, rules cruiseEnemyRules, table stages.Table) error {
	var cards []struct {
		ID   string
		Base struct{ Role int }
	}
	if err := json.Unmarshal(s.refs["/reference/GetCard"], &cards); err != nil {
		return err
	}
	rules.hunters = map[string]int{}
	for _, card := range cards {
		rules.hunters["C"+card.ID] = card.Base.Role
	}
	const path = "/reference/GetMonster"
	if err := json.Unmarshal(s.refs[path], &s.monsters); err != nil {
		return err
	}
	s.openingWave = s.waves[stageID(1)]
	for i, total := range powers {
		// Many early templates have zero computed strength. Normalizing
		// them to even one point would multiply the tutorial stats.
		if rules.preserveTutorial && i < 40 {
			continue
		}
		id := stageID(i + 1)
		if err := s.tuneEncounter(id, total, rules); err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		// The assigned stats already include the entire power budget.
		rows[i]["enemy_hp_per"], rows[i]["enemy_atk_per"] = 100, 100
		if i < tutorialLinks {
			rows[stageCount+i]["enemy_hp_per"], rows[stageCount+i]["enemy_atk_per"] = 100, 100
			if err := s.tuneEncounter(guidedID(i+1), total, rules); err != nil {
				return err
			}
		}
	}
	byID := map[string]Object{}
	for _, row := range rows {
		id, _ := row["id"].(string)
		byID[id] = row
	}
	for area, key := range abyssIDs {
		for slot, total := range table.Abyss[key] {
			id := abyssStageID(area, slot)
			row := byID[id]
			if row == nil {
				return fmt.Errorf("missing Abyss stage %s", id)
			}
			if err := s.tuneEncounter(id, total, rules); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
			row["power"], row["enemy_hp_per"], row["enemy_atk_per"] = total, 100, 100
		}
	}
	// Search uses the same stage for many targets. The client applies
	// separate wave percentages issued at battle start.
	for id, tier := range table.Search {
		row := byID[id]
		var enc struct {
			Waves []json.RawMessage `json:"wave_list"`
		}
		if row == nil || json.Unmarshal(s.waves[id], &enc) != nil || len(enc.Waves) != len(tier.Waves) {
			return fmt.Errorf("invalid Search stage %s", id)
		}
		row["power"] = tier.Power
	}
	for id, offer := range s.searches {
		tier, ok := table.Search[offer.Stage]
		if !ok || len(tier.Waves) != len(offer.Boxes) {
			return fmt.Errorf("invalid Search tier for %s", id)
		}
		offer.Power, offer.Waves = tier.Power, tier.Waves
		s.searches[id] = offer
	}
	raw, err := json.Marshal(s.monsters)
	if err != nil {
		return err
	}
	s.refs[path] = raw
	return nil
}

func (s *Server) tuneEncounter(id string, total int, rules cruiseEnemyRules) error {
	var encounter struct {
		Waves   [][]cruiseSpawn `json:"wave_list"`
		Preview []string        `json:"show_thumbnail"`
	}
	if err := json.Unmarshal(s.waves[id], &encounter); err != nil {
		return err
	}
	count := 0
	for _, wave := range encounter.Waves {
		count += len(wave)
	}
	shares, err := enemyPowers(total, count, rules.RemainingPercent)
	if err != nil {
		return err
	}
	refs := map[string]string{}
	next := 0
	for _, wave := range encounter.Waves {
		for i := range wave {
			u := &wave[i]
			var monster Object
			if err := json.Unmarshal(s.monsters[u.Ref], &monster); err != nil {
				return fmt.Errorf("monster %q: %w", u.Ref, err)
			}
			profile, err := rules.profile(monster)
			if err != nil {
				return err
			}
			if err := tuneEnemy(monster, shares[next], profile); err != nil {
				return err
			}
			key := fmt.Sprintf("%s_%02d", id, next+1)
			// Use new references for corrected encounters so previously cached monster
			// rows cannot supply the old portrait or progression fields.
			if strings.HasPrefix(u.Ref, "lineup_") {
				key = u.Ref
			}
			if _, exists := s.monsters[key]; exists && key != u.Ref {
				return fmt.Errorf("duplicate monster ID %q", key)
			}
			monster["_server"], monster["id"], monster["ref_id"] = key, key, key
			raw, err := json.Marshal(monster)
			if err != nil {
				return err
			}
			s.monsters[key] = raw
			refs[u.Ref] = key
			u.Ref = key
			u.Preview = encounter.Preview
			next++
		}
	}
	for i, old := range encounter.Preview {
		if refs[old] == "" {
			return fmt.Errorf("missing preview %q", old)
		}
		encounter.Preview[i] = refs[old]
	}
	s.waves[id], err = json.Marshal(Object{"_id": encounter.Waves, "wave_list": encounter.Waves, "show_thumbnail": encounter.Preview})
	return err
}
