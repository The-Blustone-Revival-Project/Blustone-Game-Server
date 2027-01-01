// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/config/balance"
	"blustone-game-server/internal/stages"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"
)

// A tenth of a percentage point is both one roll in 1,000 and one unit
// of the native guild price multiplier. Never round an operator's input.
type percent struct{ units int }

func (p *percent) UnmarshalJSON(b []byte) error {
	var n float64
	if string(b) == "null" || json.Unmarshal(b, &n) != nil || n < 0 || n > 100 || float64(int(n*10))/10 != n {
		return fmt.Errorf("expected 0 to 100 in tenths, got %s", b)
	}
	p.units = int(n * 10)
	return nil
}

type polishPrice struct {
	Level int      `json:"level"`
	Fee   int      `json:"rupees"`
	Base  *percent `json:"success_percent"`
	Step  *percent `json:"failure_bonus"`
}
type guildTier struct {
	Level     *int     `json:"level"`
	Threshold *int     `json:"minimum_contribution"`
	Fuel      *int     `json:"activity_supply_bonus"`
	Gear      *percent `json:"equipment_upgrade_discount_percent"`
	Gem       *percent `json:"gem_polishing_discount_percent"`
	Training  *percent `json:"training_discount_percent"`
	Dispatch  *percent `json:"dispatch_time_reduction_percent"`
}
type defeatRefunds struct {
	cruiseFuel, abyssFuel, abyssEntry bool
}
type dispatchRules struct {
	MaxRuns      int `json:"max_runs"`
	RunsPerManda int `json:"runs_per_manda"`
}

type economy struct {
	gems        gemGacha
	bannerEnd   int64
	recruitment recruitmentRules
	daily       []dailyGoal
	dispatch    dispatchRules
	slingshot   slingshotRules
	refunds     defeatRefunds
	abyss       [abyssCount]abyssRules
	searchRoute []searchNode
	calendar    loginCalendar
	Bonus       *percent      `json:"bonus_percentage_points"`
	Levels      []polishPrice `json:"levels"`
	tiers       []guildTier
}

func (s *Server) loadBalance() error {
	switch os.Getenv("WORLD_SUPPRESS_QUICK_RANK_UP") {
	case "", "0", "1":
	default:
		return fmt.Errorf("WORLD_SUPPRESS_QUICK_RANK_UP must be 0 or 1")
	}
	var source fs.FS = balance.Defaults
	if dir := os.Getenv("WORLD_BALANCE_DIR"); dir != "" {
		source = os.DirFS(dir)
	}
	if err := s.readBalanceProfile(source, os.Getenv("WORLD_CRUISE_PROFILE")); err != nil {
		return err
	}
	if raw := os.Getenv("WORLD_BANNER_END_UTC"); raw != "" {
		end, err := time.Parse("2006-01-02T15:04:05Z", raw)
		if err != nil || end.Unix() <= 0 {
			return fmt.Errorf("invalid WORLD_BANNER_END_UTC %q", raw)
		}
		s.balance.bannerEnd = end.Unix()
	}
	return nil
}
func (s *Server) readBalance(source fs.FS) error {
	return s.readBalanceProfile(source, "")
}
func (s *Server) readBalanceProfile(source fs.FS, profile string) error {
	var cfg economy
	hash := sha256.New()
	read := func(name string, dst any) error {
		files := source
		if name == "cruise-power.json" && profile != "" && profile != "classic" {
			files = balance.CruiseCurves
			name = "curves/" + profile + ".json"
		}
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		if !json.Valid(raw) {
			return fmt.Errorf("invalid JSON in %s", name)
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(dst); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		hash.Write(raw)
		hash.Write([]byte{0})
		return nil
	}
	if err := read("gem-polishing.json", &cfg); err != nil {
		return err
	}
	if err := read("gem-gacha.json", &cfg.gems); err != nil {
		return err
	}
	if !cfg.gems.valid() {
		return fmt.Errorf("gem-gacha.json requires five positive percentages totaling 100")
	}
	if err := read("guild-benefits.json", &cfg.tiers); err != nil {
		return err
	}
	if err := read("daily-sign-in.json", &cfg.calendar); err != nil {
		return err
	}
	var ranks map[string]birthRule
	if err := read("hunter-ranks.json", &ranks); err != nil {
		return err
	}
	if err := s.applyBirthRanks(ranks); err != nil {
		return err
	}
	if err := read("recruitment.json", &cfg.recruitment); err != nil {
		return err
	}
	if err := cfg.recruitment.validate(s); err != nil {
		return fmt.Errorf("recruitment.json: %w", err)
	}
	if err := read("hunter-search.json", &cfg.searchRoute); err != nil {
		return err
	}
	// Require explicit settings so a missing key cannot silently disable a refund.
	var refunds struct {
		CruiseFuel *bool `json:"cruise_fuel"`
		AbyssFuel  *bool `json:"abyss_fuel"`
		AbyssEntry *bool `json:"abyss_entry"`
	}
	if err := read("defeat-refunds.json", &refunds); err != nil {
		return err
	}
	if refunds.CruiseFuel == nil || refunds.AbyssFuel == nil || refunds.AbyssEntry == nil {
		return fmt.Errorf("defeat-refunds.json: specify cruise_fuel, abyss_fuel and abyss_entry")
	}
	cfg.refunds = defeatRefunds{cruiseFuel: *refunds.CruiseFuel, abyssFuel: *refunds.AbyssFuel, abyssEntry: *refunds.AbyssEntry}
	var schedules []abyssSetting
	if err := read("abyss.json", &schedules); err != nil {
		return err
	}
	if err := cfg.configureAbysses(schedules); err != nil {
		return err
	}
	if err := read("daily-goals.json", &cfg.daily); err != nil {
		return err
	}
	if err := s.publishDaily(cfg.daily); err != nil {
		return err
	}
	var fish fishingRules
	if err := read("fishing.json", &fish); err != nil {
		return err
	}
	if err := s.publishFish(fish); err != nil {
		return err
	}
	var days []int
	if err := read("veteran-days.json", &days); err != nil {
		return err
	}
	if err := read("dispatch.json", &cfg.dispatch); err != nil {
		return err
	}
	if cfg.dispatch.RunsPerManda < 1 || cfg.dispatch.RunsPerManda > 50 {
		return fmt.Errorf("dispatch.json: runs_per_manda must be between 1 and 50")
	}
	if err := s.publishVeteranLevels(days, cfg.dispatch.MaxRuns); err != nil {
		return err
	}
	var icons map[string]string
	if err := read("item-icons.json", &icons); err != nil {
		return err
	}
	if err := s.applyItemIcons(icons); err != nil {
		return err
	}
	if err := read("slingshot.json", &cfg.slingshot); err != nil {
		return err
	}
	if err := s.publishSlingshot(cfg.slingshot); err != nil {
		return err
	}
	var fourth fourthTranscendence
	if err := read("fourth-transcendence.json", &fourth); err != nil {
		return err
	}
	if err := fourth.apply(s); err != nil {
		return err
	}
	var invites inviteRules
	if err := read("fight-club.json", &invites); err != nil {
		return err
	}
	if invites.Cap < 1 || invites.Cap > 2147483647 || invites.Seconds < 1 || invites.Seconds > daySeconds {
		return fmt.Errorf("fight-club.json: invalid invite regeneration settings")
	}
	var markets []marketSchedule
	if err := read("markets.json", &markets); err != nil {
		return err
	}
	var curve cruisePowerCurve
	if err := read("cruise-power.json", &curve); err != nil {
		return err
	}
	powers, err := curve.compile()
	if err != nil {
		return fmt.Errorf("cruise-power.json: %w", err)
	}
	var enemies cruiseEnemyRules
	if err := read("cruise-enemies.json", &enemies); err != nil {
		return err
	}
	if err := enemies.validate(); err != nil {
		return fmt.Errorf("cruise-enemies.json: %w", err)
	}
	var table stages.Table
	if err := read("stage-balance.json", &table); err != nil {
		return err
	}
	if err := table.Validate(); err != nil {
		return fmt.Errorf("stage-balance.json: %w", err)
	}
	s.ruins.floors = table.Mirage
	enemies.preserveTutorial = curve.PreserveTutorial
	if err := s.publishObservedRewards(powers, enemies, table); err != nil {
		return err
	}
	if err := s.configureMarkets(markets); err != nil {
		return err
	}
	if err := cfg.calendar.validate(); err != nil {
		return err
	}
	if cfg.Bonus == nil || len(cfg.Levels) != 14 || len(cfg.tiers) == 0 {
		return fmt.Errorf("incomplete balance configuration")
	}
	var prices, benefits []Object
	for i, p := range cfg.Levels {
		if p.Level != i+2 || p.Fee < 1 || p.Fee > 21474836 || p.Base == nil || p.Step == nil {
			return fmt.Errorf("invalid polish price for destination %d", i+2)
		}
		prices = append(prices, Object{"level": p.Level, "price_type": 2, "price": p.Fee, "possibility": float64(p.Base.units) / 10, "failed_compensation": float64(p.Step.units) / 10, "add_sub_ability": 0})
	}
	for i, g := range cfg.tiers {
		if g.Level == nil || *g.Level != i || g.Threshold == nil || *g.Threshold < 0 || *g.Threshold > 2147483647 || i == 0 && *g.Threshold != 0 || i > 0 && *g.Threshold <= *cfg.tiers[i-1].Threshold || g.Fuel == nil || *g.Fuel < 0 || *g.Fuel > 2147483500 {
			return fmt.Errorf("invalid guild tier %d", i)
		}
		for _, d := range []*percent{g.Gear, g.Gem, g.Training, g.Dispatch} {
			if d == nil || d.units >= 1000 || i == 0 && d.units != 0 {
				return fmt.Errorf("invalid guild discount at level %d", i)
			}
		}
		if g.Dispatch.cost(runSeconds) < 1 {
			return fmt.Errorf("dispatch duration too short at level %d", i)
		}
		for _, p := range cfg.Levels {
			if g.Gem.cost(p.Fee) < 1 {
				return fmt.Errorf("zero polishing cost at guild level %d", i)
			}
		}
		// The misspellings are part of the client protocol.
		row := Object{"level": i, "contribution": *g.Threshold, "equipment_level_up": 1000 - g.Gear.units, "gem_level_up": 1000 - g.Gem.units, "traning": 1000 - g.Training.units, "intrust": 1000 - g.Dispatch.units}
		// The client builds separate Activity Supply icons from optional
		// perks. An explicit zero can display a fuel award of zero.
		if *g.Fuel > 0 {
			row["ap"] = *g.Fuel
		}
		benefits = append(benefits, row)
	}
	if s.Store != nil {
		s.Store.invites = invites
	}
	s.balance = cfg
	s.refs["/reference/GetGemLevelUpPrice"], _ = json.Marshal(prices)
	s.refs["/reference/GetGuildLevelBenefits"], _ = json.Marshal(benefits)
	if s.Log != nil {
		s.Log.Info("balance_loaded", "sha256", fmt.Sprintf("%x", hash.Sum(nil)))
	}
	return nil
}

// Match the client's single-precision multiplication and truncation.
func (d *percent) cost(base int) int {
	if d == nil || d.units == 0 {
		return base
	}
	return int((float32(1000-d.units) / 1000) * float32(base))
}
func (e economy) guild(p *Player) guildTier {
	if p.Guild.Joined > 0 {
		total := p.Guild.totalContribution()
		for i := len(e.tiers) - 1; i >= 0; i-- {
			if total >= *e.tiers[i].Threshold {
				return e.tiers[i]
			}
		}
	}
	return guildTier{}
}

// Balance target only. Sign-in and completing all daily goals are separate awards.
const veteranXPPerFullDay = 40

// Preserve the native titles, benefits and unrelated level tables. The
// configured days describe baseline progress, not an attendance requirement.
func (s *Server) publishVeteranLevels(days []int, maxRuns int) error {
	if maxRuns < 1 || maxRuns > 50 {
		return fmt.Errorf("dispatch.json: max_runs must be between 1 and 50")
	}
	if len(days) != 15 {
		return fmt.Errorf("expected fifteen Veteran thresholds")
	}
	prev := 0
	for _, day := range days {
		if day <= prev || day > (1<<31-1)/veteranXPPerFullDay {
			return fmt.Errorf("invalid Veteran threshold %d", day)
		}
		prev = day
	}
	const path = "/reference/GetLevel"
	raw, ok := s.refs[path]
	if !ok {
		return nil
	} // Balance-only tools can run without generated references.
	var tables map[string]json.RawMessage
	var ranks []map[string]json.RawMessage
	if json.Unmarshal(raw, &tables) != nil || json.Unmarshal(tables["vip"], &ranks) != nil || len(ranks) != 16 {
		return fmt.Errorf("invalid Veteran reference")
	}
	for index, row := range ranks {
		if row == nil {
			return fmt.Errorf("missing Veteran rank %d", index)
		}
		xp := 0
		if index > 0 {
			xp = days[index-1] * veteranXPPerFullDay
		}
		row["min_exp"], _ = json.Marshal(xp)
		// The stock slider reads the current rank's relay benefit before applying the fuel limit.
		var benefits []Object
		if json.Unmarshal(row["benefit"], &benefits) != nil {
			return fmt.Errorf("invalid benefits for rank %d", index)
		}
		matches := 0
		for _, b := range benefits {
			if b["benefit_id"] == "UNLOCK_ENTRUST_RELAY" {
				b["param"] = fmt.Sprint(maxRuns)
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("expected one dispatch benefit for rank %d", index)
		}
		benefits = slices.DeleteFunc(benefits, func(b Object) bool { return b["benefit_id"] == abyssResetBenefit })
		if bonus := abyssBonus(index); bonus > 0 {
			benefits = append(benefits, Object{"benefit_id": abyssResetBenefit, "type": 5, "title": "Abyss Reset", "desc": "", "param": fmt.Sprint(bonus)})
		}
		for key, title := range []string{"Fuel Recharge", "Invitations Recharge", "Rupee Exchange"} {
			if bonus := refillBonus(index); bonus > 0 {
				benefits = append(benefits, Object{"benefit_id": []string{"UPGRADE_NUMBER_AP_CHARGE", "UPGRADE_NUMBER_BP_CHARGE", "UPGRADE_NUMBER_GOLD_EXCHANGE"}[key], "type": 5, "title": title, "desc": "", "param": fmt.Sprint(bonus)})
			}
		}
		row["benefit"], _ = json.Marshal(benefits)
	}
	tables["vip"], _ = json.Marshal(ranks)
	s.refs[path], _ = json.Marshal(tables)
	return nil
}
