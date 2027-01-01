// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/content"
	"blustone-game-server/internal/diagnostics"
	"blustone-game-server/internal/npc"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Server shares immutable reference tables across requests. Player state
// lives exclusively in Store. Load must finish before serving the first call.
type Server struct {
	fightEvent    *fightBanner
	posters       []content.NewsPoster
	balance       economy
	abysses       [abyssCount]abyssMap
	fuel          fuelBenefits
	blitz         blitzRules
	gear          equipmentPrices
	training      trainingCatalog
	traces        map[string]searchOffer
	searches      map[string]searchOffer
	searchTargets map[string]bool
	strength      hunterStats
	birth         map[string]int
	itemPrices    map[string]int
	rewards       struct {
		Chests []Chest `json:"achieve_reward"`
	}
	Store           *Store
	quizLayoutReady bool
	Validate        Validate
	Log             *slog.Logger
	refs            map[string]json.RawMessage
	waves           map[string]json.RawMessage
	monsters        map[string]json.RawMessage
	openingWave     json.RawMessage
	catalog         map[string]bool
	episodes        episodeCatalog
	stages          []Stage
	village         Village
	stock           []shelf
	ruins           mirageRef
}

// Load checks ownership against the pinned route catalog, then resolves the
// tables needed by those handlers. Refuse an incomplete or mismatched data set.
func (s *Server) Load(catalog, root string) error {
	var c struct {
		Operations []struct{ Path, Responsibility string }
	}
	raw, err := os.ReadFile(catalog)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	s.posters = content.NewsPosters(root)
	s.catalog = map[string]bool{}
	// Transport's route catalog assigns these mixed routes to game.
	// Their effects are on the local play data only.
	mixed := map[string]bool{"/world/UpdateReviewState": false, "/world/WatchAd": false, "/world/FinishAd": false}
	for _, op := range c.Operations {
		if _, found := mixed[op.Path]; found && op.Responsibility == "mixed_unresolved" {
			mixed[op.Path] = true
		}
		if op.Responsibility == "blustone_game" {
			s.catalog[op.Path] = true
		}
	}
	if len(s.catalog) != 226 {
		return errors.New("wrong guide version")
	}
	for path, present := range mixed {
		if !present {
			return errors.New("missing mixed route")
		}
		s.catalog[path] = true
	}
	// Optional compatibility report for the supplied diagnostic client.
	// A missing report must not advertise a popup with unknown controls.
	if gate, err := os.ReadFile(filepath.Join(root, "QuizLayout.json")); err == nil {
		if json.Unmarshal(gate, &s.quizLayoutReady) != nil {
			return errors.New("invalid Supply quiz layout report")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	s.refs = map[string]json.RawMessage{}
	raw, err = os.ReadFile(filepath.Join(root, "SearchTerms.json"))
	if err != nil || json.Unmarshal(raw, &s.searches) != nil || len(s.searches) == 0 {
		return errors.New("missing Search offers")
	}
	for name, target := range map[string]any{"Fishing": &s.village.Fishing, "Blitz": &s.blitz.raw, "Explore": &s.village.Explore, "episodes": &s.episodes, "stock": &s.stock, "mirage": &s.ruins} {
		data, e := os.ReadFile(filepath.Join(root, name+".json"))
		if e != nil || json.Unmarshal(data, target) != nil {
			return fmt.Errorf("missing %s", name)
		}
	}
	for path := range s.catalog {
		if !strings.HasPrefix(path, "/reference/") && path != "/dailyquest/GetRefList" {
			continue
		}
		name := filepath.Base(path)
		switch name {
		case "GetGemLevelUpPrice", "GetGuildLevelBenefits", "GetRefList":
			continue // Published from the same settings as gameplay.
		case "GetScenario", "GetDialog":
			continue // Linked rows are generated from the same in-process catalog.
		case "V2_GetSupply":
			continue // Build after loading the calendar and item catalog.
		case "GetExtra", "GetCardChain":
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, name+".json"))
		if err != nil || !json.Valid(data) || !s.catalog[path] {
			return fmt.Errorf("invalid reference %s", name)
		}
		if name == "GetMileageGemGacha" {
			data, err = gemMileageReference(data)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		if name == "GetCard" || name == "GetItem" {
			data, err = filterAwakenedAliases(name, data)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		if name == "GetTargetStageMonster" {
			if err = json.Unmarshal(data, &s.waves); err != nil {
				return err
			}
		} else {
			s.refs[path] = data
			if name == "GetCard" {
				data, err = teddyBaseline(data)
				if err != nil {
					return err
				}
				s.refs[path] = data
				if s.Store != nil {
					var cards []struct {
						ID   string
						Base struct{ Name string }
					}
					if err = json.Unmarshal(data, &cards); err != nil {
						return err
					}
					s.Store.hunterNames = map[string]string{}
					for _, card := range cards {
						if card.Base.Name != "" {
							s.Store.hunterNames[card.ID] = card.Base.Name
						}
					}
				}
			}
			if name == "GetSkinRef" {
				s.refs[path], err = priceOutfits(data)
				if err != nil {
					return err
				}
			}
			if name == "GetItem" {
				if !validRefillCatalog(data) {
					return errors.New("invalid refill catalog")
				}
				var catalog struct {
					Item []struct {
						ID      string
						Price   int `json:"sell_price"`
						Name    string
						UseType int `json:"use_type"`
					}
				}
				if json.Unmarshal(data, &catalog) != nil || len(catalog.Item) == 0 {
					return errors.New("invalid item catalog")
				}
				s.itemPrices = make(map[string]int, len(catalog.Item))
				eligible := map[string]string{}
				for _, r := range catalog.Item {
					if _, dup := s.itemPrices[r.ID]; dup || r.ID == "" || r.Price < 0 {
						return errors.New("invalid item price")
					}
					s.itemPrices[r.ID] = r.Price
					// Shop buttons, PV XP and separately opened boxes cannot be stacked.
					switch r.ID {
					case "local_ap", "local_bp", "VIP1", "AP1", "FMD1", "GC6":
						continue
					}
					// Fish need catch records, trainers are cards, and GC6 is a single quest gift.
					if !isTrainer(r.ID) && r.UseType != 17 && r.UseType != 30 && r.Name != "" {
						eligible[r.ID] = r.Name
					}
				}
				if s.Store != nil {
					s.Store.supplyItems = eligible
				}
			}
			if name == "GetArea" {
				if json.Unmarshal(data, &s.rewards) != nil || len(s.rewards.Chests) != (areaCount+abyssCount)*3 {
					return errors.New("invalid chest data")
				}
			}
			if name == "GetStage" {
				if err = json.Unmarshal(data, &s.stages); err != nil || len(s.stages) < stageCount {
					return errors.New("invalid stage data")
				}
				for i, st := range s.stages[:stageCount] {
					if st.ID != stageID(i+1) || st.Cost <= 0 {
						return errors.New("wrong expedition stage")
					}
				}
			}
		}
	}
	if len(s.stages) < stageCount || len(s.rewards.Chests) != 3*(areaCount+abyssCount) {
		return errors.New("missing expedition data")
	}
	if err = s.loadBalance(); err != nil {
		return err
	}
	for _, gifts := range [][]gift{welcome[:], summitPool[:], wheel[:], {regular, weekly}} {
		for _, g := range gifts {
			if g.hunter != "" && s.strength[hunterRank{g.hunter, g.rank(s.birth)}] == nil {
				return fmt.Errorf("missing hunter stats for gift %s at rank %d", g.hunter, g.rank(s.birth))
			}
		}
	}
	if err := s.linkStories(root); err != nil {
		return err
	}
	if s.fuel, err = loadFuelBenefits(s.refs); err != nil {
		return err
	}
	if err := s.training.load(s.refs, s.itemPrices); err != nil {
		return err
	}
	// Role metadata is available only after the training catalog loads.
	for _, key := range s.balance.recruitment.Active {
		if banners[key].role == 0 {
			continue
		}
		for rank := 1; rank <= 4; rank++ {
			if len(s.balance.recruitment.pool(s, nil, rank, key)) == 0 {
				return fmt.Errorf("empty %s recruitment rank %d", key, rank)
			}
		}
	}
	if s.Store != nil {
		s.Store.skillRules = s.training.hunters
		s.Store.birth = s.birth
	}
	if err := s.training.advanced.load(s); err != nil {
		return err
	}
	if !s.gear.load(s.refs, s.itemPrices) {
		return errors.New("invalid equipment prices")
	}

	if err := s.blitz.load(s); err != nil {
		return err
	}
	if !s.ruins.valid(s) {
		return errors.New("invalid Mirage references")
	}
	if err = s.publishLoginCalendar(); err != nil {
		return err
	}
	for _, chapter := range s.episodes.Chapters {
		for _, item := range chapter.Items {
			if _, exists := s.itemPrices[item.Ref]; !exists || item.Qty <= 0 {
				return fmt.Errorf("invalid reward for %s", chapter.ID)
			}
		}
	}
	for _, offer := range s.searches {
		if !offer.valid(s) {
			return errors.New("invalid Search terms")
		}
	}
	if err := s.loadMaps(); err != nil {
		return err
	}
	if err := s.loadSearchMap(); err != nil {
		return err
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if !s.catalog[path] || r.Method != "POST" {
		diagnostics.UnknownGame(r)
		http.Error(w, "unknown game operation", 501)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	diagnostics.Game(r, path)
	diagnostics.Annotate(r, "form")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if r.URL.RawQuery != "" || r.ParseForm() != nil {
		http.Error(w, "bad form", 400)
		return
	}
	reply := s.handle(r)
	// Rejection text is supplied by fixed game rules. Only log a bounded
	// category. Never log the form, credentials or an arbitrary reply.
	code := reply.Code
	if code == 0 {
		code = 14
	}
	diagnostics.Annotate(r, "reply", "result_code", code)
	if reply.Code == 2001 {
		if obj, ok := reply.Data.(Object); ok {
			if reason, ok := obj["error"].(string); ok && len(reason) <= 100 {
				diagnostics.Annotate(r, "rejected", "reason", reason)
			}
		}
	}
	if reply.Code == 0 {
		w.WriteHeader(501)
		reply = Reply{14, Object{"error": "fixture_endpoint_not_implemented"}}
	}
	_ = json.NewEncoder(w).Encode(reply)
}
func (s *Server) handle(r *http.Request) Reply {
	f := r.PostForm
	for _, v := range f {
		if len(v) != 1 {
			return reject("ambiguous field")
		}
	}
	id, err := strconv.ParseUint(f.Get("pvid"), 10, 32)
	otp := f.Get("otp")
	if !f.Has("otp") && r.URL.Path == equipmentPromotion && equipmentBinding(r.Context()) == "" {
		diagnostics.Annotate(r, "validation", "failure", "missing_session_binding")
	}
	omitted := !f.Has("otp") && r.URL.Path == equipmentPromotion && equipmentBinding(r.Context()) != ""
	if err != nil || id == 0 || (otp == "" && !omitted) || len(otp) > 255 || f.Get("app_code") != "_SR" {
		return Reply{3, nil}
	}
	ctx := r.Context()
	if r.URL.Path == "/world/GetUserDetail" {
		var ids []uint32
		raw := f.Get("list")
		if len(raw) <= 32768 && json.Unmarshal([]byte(raw), &ids) == nil && len(ids) > 0 && len(ids) <= 50 && !slices.Contains(ids, 0) {
			ctx = context.WithValue(ctx, requestedProfiles{}, ids)
		}
	}
	switch r.URL.Path {
	case "/dailyquest/RequestReward":
		if f.Get("daily_quest_id") == "TODAY_QUEST" {
			ctx = context.WithValue(ctx, veteranCreditSource{}, "goals")
		}
	case "/supply/LoginBonusReward":
		ctx = context.WithValue(ctx, veteranCreditSource{}, "login")
	case "/world/GetIapMainIcon", "/shop/IAPAchieveReward":
		if f.Get("market") == probeMarket {
			mode := "status"
			if r.URL.Path == "/world/GetIapMainIcon" {
				mode = "issue"
			}
			ctx = context.WithValue(ctx, privateOffer{}, mode)
		}
	case "/lobby/GetItemInven", "/world/RefreshInven":
		ctx = context.WithValue(ctx, privateMail{}, true)
	case "/arena/BattleStart":
		if f.Get("is_friendship") == "1" {
			ctx = context.WithValue(ctx, privateContacts{}, true)
		}
	case "/mirage/GetFriendInfo", "/arena/GetFriendRankList", "/world/GetFriendlyBattleInfo", "/world/GetFriendMissionRecord", "/abyss/GetHelperList", "/abyss/Start", "/explore/Begin":
		ctx = context.WithValue(ctx, privateContacts{}, true)
	}
	// Drain every in-flight validation and save before erasing. Later
	// requests must validate against PV after the account was revoked.
	s.Store.sessions.RLock()
	defer s.Store.sessions.RUnlock()
	started := time.Now()
	who, err := s.Validate(ctx, uint32(id), otp)
	diagnostics.Annotate(r, "validation", "validation_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		diagnostics.Annotate(r, "validation", "failure", "pv_unavailable")
	} else if !who.Valid {
		diagnostics.Annotate(r, "validation", "failure", "invalid_credential")
	}
	if err != nil {
		return Reply{6, nil}
	}
	if !who.Valid {
		return Reply{3, nil}
	}
	if who.VIP != nil {
		if f.Get("market") == probeMarket || r.URL.Path == "/world/UseVIPTicket" {
			return reject("laboratory only")
		}
		switch r.URL.Path {
		case "/world/GetUserDetail", "/world/GetFriendMissionRecord":
			err = s.Store.loadPeers(ctx, &who, r.URL.Path, f.Get("list"))
		case "/explore/Begin", "/abyss/Start":
			// Read only the selected friend's save before apply takes SQLite's sole connection.
			if peer, accepted := helperID(f.Get("friend_pvid"), who); accepted {
				err = s.Store.loadPeer(ctx, &who, peer, true)
			}
		}
		if err != nil {
			diagnostics.Annotate(r, "friend_lookup", "failure", "friend_lookup")
			return Reply{6, nil}
		}
	}
	if who.PVID != uint32(id) {
		return Reply{6, nil}
	}
	path := r.URL.Path

	if path == "/reference/GetMonster" {
		// A normal encounter needs only its requested rows. Preserve the
		// full catalog for empty lists and older request formats.
		var ids []string
		if json.Unmarshal([]byte(f.Get("list")), &ids) == nil && len(ids) > 0 {
			rows := map[string]json.RawMessage{}
			for _, id := range ids {
				if s.monsters[id] == nil {
					return ok(s.refs[path])
				}
				rows[id] = s.monsters[id]
			}
			return ok(rows)
		}
	}
	if raw, okRef := s.refs[path]; okRef {
		return ok(raw)
	}
	if path == "/reference/GetTargetStageMonster" {
		stage := f.Get("stage_id")
		wave, exists := s.waves[stage]
		// The opening episode supplies its actors locally and has no map
		// stage. Only the bootstrap M001 reference is requested in this case.
		if f.Has("stage_id") && stage == "" {
			return ok(Object{"M001": s.openingWave})
		}
		if !exists {
			if s.Log != nil {
				s.Log.Info("stage_not_in_catalog", "stage_length", len(stage))
			}
			return reject("unknown stage")
		}
		return ok(Object{stage: wave, "M001": wave})
	}
	started = time.Now()
	if s.Store.clubReads != nil && (path == "/arena/GetGlobalRankList" || path == "/arena/GetMyRank" || path == "/arena/PrevSeasonRanking" || path == "/arena/GetFriendRankList") {
		if reply, handled := s.Store.clubRead(r.Context(), who, path, f); handled {
			return reply
		}
	}
	var draws recruitmentBatch
	var polishing polishBatch
	result, err := s.Store.apply(withAction(r.Context(), path, f), who.PVID, func(p *Player, now int64) Reply {
		p.daily = s.balance.daily
		p.Supply.PlatformVIP = who.VIP
		switch path {
		case "/lobby/Enter", "/lobby/GetNotiInfo", "/supply/RefreshSpecialList":
			s.offerLegendHunter(p)
		}
		p.refillAllowance = refillLimit + fuelBonus(s.fuel.purchases, p.Supply.veteranXP())
		p.ProfileCountry = who.Country
		p.Supply.Clock = who.Clock
		p.Supply.LastOffset = p.Supply.localTime(0)
		if who.Clock != nil && !who.Clock.valid(now) && (path == "/reference/GetExtra" || path == "/lobby/V2_GetSupplyInst" || strings.HasPrefix(path, "/supply/") || path == "/mirage/GetInfo") {
			// A context fetched just before a day boundary may already be stale.
			// Never fall back to a different clock for an authenticated claim.
			return Reply{6, nil}
		}
		if today := p.Supply.rewardDay(now); today > p.Journal.Day {
			p.Journal.Day = today
			p.Journal.BannerDraws = nil
			p.Journal.WheelDrawn = false
			p.Journal.Ad = adVisit{}
			p.Refills = refillCounts{}
			p.Fishing.Purchases = 0
			p.Journal.Wins = 0
			p.Journal.Progress = nil
			p.Journal.Paid = nil
			p.Journal.SummaryClaimed = false
		}
		if p.cruiseProgress() >= 30 && p.Supply.BoxID == 0 {
			p.Supply.BoxID = p.NextID
			p.NextID++
			p.Supply.BoxExpires = now + 7*daySeconds
		}
		// The grant and receipt commit together, including after a lost PV reply.
		if ctx.Value(privateMail{}) == true && who.WelcomeFuel != nil && *who.WelcomeFuel && !p.WelcomeFuelDelivered {
			p.grantStack("local_ap_coupon", 1)
			p.WelcomeFuelDelivered = true
		}
		if a := p.contest; a != nil {
			if p.Club.Season == 0 && (!p.done(0, 5) || !p.rollSeason(now, who.Name)) {
				return reject("Fight Club unavailable")
			}
			if !p.Club.Live || p.Club.Season != a.season || p.Club.Active != 0 || strings.HasPrefix(path, "/arena/") || path == "/world/GetFriendlyBattleInfo" || path == "/world/SetDeck" || path == "/lobby/Enter" || path == "/lobby/GetNotiInfo" {
				if e := a.roll(); e != nil {
					return a.fail(e)
				}
				if e := a.prepare(p, who.Name, path, s.strength); e != nil {
					return a.fail(e)
				}
			}
		} else if p.Club.Season != 0 && !p.rollSeason(now, who.Name) {
			return reject("invalid season clock")
		}
		if p.Abyss.Active != nil {
			switch path {
			case "/arena/BattleStart", "/world/SetDeck", "/mission/Start", "/explore/Begin", "/explore/Entrust", "/gym/LevelUp", "/gym/RankUp", "/gym/SkillUp", "/gym/MultiSkillUp", "/card_handler/LevelUpEquipment", "/card_handler/RankUpEquipment":
				return reject("Abyss battle active")
			}
		}
		if p.contest != nil && (strings.HasPrefix(path, "/arena/") || path == "/world/GetFriendlyBattleInfo") {
			return p.contest.serve(p, who, path, f, s.strength)
		}
		switch path {
		case "/arena/BattleStart":
			if f.Get("is_friendship") == "1" {
				return p.friendProgress(path, who, f)
			}
		case "/mirage/GetFriendInfo", "/arena/GetFriendRankList", "/world/GetFriendlyBattleInfo", "/world/GetFriendMissionRecord":
			return p.friendProgress(path, who, f)
		}
		if strings.HasPrefix(path, "/mirage/") && p.cruiseProgress() >= 25 {
			return s.ruins.handle(p, path, f, now, s.strength)
		}
		if strings.HasPrefix(path, "/arena/") {
			return p.arena(who.Name, path, f, now, s.strength)
		}
		if p.Guild.Joined > 0 {
			if !s.advanceBlitz(p, now) {
				return reject("invalid Blitz registration")
			}
		}
		if strings.HasPrefix(path, "/gvg/") {
			return s.blitzRequest(p, who.Name, path, f, now)
		}
		if path == "/tuto/Clear" && s.Log != nil {
			kind, k := number(f, "type")
			step, n := number(f, "step")
			if k && n && kind < 50 && step < 30 {
				diagnostics.Annotate(r, "tutorial", "tutorial_type", kind, "tutorial_step", step)
			}
		}
		switch path {
		case "/lobby/GetGemInven", "/lobby/GetGemGachaInfo", "/gem/DailyFreeGacha", "/gem/PaidGacha", "/gem/MileageGacha", "/gem/Sell", "/card_handler/EquipGem":
			return p.jewels(path, f, now, s.balance.gems, rand.IntN)
		case "/gem/LevelUp":
			if p.Supply.rewardDay(now) < p.Mine.Day || !p.done(49, 0) {
				return reject("Jewel Mine unavailable")
			}
			return s.balance.polish(p, f, &polishing, rollPolish)
		case "/lobby/GetAbyss", "/abyss/Start", "/abyss/Complete", "/abyss/Reset":
			return s.excavate(p, path, f, now, who)
		case "/gym/SkillUp", "/gym/MultiSkillUp":
			return s.training.skill(p, path, f)
		case "/gym/RankUpBundle":
			return s.training.groupTraining(p, f, s.strength)
		case "/gym/Overcome", "/gym/Awaken", "/gym/AwakenOvercome":
			return s.advancedTraining(p, path, f)
		case "/gym/LevelUp", "/gym/RankUp":
			if f.Get("is_tuto") == "1" {
				return p.lesson(path, f)
			}
			return s.training.train(p, path, f, s.strength, s.balance.guild(p).Training)
		case "/gacha_period/GetInst", "/shop/GetGachaEventRef2", "/shop/GachaEvent", "/gacha_period/DrawGacha", "/skin/Gacha":
			if path == "/shop/GachaEvent" {
				count := recruitOption(f, "cnt", 11)
				diagnostics.Annotate(r, "recruitment",
					"draw_count", count,
					"draw_bonus", recruitOption(f, "bonus_level", 3),
					"draw_over_capacity", !p.canRecruit(count, false),
					"draw_blocked_by_reveal", f.Get("cnt") == "11" && p.ViewingBundleResults)
			}
			return s.campaign(p, path, f, now, &draws)
		case "/lobby/V2_GetSupplyInst", "/supply/Refresh", "/supply/ActivityReward", "/supply/LoginBonusNewbieReward", "/supply/AttendReward", "/supply/AttendProgressReward", "/supply/LoginBonusReward", "/supply/RefreshSpecialList", "/supply/SpecialListReward":
			reply := s.supply(p, path, f, now)
			// Check the calendar and inventory before crediting PV. Only a
			// successful daily claim from an integrated world needs this call.
			if path == "/supply/LoginBonusReward" && reply.Code == 1 && who.VIP != nil {
				if who.creditVeteran == nil {
					return Reply{6, nil}
				}
				receipt, e := who.creditVeteran(ctx, now)
				if errors.Is(e, invalidLogin) {
					return Reply{3, nil}
				}
				if e != nil {
					return Reply{6, nil}
				}
				reply.Data.(Object)["reward"].(Object)["user"].(Object)["vip_exp"] = receipt
			}
			return reply
		case "/dailyquest/RequestReward":
			paid := p.Journal.SummaryClaimed
			reply := p.claimDaily(f)
			if reply.Code == 1 && !paid && p.Journal.SummaryClaimed && who.VIP != nil {
				if who.creditVeteran == nil {
					return Reply{6, nil}
				}
				receipt, e := who.creditVeteran(ctx, now)
				if errors.Is(e, invalidLogin) {
					return Reply{3, nil}
				}
				if e != nil {
					return Reply{6, nil}
				}
				reward := reply.Data.(Object)["reward"].(Object)
				reward["vip_exp"] = receipt
				reward["user"].(Object)["vip_exp"] = receipt
			}
			return reply
		case "/shop/GachaSpecificList":
			return ok(s.selectionPool(3))
		case "/shop/GachaPremium":
			if !p.done(2, 1) {
				return p.guidedRecruit(f, now, &draws)
			}
			// Compare result-screen requests with initial pulls without logging
			// raw form values, credentials or inventory instance IDs.
			count := recruitOption(f, "cnt", 11)
			ticket, _ := number(f, "item_inst_id")
			diagnostics.Annotate(r, "recruitment",
				"draw_count", count,
				"draw_blocked_by_reveal", count == 11 && p.ViewingBundleResults,
				"draw_type", recruitOption(f, "gacha_type", 8),
				"draw_bonus", recruitOption(f, "bonus_level", 3),
				"draw_payment", p.recruitmentPayment(f),
				"draw_over_capacity", (count == 1 || count == 11) && !p.canRecruit(count, ticket != 0),
				"draw_in_battle", p.Battle != nil)
			return s.recruit(p, f, now, &draws)
		case "/shop/RewardGachaMileage":
			return p.claimMileage(f)
		case "/shop/PieceExchange":
			return s.exchange(p, f, now, false)
		case "/world/ReportCombatAbusing":
			return p.reportCombat(f.Get("log"))
		case "/tuto/Reset":
			return p.resetPrologue(f)
		case "/tuto/Clear":
			if f.Get("type") == "37" && f.Get("step") == "1" {
				return s.exchange(p, f, now, true)
			}
			return s.acknowledge(p, f, now)
		case "/explore/GetInst", "/abyss/GetHelperList", "/explore/Begin", "/explore/End", "/explore/Retry", "/explore/Reset", "/explore/Entrust", "/explore/Reward":
			return s.search(p, path, f, now, who)
		case "/lobby/GetFrontbanner":
			return s.events(p, now)
		case "/world/RefreshInven":
			return p.refreshInventory(f, s.itemPrices)
		case "/world/UseItem":
			if f.Has("target_ref_id") {
				return s.selectRecruit(p, f, now, &draws)
			}
			return s.advanceWithTicket(p, f)
		case "/world/UseVIPTicket":
			return p.giftVeteranTicket(f)
		case "/world/RefreshPMKey", "/world/ConfirmPMKey":
			return p.supplyQuiz(path, f, now)
		case "/world/WatchAd", "/world/FinishAd":
			return p.localAd(path, f, now)
		case "/roulette/GetReference", "/roulette/GetInstance", "/roulette/DrawRoulette":
			return p.roulette(path, f, now)
		case "/lobby/Enter":
			if recovery := s.recoverBattles(p, now); recovery.Code != 1 {
				return recovery
			}
			out := p.lobby(who)
			out["web_event"] = s.villageEvents(now)
			out["gacha_specific"] = s.selectionPool(3)
			out["gacha_specific_only_4"] = s.selectionPool(4)
			if p.dispatchActive() {
				out["entrust"] = p.Dispatch.view(now)
			}
			if p.ReviewPrompt == "none" && now >= p.ReviewAfter {
				out["reviewed"] = 0
			}
			out["special"] = p.inboxRows(now)
			// Supply requires RECT_GOLD/TX_QUIZ_T2 in every supported layout.
			// Enter has no locale parameter. Never open a missing view.
			out["pm_key"] = ""
			if s.quizLayoutReady {
				out["pm_key"] = p.quizDigits()
			}
			return ok(out)
		case "/shop/SellItem":
			return p.sellItem(f, s.itemPrices)
		case "/shop/SellCard":
			return s.release(p, f)
		case "/shop/GachaGeneral":
			return s.collectTraces(p, f)
		case "/card_handler/ToggleLock", "/card_handler/SetLeader":
			return p.changeHunter(path, f)
		case "/card_handler/LevelUpEquipment", "/card_handler/RankUpEquipment":
			return s.upgradeEquipment(p, path, f)
		case "/mission/ReqAchieveReward":
			return p.claimChest(f, s.rewards.Chests)
		case "/mission/Entrust", "/mission/EntrustByIAP":
			if path == "/mission/Entrust" && f.Get("is_tuto") == "1" {
				return p.dispatchStart(f, now)
			}
			return s.ordinaryDispatch(p, f, now, path == "/mission/EntrustByIAP")
		case "/mission/Start":
			if p.Club.Active != 0 || p.Search.Active != nil {
				return reject("another battle active")
			}
			return p.start(s.stages[:stageCount], f, now, s.balance.refunds.cruiseFuel)
		case "/mission/Complete":
			return p.complete(f)
		case "/episode/Read", "/episode/Reward":
			return s.episodes.update(p, path, f.Get("id"))
		case "/lobby/GetShopInst", "/shop/Refresh", "/shop/Reset", "/shop/BuyItem":
			return s.market(p, path, f, now)
		}
		return s.village.arrival(p, path, f, who, now)
	})
	diagnostics.Annotate(r, "transaction", "transaction_ms", float64(time.Since(started).Microseconds())/1000)
	if err != nil {
		diagnostics.Annotate(r, "transaction", "failure", "save_transaction")
		return Reply{14, nil}
	}
	if result.Code == 1 {
		draws.publish(s.Log)
		polishing.publish(s.Log)
	}
	return result
}
func number(f url.Values, key string) (int, bool) {
	v, err := strconv.ParseUint(f.Get(key), 10, 31)
	return int(v), err == nil
}
func (p *Player) route(path string, f url.Values, who Identity, now int64) Reply {
	switch path {
	case "/reference/GetScenario", "/scenario/GetList", "/scenario/Read", "/scenario/ReqReward":
		return p.story(path, f)
	case "/world/GetUserDetail":
		var ids []uint32
		raw := f.Get("list")
		if len(raw) > 32768 || json.Unmarshal([]byte(raw), &ids) != nil || len(ids) == 0 || len(ids) > 50 || slices.Contains(ids, 0) {
			return reject("malformed target list")
		}
		rows := []Object{}
		seen := map[uint32]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			target := p
			if who.Peers[id] != nil {
				target = who.Peers[id]
			} else if id != p.PVID {
				// A missing real friend save must never fall back to a fixture.
				// Opt in only after reserving the roster on the connected PV.
				if _, real := who.PeerVIP[id]; real {
					continue
				}
				if who.VIP != nil && (!who.NPCProfiles || npc.Name(id) == "" || !slices.Contains(who.AllowedNPC, id)) {
					continue
				}
				if id > 3 && !(id == 4 && (p.PVID == 2 || p.PVID == 3)) && id != p.guildPeer(0) && id != p.guildPeer(1) && p.rangerGuild(id) == 0 {
					continue
				}
				// Only the lab has a Post Office and alternate collision IDs.
				target = p.localHunter(id)
			}
			row := Object{"pvid": target.PVID, "group_exp": target.XP, "vip_exp": target.Supply.veteranXP(), "league_level": 0, "rating_point": 0, "awake": 0, "stage_id": stageID(max(1, len(target.Stars))), "prev_rank": 0, "win_message": "", "lose_message": ""}
			target.party(row)
			if target.Club.Season != 0 {
				target.Club.summary(row)
			}
			rows = append(rows, row)
		}
		return ok(rows)
	case "/world/UpdateReviewState":
		switch state := f.Get("state"); state {
		case "write_review", "feed_back", "none":
			if !p.done(0, 5) {
				return reject("intro not complete")
			}
			p.ReviewPrompt = state
			p.ReviewAfter = 0
			if state == "none" {
				// "Let's talk later" dismisses the local prompt for this local day.
				p.ReviewAfter = p.Supply.dayStart(p.Supply.rewardDay(now) + 1)
			}
			return ok(Object{"reviewed": 1})
		default:
			return reject("unknown review state")
		}
	case "/lobby/GetCardInven":
		cards := []Object{}
		for _, c := range p.Cards {
			cards = append(cards, p.cardView(&c))
		}
		return ok(cards)
	case "/lobby/GetCardBook":
		return ok(p.book())
	case "/lobby/GetMissionInst":
		out := p.progress()
		if p.dispatchActive() {
			out["entrust"] = p.Dispatch.view(now)
		}
		return ok(out)
	case "/lobby/GetItemInven":
		offers := p.Refills.inventory()
		if p.cruiseProgress() >= 27 {
			offers = append(offers, Object{"item_id": "LU003", "price_type": 1, "buy_cnt": p.Fishing.Purchases})
		}
		// Older owner supplies could contain placeholder traces. Do not send
		// missing item references to the client or mutate the stored inventory.
		items := slices.DeleteFunc(append([]Item{}, p.Items...), func(it Item) bool {
			id, trace := strings.CutPrefix(it.Ref, "local_library_trace_")
			return trace && awakenedAlias(id)
		})
		return ok(Object{"item": items, "global_item": offers})
	case "/shop/BuyGlobalItem":
		if f.Get("target_ref_id") == "LU003" {
			return p.buyBait(f)
		}
		return p.buyRefill(f)
	case "/lobby/GetSkinInst", "/skin/Buy", "/skin/Seen", "/skin/PutOn":
		return p.boutique(path, f)
	case "/lobby/GetGachaMileage":
		return ok(p.gachaMileage())
	case "/lobby/GetWeather":
		return ok(Object{"weather": 0, "weather_id": "", "end_time": 0})
	case "/random_box/RewardList", "/random_box/Reward":
		return p.openBox(path, f, now)
	case "/episode/GetLog":
		rows := []Object{}
		for _, id := range p.Episodes {
			rows = append(rows, Object{"id": id})
		}
		rewards := []Object{}
		for _, id := range p.EpisodeRewards {
			rewards = append(rewards, Object{"id": id})
		}
		return ok(Object{"read_log": rows, "reward_log": rewards})
	case "/achievement/GetInstList":
		return ok(p.goals())
	case "/achievement/Reward", "/linearquest/Reward":
		return p.claimGoal(path, f)
	case "/dailyquest/GetInstList":
		return ok(p.quests()["daily_quest"])
	case "/world/SetDeck":
		return p.setDeck(f)
	case "/mission/EndEntrust", "/mission/RefreshEntrust", "/mission/SkipEntrust":
		return p.dispatchAction(path, f, now)
	case "/reference/GetExtra":
		return ok(Object{"max_ap": p.MaxAP, "max_bp": p.invites.withDefaults().Cap, "ap_refresh_interval": apInterval, "bp_refresh_interval": p.invites.withDefaults().Seconds,
			"game_deco_ref": decorations(true), "pm_pass_reward": quizManda,
			"local_time": p.Supply.localTime(now), "server_utc": now, "utc_0": now, "server_timestamp": now, "iap_bonus": []any{}, "client_option": []any{}, "card_sell_profit": releaseTerms,
			"maintenance": 0, "battle_server_maintenance": 0, "server_maintenance": 0})
	default:
		return Reply{}
	}
}

func (p *Player) done(kind, step int) bool {
	for _, t := range p.Tutorial {
		if t.Kind == kind && t.Step == step {
			return true
		}
	}
	return false
}

func (p *Player) progress() Object {
	rows := []Object{}
	for i := 1; i <= len(p.Stars); i++ {
		stage := stageID(i)
		stars := p.Stars[stage]
		rows = append(rows, Object{"stage_id": stage, "achieve": starLog(stars)})
	}
	claimed := []Object{}
	areas := Object{}
	for n := 0; n < areaCount && n*10 <= len(p.Stars); n++ {
		key := areaID(n)
		chests := *p.chestsFor(n)
		for i, v := range chests {
			if v == 1 {
				claimed = append(claimed, Object{"area_id": key, "achieve_cnt": 10 * (i + 1)})
			}
		}
		areas[key] = Object{"achieve_cnt": p.areaStars(n), "received": chests}
	}
	for area, key := range abyssIDs {
		a := p.Abyss.progress(area)
		count := a.stars()
		if count == 0 {
			continue
		}
		for i, clear := range a.Cleared {
			if clear {
				rows = append(rows, Object{"stage_id": abyssStageID(area, i), "achieve": starLog(3)})
			}
		}
		for i, claim := range a.Chests {
			if claim == 1 {
				claimed = append(claimed, Object{"area_id": key, "achieve_cnt": 3 * (i + 1)})
			}
		}
		areas[key] = Object{"achieve_cnt": count, "received": a.Chests}
	}
	return Object{"area_achieve": claimed, "area_progress": areas,
		"stage": rows, "mission": []Object{}, "missions": []Object{}, "entrust": Object{}}
}
