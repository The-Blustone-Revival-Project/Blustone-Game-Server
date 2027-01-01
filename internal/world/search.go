// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
)

const guideSearch = "017"
const lantern = "local_lantern_helper"

type searchOffer struct {
	CardID                          string
	Rank, Collect                   int
	Stage, TraceID, NonTraceBoxItem string
	MinOrdinal, Cost, Limit, Power  int
	Boxes                           []int
	Waves                           []struct{ HP, Atk int }
}

func (r searchOffer) valid(s *Server) bool {
	if r.Collect < 1 || s.strength[hunterRank{r.CardID, r.Rank}] == nil {
		return false
	}
	if !slices.ContainsFunc(s.stages, func(st Stage) bool { return st.ID == r.Stage }) {
		return false
	}
	_, trace := s.itemPrices[r.TraceID]
	if !trace || len(s.waves[r.Stage]) == 0 || r.Cost < 1 || r.Limit < 1 || r.MinOrdinal < 1 || len(r.Waves) < 2 || len(r.Waves) > 4 || len(r.Waves) != len(r.Boxes) {
		return false
	}
	for i, b := range r.Boxes {
		if b < 0 || r.Waves[i].HP < 1 || r.Waves[i].Atk < 1 {
			return false
		}
		if b == 0 && r.NonTraceBoxItem != "" {
			if _, ok := s.itemPrices[r.NonTraceBoxItem]; !ok {
				return false
			}
		}
	}
	return true
}

type searchPlay struct {
	Ref      string `json:"ref_id"`
	Log      int    `json:"log_id"`
	Instance int    `json:"inst_id"`
	Owner    int    `json:"owner"`
}
type searchRun struct {
	Play   searchPlay
	Terms  searchOffer
	Party  [5]int
	Helper string
	Guided bool
}
type searchResult struct {
	LessonToppedUp bool `json:",omitempty"`
	Guided         bool `json:",omitempty"`
	Log, Wave      int
	Boxes          []Object
	Max            int
}
type Search struct {
	Prize                     *searchPrize `json:",omitempty"`
	FriendsUsed               []uint32
	Day                       int64
	LastID                    int
	Plays                     []searchPlay
	Cleared                   map[string]bool
	HelperUsed, Reset         bool
	Target, Retry, LastAction string
	Active                    *searchRun
	Last                      *searchResult
}

// My() indexes an instance by PVID and counts plays by instance ID.
// Keep the host bonus separate from wave boxes and the free tutorial run.
type searchPrize struct {
	Ref      string
	Instance int
	Claimed  bool
}

func (p *Player) validSearch() bool {
	if bonus := p.Search.Prize; bonus != nil && (bonus.Instance <= 0 || bonus.Instance >= p.NextID || !p.Search.Cleared[bonus.Ref] || p.Search.Day <= 0) {
		return false
	}
	a := p.Search.Active
	return a == nil || a.Party == p.Deck && a.Play.Log == p.Search.LastID && a.Play.Log > 0 && p.Battle == nil && p.Club.Active == 0 && len(a.Terms.Waves) == len(a.Terms.Boxes) && len(a.Terms.Waves) > 0
}
func (x *Search) roll(day int64) {
	// An in-flight paid run stays in its original window until settlement.
	if day > x.Day && x.Active == nil {
		*x = Search{Day: day, LastID: x.LastID, Cleared: x.Cleared, Last: x.Last}
	}
}
func (x *Search) used(id string) int {
	n := 0
	for _, play := range x.Plays {
		if play.Ref == id {
			n++
		}
	}
	if x.Retry == id {
		n--
	}
	return n
}
func (s *Server) searchInstance(x *Search, wallet Object, who Identity) Object {
	// Keep history in the save, but expose only references the current map can resolve.
	plays := []searchPlay{}
	for _, play := range x.Plays {
		if s.searchTargets[play.Ref] {
			plays = append(plays, play)
		}
	}
	cleared := []string{}
	for ref := range x.Cleared {
		if s.searchTargets[ref] {
			cleared = append(cleared, ref)
		}
	}
	slices.Sort(cleared)
	instances := []Object{}
	if prize := x.Prize; prize != nil && !prize.Claimed && s.searchTargets[prize.Ref] {
		instances = append(instances, Object{"inst_id": prize.Instance, "ref_id": prize.Ref, "pvid": who.PVID, "nickname": who.Name, "end_datetime": (Calendar{Clock: who.Clock}).dayStart(x.Day + 1), "cur_retry_cnt": 0, "cur_play_cnt": 1})
	}
	retries := []string{}
	if s.searchTargets[x.Retry] {
		retries = append(retries, x.Retry)
	}
	resets := 0
	if x.Reset {
		resets = 1
	}
	return Object{"inst": instances, "play_log": plays, "retry_log": retries,
		"reset_price": Object{"price": 30, "price_type": 1}, "retry_price": Object{"price": 10, "price_type": 1},
		"reset_cnt": resets, "cooltime": (Calendar{Clock: who.Clock}).dayStart(x.Day + 1), "cleared_explore": cleared, "user": wallet}
}

func (x *Search) spent(helper string) bool {
	switch helper {
	case "":
		return false
	case lantern:
		return x.HelperUsed
	}
	id, err := strconv.ParseUint(helper, 10, 32)
	return err != nil || slices.Contains(x.FriendsUsed, uint32(id))
}
func (x *Search) useHelper(helper string) {
	if helper == lantern {
		x.HelperUsed = true
	} else if id, err := strconv.ParseUint(helper, 10, 32); err == nil && id > 0 {
		x.FriendsUsed = append(x.FriendsUsed, uint32(id))
	}
}

func (s *Server) search(p *Player, path string, f url.Values, now int64, who Identity) Reply {
	x := &p.Search
	if path != "/abyss/GetHelperList" && len(p.Stars) < 10 {
		return reject("Search locked")
	}
	x.roll(p.Supply.rewardDay(now))
	id := f.Get("ref_id")
	switch path {
	case "/explore/GetInst":
		return ok(s.searchInstance(x, nil, who))
	case "/explore/Reward":
		prize := x.Prize
		instance, valid := number(f, "inst_id")
		r, known := s.searches[id]
		if !valid || !known || prize == nil || prize.Claimed || prize.Instance != instance || prize.Ref != id || x.Day != p.Supply.rewardDay(now) {
			return reject("no matching Search reward")
		}
		prize.Claimed = true
		return ok(Object{"item": []Object{p.grantStack(r.TraceID, 1)}})
	case "/abyss/GetHelperList":
		used := []string{}
		if x.HelperUsed && (x.Active == nil || x.Active.Helper != lantern) && !p.canResumeSearch() {
			used = append(used, lantern)
		}
		friends := []uint32{}
		for _, id := range x.FriendsUsed {
			if slices.Contains(who.Friends, id) && (x.Active == nil || x.Active.Helper != strconv.Itoa(int(id))) {
				friends = append(friends, id)
			}
		}
		return ok(Object{"friend": friends, "virtual": used})
	case "/explore/End":
		log, l := number(f, "log_id")
		wave, w := number(f, "cleared_wave")
		var info struct {
			Clear any
			Items []Object `json:"item_use"`
		}
		if !l || !w || json.Unmarshal([]byte(f.Get("play_info")), &info) != nil || info.Items == nil || len(info.Items) != 0 {
			return reject("invalid Search outcome")
		}
		win := false
		switch info.Clear {
		case float64(1), true, "1":
			win = true
		case float64(0), false, "0":
		default:
			return reject("missing outcome")
		}
		offer := s.searches[guideSearch]
		if x.Active != nil && x.Active.Guided {
			x.Active.Terms.Collect = offer.Collect
		} else if win && p.canResumeSearch() && log == x.Last.Log && wave == x.Last.Wave {
			// Older Lapis victories paid 10 traces while the client required 20.
			// Replaying the cached receipt alone leaves recruitment blocked and
			// tutorial 37/1 unfinished. On a winning retry, use the spendable
			// stack and current catalog cost: players may have earned or spent
			// traces since winning. Persist the top-up with the receipt so selling
			// traces and retrying cannot turn the free lesson into repeat rewards.
			if !x.Last.LessonToppedUp {
				need := offer.Collect
				for _, item := range p.Items {
					if item.Ref == offer.TraceID && item.Lock == 0 {
						need -= item.Qty
						break // grantStack and exchange use one unlocked stack.
					}
				}
				if need > 0 {
					x.Last.LessonToppedUp = true
					x.Last.Boxes = []Object{{"ref_id": offer.TraceID, "qty": need}}
					return x.Last.receipt(p, []Object{p.grantStack(offer.TraceID, need)})
				}
			}
		}
		return p.endSearch(log, wave, win)
	case "/explore/Reset", "/explore/Retry":
		if len(x.Plays) == 0 && x.LastAction != "/explore/Reset" || x.Active != nil {
			return reject("nothing to reopen")
		}
		cost := 10
		if path == "/explore/Reset" {
			cost = 30
			id = x.Target
			if id == "" {
				id = guideSearch
			}
		}
		offer, exists := s.searches[id]
		if !exists || !s.searchTargets[id] || f.Get("price_type") != "1" || f.Get("price") != strconv.Itoa(cost) {
			return reject("invalid quote")
		}
		if x.LastAction != path {
			if p.Free < cost || x.used(id) < offer.Limit {
				return reject("not eligible to reopen")
			}
			if cost == 10 {
				if x.Retry != "" {
					return reject("retry used")
				}
				x.Retry = id
			} else {
				if x.Reset {
					return reject("reset used")
				}
				x.Plays = slices.DeleteFunc(x.Plays, func(play searchPlay) bool { return play.Ref == id })
				if x.Retry == id {
					x.Retry = ""
				}
				x.Reset = true
			}
			p.Free -= cost
			x.LastAction = path
		} else if cost == 10 && x.Retry != id {
			return reject("different retry")
		}
		return ok(s.searchInstance(x, Object{"iap_qty": 0, "free_iap_qty": p.Free}, who))
	case "/explore/Begin", "/explore/Entrust":
		r, exists := s.searches[id]
		if !exists || !s.searchTargets[id] || p.cruiseProgress() < r.MinOrdinal || f.Get("owner") != "0" || f.Get("type") != "1" || f.Get("inst_id") != "0" {
			return reject("unavailable Search")
		}
		if path == "/explore/Entrust" {
			if !x.Cleared[id] || x.Active != nil || !s.searchPower(p, r.Power) {
				return reject("manual clear and sufficient strength required")
			}
			begin := p.beginSearch(id, r, "", false)
			if begin.Code != 1 {
				return begin
			}
			end := p.endSearch(x.LastID, len(r.Waves), true)
			if end.Code != 1 {
				return end
			}
			return ok(Object{"begin": begin.Data, "end": end.Data})
		}
		if f.Get("wave_info") != "0" && f.Get("wave_info") != "1" {
			return reject("invalid Search wave request")
		}
		if id == guideSearch && p.done(37, 0) && !p.done(37, 1) {
			h, valid := p.lessonPartner(f)
			if !valid {
				return reject("invalid lesson partner")
			}
			return p.beginSearch(id, r, h, true)
		}
		h, _, valid := p.helper(f, who)
		if !valid {
			return reject("invalid Search helper")
		}
		return p.beginSearch(id, r, h, false)
	}
	return Reply{}
}
func (s *Server) searchPower(p *Player, power int) bool {
	total := 0
	for _, id := range p.Deck {
		if c := p.card(id); c != nil {
			skin, _ := p.cardView(c)["skin_ref_id"].(string)
			if skin == "" {
				skin = "Default_" + c.Ref
			}
			row, strength := s.strength.projectHunter(*c, skin, p.Mine.Owned, p.Book)
			if row == nil {
				return false
			}
			total += strength
		}
	}
	return 2*total >= 3*power
}

func (p *Player) searchPartyBusy() bool {
	// Timed Cruise dispatch has its own saved party and settlement.
	// Keep the guided dispatch exclusive until its tutorial finishes.
	return p.Battle != nil || p.Club.Active != 0 || (p.dispatchActive() && p.Dispatch.Count == 0)
}

// Select Partner can show only recommendations in the Lapis lesson. The
// client already has the selected card. Never borrow another save, create a
// friendship or record a player's ID based on this display-only selection.
func (p *Player) lessonPartner(f url.Values) (string, bool) {
	peer, err := strconv.ParseUint(f.Get("friend_pvid"), 10, 32)
	if err != nil || uint32(peer) == p.PVID {
		return "", false
	}
	if peer == 0 {
		h, _, valid := p.helper(f, Identity{})
		return h, valid && h == lantern
	}
	_, err = strconv.ParseUint(f.Get("friend_leader_id"), 10, 64)
	return "", err == nil && (f.Get("vfid") == "" || f.Get("vfid") == "0")
}

// After a cold start between victory and the guided exchange, the client
// can request the same battle again. Reuse the settled log. A fully paid win
// replays only its preview, with no second item delta, charge or helper use.
func (p *Player) canResumeSearch() bool {
	x := &p.Search
	if x.Active != nil || !p.done(37, 0) || p.done(37, 1) || !x.Cleared[guideSearch] || x.Last == nil || x.Last.Wave != x.Last.Max || p.searchPartyBusy() {
		return false
	}
	// Older saves have no Guided marker and always used log 1.
	return x.Last.Guided || (x.Last.Log == 1 && slices.ContainsFunc(x.Plays, func(play searchPlay) bool { return play.Ref == guideSearch && play.Log == x.Last.Log }))
}
func (p *Player) beginSearch(id string, r searchOffer, h string, guided bool) Reply {
	x := &p.Search
	if guided && p.canResumeSearch() {
		previous := searchRun{Play: searchPlay{Ref: id, Log: x.Last.Log}, Terms: r, Party: p.Deck, Helper: h, Guided: true}
		return previous.beginReceipt([]Object{})
	}
	if x.Active != nil {
		if x.Active.Play.Ref != id || (!x.Active.Guided && x.Active.Helper != h) {
			return reject("Search busy")
		}
		return x.Active.beginReceipt([]Object{})
	}
	if p.searchPartyBusy() || (guided && x.Cleared[id]) || (!guided && (x.spent(h) || x.used(id) >= r.Limit)) {
		return reject("Search unavailable")
	}
	consumed := []Object{}
	if !guided {
		index := slices.IndexFunc(p.Items, func(i Item) bool { return i.Ref == "AIRSHIP_TICKET" && i.Lock == 0 && i.Qty >= r.Cost })
		if index < 0 {
			return reject("insufficient Helium Capsules")
		}
		item := &p.Items[index]
		item.Qty -= r.Cost
		consumed = append(consumed, Object{"inst_id": item.ID, "qty": r.Cost})
		if item.Qty == 0 {
			p.Items = slices.Delete(p.Items, index, index+1)
		}
	}
	// Reserve Lantern only on successful lesson settlement so a defeat
	// cannot hide the only available partner on the retry screen.
	if !guided {
		x.useHelper(h)
	}
	if id != guideSearch {
		// Reset omits ref_id. Remember the latest ordinary target for that request only.
		x.Target = id
	}
	x.LastID++
	x.LastAction = ""
	x.Active = &searchRun{Play: searchPlay{Ref: id, Log: x.LastID}, Terms: r, Party: p.Deck, Helper: h, Guided: guided}
	return x.Active.beginReceipt(consumed)
}
func (a *searchRun) beginReceipt(consumed []Object) Reply {
	counts := []int{}
	waves := []Object{}
	for i, r := range a.Terms.Waves {
		counts = append(counts, 1)
		waves = append(waves, Object{"stage_id": a.Terms.Stage, "wave": i, "enemy_hp_per": r.HP, "enemy_atk_per": r.Atk, "skill1": 0, "skill2": 0, "skill3": 0, "skill4": 0, "skill5": 0})
	}
	return ok(Object{"log_id": a.Play.Log, "reward_cnt": counts, "wave_info": waves, "consume_result": consumed})
}
func (p *Player) endSearch(log, wave int, win bool) Reply {
	x := &p.Search
	if x.Active == nil {
		if prev := x.Last; prev != nil && prev.Log == log && prev.Wave == wave && win == (prev.Max == wave) {
			return prev.receipt(p, []Object{})
		}
		return reject("missing Search")
	}
	a := x.Active
	maxWave := len(a.Terms.Waves)
	if a.Play.Log != log || wave > maxWave || wave < 0 || win != (wave == maxWave) {
		return reject("Search result mismatch")
	}
	r := &searchResult{Guided: a.Guided, Log: log, Wave: wave, Max: maxWave, Boxes: []Object{}}
	totals := map[string]int{}
	// A failed lesson can be retried for free. Only victory awards lesson traces.
	for _, qty := range a.Terms.Boxes[:wave] {
		if a.Guided {
			if win {
				ref := a.Terms.TraceID
				totals[ref] = a.Terms.Collect
				r.Boxes = append(r.Boxes, Object{"ref_id": ref, "qty": a.Terms.Collect})
			}
			break
		}
		ref := a.Terms.TraceID
		if qty == 0 {
			if a.Terms.NonTraceBoxItem == "" {
				continue
			}
			qty, ref = 1, a.Terms.NonTraceBoxItem
		}
		r.Boxes = append(r.Boxes, Object{"ref_id": ref, "qty": qty})
		totals[ref] += qty
	}
	// Refund the reserved cost as an inventory delta, never as a wave box.
	// Replayed results return the cached preview without inventory deltas.
	if !win && !a.Guided {
		totals["AIRSHIP_TICKET"] += a.Terms.Cost
	}
	items := []Object{}
	for _, id := range slices.Sorted(maps.Keys(totals)) {
		items = append(items, p.grantStack(id, totals[id]))
	}
	if win {
		if a.Guided {
			x.useHelper(a.Helper)
		}
		p.advanceDaily("search", 1)
		if x.Cleared == nil {
			x.Cleared = map[string]bool{}
		}
		x.Cleared[a.Play.Ref] = true
		if !a.Guided && x.Prize == nil && x.Day == p.Supply.rewardDay(p.clock) {
			x.Prize = &searchPrize{Ref: a.Play.Ref, Instance: p.NextID}
			a.Play.Instance, a.Play.Owner = p.NextID, int(p.PVID)
			p.NextID++
		}
	}
	if !a.Guided || win {
		x.Plays = append(x.Plays, a.Play)
	}
	x.Active, x.Last = nil, r
	return r.receipt(p, items)
}
func (r *searchResult) receipt(p *Player, items []Object) Reply {
	return p.withDaily(Object{"wave": Object{"cleared_wave": r.Wave, "max_wave": r.Max}, "achievement": []Object{}, "consume_result": []Object{}, "item": items, "gem": []Object{}, "special": []Object{}, "reward_item": r.Boxes})
}
func (p *Player) grantStack(ref string, qty int) Object {
	i := slices.IndexFunc(p.Items, func(row Item) bool { return row.Ref == ref && row.Lock == 0 })
	if i < 0 {
		i = len(p.Items)
		id := p.NextID
		if ref == "LCOIN" && p.Market.EmptyLotteryCoinID != 0 {
			id = p.Market.EmptyLotteryCoinID
			p.Market.EmptyLotteryCoinID = 0
		} else {
			p.NextID++
		}
		p.Items = append(p.Items, Item{ID: id, Ref: ref})
	}
	p.Items[i].Qty += qty
	return Object{"inst_id": p.Items[i].ID, "ref_id": ref, "added": qty, "qty": p.Items[i].Qty}
}
