// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/mailgrant"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Object = map[string]any
type Card struct {
	Overcome      int              `json:"overcome_cnt,omitempty"`
	Awake         int              `json:"awk_step,omitempty"`
	AwakeOvercome int              `json:"awk_overcome,omitempty"`
	Equipment     [3]equipmentPart `json:"equipment"`
	Promotions    int              `json:"rank_up_cnt,omitempty"`
	Skills        [5]int           `json:"skills,omitempty"`
	ID            int              `json:"inst_id"`
	Ref           string           `json:"ref_id"`
	Rank          int              `json:"rank"`
	XP            int              `json:"exp"`
	Lock          int              `json:"lock"`
	Registered    int64            `json:"regdate"`
}
type Tutorial struct {
	Kind int `json:"type"`
	Step int `json:"step"`
	Done int `json:"is_cleared"`
}
type Player struct {
	contest            *contest
	publish            func() error
	VincentGranted     bool `json:"vincent_granted,omitempty"`
	TeamCurve          bool `json:"team_curve,omitempty"`
	refillAllowance    int
	daily              []dailyGoal
	skillRules         map[string]skillRequirements
	birth              map[string]int
	invites            inviteRules
	claimedCampaigns   []int64
	attackEvent        *attackFact
	clubResult         *clubRecord             // Only populated on a newly settled ranked attack.
	pulledRefs         []string                // Successful recruitment grants in this transaction only.
	statEvents         map[string]int64        // Transient settlement counters for this transaction.
	SupplyBornMS       int64                   `json:"supply_born_ms,omitempty"`
	Inbox              map[int64]supplyReceipt `json:"supply_receipts,omitempty"`
	offers             []supplyOffer
	fuel               *fuelAction // Only set for a live guild request during this transaction.
	ProfileCountry     string      `json:"-"`
	APAnchor, BPAnchor int64
	clock              int64
	Mine               jewelMine
	Fishing            Fishing
	Mirage             Mirage
	Market             MarketState
	Deals              dealHistory
	Abyss              Excavation
	ReviewAfter        int64
	Search             Search
	ReviewPrompt       string
	Club               Club
	Refills            refillCounts
	Guild              Membership
	Journal            Journal
	Stories            []string
	StoryReward        bool
	Supply             Calendar
	VeteranGiftTo      uint32
	Lessons            [2][]byte
	Preset             [5]int
	Version            int
	Scenario           string
	PVID               uint32
	Cards              []Card
	Book               map[string]int
	// The private identity of an allocated object is (InstanceNamespace, ID).
	// Stock forms still carry only the small, save-local ID.
	InstanceNamespace             string `json:"instance_namespace,omitempty"`
	NextID                        int
	Deck                          [5]int
	Leader                        int
	Gold, AP, MaxAP, BP, XP, Free int
	Updated                       int64
	Tutorial                      []Tutorial
	CombatReports                 [len(combatModes)]uint32
	SampleClaimed                 bool
	Stars                         map[string]int
	Episodes                      []string
	EpisodeRewards                []string
	Items                         []Item
	WelcomeFuelDelivered          bool
	Skins                         []Skin
	Chests                        [3]int
	LaterChests                   [areaCount - 1][3]int
	PreviousCruise                *cruiseClaims `json:"previous_cruise,omitempty"`
	Mileage                       int
	MileageHalf                   bool
	MileageFull                   bool `json:",omitempty"`
	RecruitCount                  int
	ViewingBundleResults          bool `json:"viewing_bundle_results,omitempty"`
	Attempt                       int
	Battle                        *Battle
	Last                          *Settlement
	Recruit                       int
	Dispatch                      *Dispatch
	AutoPassUntil                 int64
	Trainers                      [2]int
}

type Item struct {
	ID   int    `json:"inst_id"`
	Ref  string `json:"ref_id"`
	Qty  int    `json:"qty"`
	Lock int    `json:"lock"`
}

func fresh(id uint32, now int64) *Player {
	return &Player{TeamCurve: true, Version: 1, Scenario: "tutorial-fresh", PVID: id, Cards: []Card{
		{ID: 1, Ref: "009", Rank: 1, Lock: 1, Registered: now - 1},
		{ID: 2, Ref: "004", Rank: 1, Lock: 1, Registered: now}},
		Book: map[string]int{"009": 1, "004": 1}, NextID: 3, Leader: 1, Deck: [5]int{1, 2}, Gold: 10000, AP: 50, MaxAP: 50, BP: inviteRules{}.withDefaults().Cap, Updated: now,
		Tutorial: []Tutorial{}, Stars: map[string]int{}}
}

func (p *Player) card(id int) *Card {
	for i := range p.Cards {
		if p.Cards[i].ID == id {
			return &p.Cards[i]
		}
	}
	return nil
}
func (p *Player) formation(deck [5]int) bool {
	seen := map[string]bool{}
	for i, id := range deck {
		if id == 0 && i > 0 {
			continue
		}
		c := p.card(id)
		if c == nil || seen[c.Ref] || isTrainer(c.Ref) {
			return false
		}
		seen[c.Ref] = true
	}
	return true
}

// Mint a namespace once, in the transaction committing a new or legacy save.
func (p *Player) ensureNamespace() {
	if p.InstanceNamespace == "" {
		var raw [16]byte
		rand.Read(raw[:])
		p.InstanceNamespace = hex.EncodeToString(raw[:])
	}
}

func (p *Player) valid(id uint32) bool {
	if p.NextID < 1 || p.NextID > 1<<31-1 {
		return false
	}
	if p.InstanceNamespace != "" {
		if _, err := hex.DecodeString(p.InstanceNamespace); err != nil || len(p.InstanceNamespace) != 32 {
			return false
		}
	}
	if p.Mileage < 0 || (p.MileageHalf && p.Mileage < 50) || (p.MileageFull && (p.Mileage < 100 || p.MileageHalf)) {
		return false
	}
	if p.SampleClaimed && len(p.Stars) < 8 {
		return false
	}
	ad := p.Journal.Ad
	if ad.Start < 0 || ad.Paid && ad.Start == 0 || ad.Start != 0 && (ad.Start/daySeconds < p.Journal.Day-1 || ad.Start/daySeconds > p.Journal.Day+1) || len(p.Stars) < 8 && (ad.Start != 0 || p.Journal.WheelDrawn) {
		return false
	}
	if p.VeteranGiftTo != 0 && (!p.giftRecipient(p.VeteranGiftTo) || (p.PreviousCruise == nil && p.chestsFor(3)[1] != 1)) {
		return false
	}
	if !p.Deals.valid() {
		return false
	}
	if !p.validFishing() || !p.Guild.valid() || p.BP < 0 || !p.Refills.valid() || !p.validClub() || !p.validSearch() || !p.validExcavation() || !p.validMirage() {
		return false
	}
	if !p.Supply.valid() || p.XP < 0 || p.Version != 1 || p.PVID != id || p.Scenario != "tutorial-fresh" || p.AP < 0 || p.Gold < 0 || p.Free < 0 || p.card(p.Leader) == nil || !p.formation(p.Deck) {
		return false
	}
	ids := map[int]bool{}
	if reserved := p.Market.EmptyLotteryCoinID; reserved != 0 {
		if reserved < 1 || reserved >= p.NextID {
			return false
		}
		ids[reserved] = true
	}
	if parcel := p.Supply.VincentParcel; parcel != 0 {
		if p.VincentGranted || parcel < 1 || parcel >= p.NextID || parcel == p.Supply.ParcelID || parcel == p.Supply.BoxID {
			return false
		}
		ids[parcel] = true
	}
	for i, parcel := range p.Supply.EpisodeParcels {
		if parcel.ID < 1 || parcel.ID >= p.NextID || ids[parcel.ID] || parcel.ID == p.Supply.ParcelID || parcel.ID == p.Supply.BoxID ||
			parcel.Gold < 0 || parcel.Free < 0 || parcel.Gold == 0 && parcel.Free == 0 || !slices.Contains(p.EpisodeRewards, parcel.Chapter) {
			return false
		}
		for _, earlier := range p.Supply.EpisodeParcels[:i] {
			if earlier.Chapter == parcel.Chapter {
				return false
			}
		}
		ids[parcel.ID] = true
	}
	for _, parcel := range p.Supply.CruiseParcels {
		if parcel < 1 || parcel >= p.NextID || ids[parcel] || parcel == p.Supply.ParcelID || parcel == p.Supply.BoxID {
			return false
		}
		ids[parcel] = true
	}
	if box := p.Supply.BoxID; box != 0 {
		if p.cruiseProgress() < 30 || box >= p.NextID {
			return false
		}
		ids[box] = true
	}
	if prize := p.Search.Prize; prize != nil {
		if ids[prize.Instance] {
			return false
		}
		ids[prize.Instance] = true
	}
	for _, c := range p.Cards {
		if c.Overcome < 0 || c.Overcome > 3 || c.Awake < 0 || c.Awake > 3 || c.AwakeOvercome < 0 || c.AwakeOvercome > 3 ||
			c.Awake > 0 && (c.Rank != 5 || c.XP != 2900) || c.AwakeOvercome > 0 && (c.Awake == 0 || c.Overcome != 3) {
			return false
		}
		for _, part := range c.Equipment {
			if !part.current().valid() {
				return false
			}
		}
		if c.Rank > 5 || c.Promotions < 0 || c.Promotions >= c.Rank || c.Rank == 5 && c.Promotions > 0 {
			return false
		}
		for _, level := range c.Skills {
			if level < 0 || level > c.Rank*10 {
				return false
			}
		}
		if c.ID <= 0 || c.ID >= p.NextID || ids[c.ID] || c.Ref == "" || c.Rank < 1 || c.XP < 0 || p.Book[c.Ref] < c.Rank {
			return false
		}
		ids[c.ID] = true
	}
	for _, item := range p.Items {
		if item.ID <= 0 || item.ID >= p.NextID || ids[item.ID] || item.Qty <= 0 || item.Ref == "" {
			return false
		}
		ids[item.ID] = true
	}
	if !p.validSkins(ids) || !p.validJewels(ids) {
		return false
	}
	if p.Journal.CruiseGoal < 0 || p.Journal.CruiseGoal > areaCount+1 || len(p.Stars) > stageCount {
		return false
	}
	for i := 1; i <= len(p.Stars); i++ {
		if c := p.Stars[stageID(i)]; c < 1 || c > 3 {
			return false
		}
	}
	for i := 0; i < areaCount; i++ {
		for tier, claimed := range *p.chestsFor(i) {
			if claimed != 0 && (claimed != 1 || p.areaStars(i) < 10*(tier+1)) {
				return false
			}
		}
	}
	if (p.Preset[0] != 0 && !p.formation(p.Preset)) || (p.dispatchActive() && !p.formation(p.Dispatch.Deck)) {
		return false
	}
	if p.Battle != nil && (!p.formation(p.Battle.Deck) || p.Battle.ID != p.Attempt) {
		return false
	}
	if p.Recruit > 0 && (p.card(p.Recruit) == nil || p.card(p.Recruit).Ref != "032") {
		return false
	}
	return true
}

type Store struct {
	clubReads       *sql.DB
	dbPath          string
	competition     *competition
	skillRules      map[string]skillRequirements
	birth           map[string]int
	invites         inviteRules
	hunterNames     map[string]string
	SuppliesEnabled bool
	supplyItems     map[string]string
	supplyLifetime  int64
	supplyCleanup   time.Duration
	fuelPerHelp     int
	guildChat       bool
	track           bool
	sessions        sync.RWMutex
	db              *sql.DB
	now             func() time.Time
}

func Open(path string, now func() time.Time) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// The lab runs one writer. Serialize read-modify-write transactions, including
	// concurrent first requests. Credentials and profile data never enter SQLite.
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS players(pvid INTEGER PRIMARY KEY, state BLOB NOT NULL); CREATE TABLE IF NOT EXISTS erased_players(pvid INTEGER PRIMARY KEY)"); err != nil {
		db.Close()
		return nil, err
	}
	// Backfill every save, including inactive players, before admitting traffic.
	// A single SQLite statement is atomic. Edit the JSON in place so unknown
	// fields, local IDs, references and the allocator survive the migration.
	// This random prefix is an identifier, never a credential.
	if _, err = db.Exec(`UPDATE players
		SET state=CAST(json_set(CAST(state AS TEXT),'$.instance_namespace',lower(hex(randomblob(16)))) AS BLOB)
		WHERE coalesce(json_extract(CAST(state AS TEXT),'$.instance_namespace'),'')=''`); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate player instance namespaces: %w", err)
	}
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS journeys(pvid INTEGER PRIMARY KEY,revision INTEGER NOT NULL,body BLOB NOT NULL,due INTEGER NOT NULL); CREATE TABLE IF NOT EXISTS gameplay_outbox(seq INTEGER PRIMARY KEY AUTOINCREMENT,pvid INTEGER,revision INTEGER,body BLOB,at INTEGER,bid INTEGER,season INTEGER,won INTEGER,revenge INTEGER,due INTEGER DEFAULT 0); CREATE INDEX IF NOT EXISTS gameplay_due ON gameplay_outbox(due,seq); CREATE TABLE IF NOT EXISTS gameplay_cutover(id INTEGER PRIMARY KEY); INSERT INTO gameplay_outbox(pvid,revision,body,at,bid,season,won,revenge) SELECT pvid,revision,body,unixepoch(),0,0,0,0 FROM journeys WHERE NOT EXISTS(SELECT 1 FROM gameplay_cutover); INSERT OR IGNORE INTO gameplay_cutover VALUES(1)"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err = db.Exec(clubSchema); err != nil {
		db.Close()
		return nil, err
	}
	if err = installSupplySchema(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = mailgrant.Install(context.Background(), db); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, now: now, dbPath: path}
	return s, s.ConfigureSupplyTiming("", "")
}
func (s *Store) Close() error {
	if s.clubReads != nil {
		s.clubReads.Close()
	}
	return s.db.Close()
}

type Reply struct {
	Code int `json:"result_code"`
	Data any `json:"ret_data"`
}

func ok(data any) Reply       { return Reply{1, data} }
func reject(why string) Reply { return Reply{2001, Object{"error": why}} }

// apply works on a private copy of the save under one SQLite transaction.
// Handlers can tentatively mutate several related inventories. A non-success
// reply or failed invariant rolls all changes back, including a first save.
func (s *Store) apply(ctx context.Context, id uint32, run func(*Player, int64) Reply) (Reply, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Reply{}, err
	}
	defer tx.Rollback()
	var before []byte
	instant := s.now().UTC()
	now := instant.Unix()
	var p Player
	err = tx.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&before)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// A request authenticated before account deletion may still be in flight.
		var erased bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM erased_players WHERE pvid=?)", id).Scan(&erased); err != nil {
			return Reply{}, err
		}
		if erased {
			return reject("account deleted"), nil
		}
		p = *fresh(id, now)
		p.BP = s.invites.withDefaults().Cap
		p.SupplyBornMS = instant.UnixMilli()
	case err != nil:
		return Reply{}, err
	case json.Unmarshal(before, &p) != nil || !p.valid(id):
		return Reply{}, fmt.Errorf("unsupported or inconsistent player")
	}
	p.migrateTeamXP()
	p.initCruiseGoal()
	p.initSkills(s.skillRules)
	p.birth = s.birth
	p.invites = s.invites.withDefaults()
	// Include players who finished before the temporary loop was added.
	if p.Battle == nil {
		p.loopCruise()
	}
	previous := p.chatMembership()
	a, _ := ctx.Value(actionKey{}).(action)
	if s.SuppliesEnabled && (a.path == "/lobby/Enter" || a.path == "/supply/RefreshSpecialList" || a.path == "/supply/SpecialListReward") {
		if err = p.loadOffers(ctx, tx, now, a.path); err != nil {
			return Reply{}, err
		}
	}
	if s.guildChat && (a.path == "/guild/GetFuelRequests" || a.path == "/guild/SupportFuel") {
		p.fuel = &fuelAction{ctx: ctx, tx: tx, store: s}
	}
	if s.competition != nil && (p.Club.Season != 0 || a.path == "/arena/Enter") {
		p.contest = &contest{ctx: ctx, track: s.track, competition: s.competition, tx: tx, season: clubSeason(now), now: now, stamp: instant.UnixNano()}
	}
	p.advanceEnergy(now)
	beforeAction := observe(ctx, s, &p, len(before) == 0)
	reply := run(&p, now)
	if p.contest != nil && p.contest.err != nil {
		return Reply{}, p.contest.err
	}
	if p.fuel != nil && p.fuel.err != nil {
		return Reply{}, p.fuel.err
	}
	if reply.Code != 1 {
		return reply, nil
	}
	p.advanceEnergy(now)
	if p.publish != nil {
		if err = p.publish(); err != nil {
			return Reply{}, err
		}
	}
	if !p.valid(id) {
		return Reply{}, errors.New("invalid mutation")
	}
	for _, campaign := range p.claimedCampaigns {
		if _, err = tx.ExecContext(ctx, "UPDATE event_grants SET collected=? WHERE player=? AND campaign=?", now, id, campaign); err != nil {
			return Reply{}, err
		}
	}
	if beforeAction != nil {
		if err = beforeAction.record(ctx, tx, &p, now); err != nil {
			return Reply{}, err
		}
	}
	// Record the full clear before rewinding. The winning receipt and
	// reset are committed in the same transaction.
	if p.Battle == nil {
		p.loopCruise()
	}
	p.ensureNamespace()
	if s.guildChat && previous != p.chatMembership() {
		if err = syncMember(tx, id, p.chatMembership(), now); err != nil {
			return Reply{}, err
		}
	}
	state, err := json.Marshal(&p)
	if err != nil {
		return Reply{}, err
	}
	if !bytes.Equal(before, state) {
		_, err = tx.ExecContext(ctx, "INSERT INTO players(pvid,state) VALUES(?,?) ON CONFLICT(pvid) DO UPDATE SET state=excluded.state", id, state)
		if err != nil {
			return Reply{}, err
		}
	}
	// Reject a battle if processing itself crossed the UTC boundary.
	if p.contest != nil && (a.path == "/arena/BattleStart" || a.path == "/arena/BattleComplete") && clubSeason(s.now().Unix()) != p.contest.season {
		return reject("Fight Club season closed"), nil
	}
	return reply, tx.Commit()
}
