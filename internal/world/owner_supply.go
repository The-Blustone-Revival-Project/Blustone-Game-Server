// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// One campaign per broker job. No recipient expansion, save scans or remote
// calls inside the transaction. Only a player's own inbox allocates local IDs.
const supplySchema = `
CREATE TABLE IF NOT EXISTS event_grants(grant_id TEXT PRIMARY KEY,player INTEGER NOT NULL,campaign INTEGER UNIQUE,received INTEGER NOT NULL,collected INTEGER);
CREATE INDEX IF NOT EXISTS event_player ON event_grants(player);
CREATE TABLE IF NOT EXISTS supply_campaigns(
 id INTEGER PRIMARY KEY AUTOINCREMENT, job TEXT UNIQUE NOT NULL,
 created_ms INTEGER NOT NULL, expires INTEGER NOT NULL, target INTEGER NOT NULL,
 fuel INTEGER NOT NULL,manda INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS supply_reset_blocks(
 pvid INTEGER NOT NULL, campaign INTEGER NOT NULL, PRIMARY KEY(pvid,campaign));
CREATE INDEX IF NOT EXISTS supply_block_campaign ON supply_reset_blocks(campaign);
CREATE TRIGGER IF NOT EXISTS supply_remove_blocks AFTER DELETE ON supply_campaigns
 BEGIN DELETE FROM supply_reset_blocks WHERE campaign=OLD.id; END;
CREATE INDEX IF NOT EXISTS supply_expiry ON supply_campaigns(expires);
CREATE INDEX IF NOT EXISTS supply_target ON supply_campaigns(target,expires);`

// Upgrade existing offers in place. Their stored absolute deadlines stay valid.
func installSupplySchema(db *sql.DB) error {
	if _, err := db.Exec(supplySchema); err != nil {
		return err
	}
	for _, name := range []string{"starts", "login_end", "lifetime", "message", "items"} {
		var missing bool
		if err := db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM pragma_table_info('supply_campaigns') WHERE name=?)", name).Scan(&missing); err != nil {
			return err
		}
		if missing {
			spec := " INTEGER NOT NULL DEFAULT 0"
			if name == "message" || name == "items" {
				spec = " TEXT NOT NULL DEFAULT ''"
			}
			if _, err := db.Exec("ALTER TABLE supply_campaigns ADD COLUMN " + name + spec); err != nil {
				return err
			}
		}
	}
	return nil
}

// Read once at startup. A campaign freezes the advertised claim period.
func (s *Store) ConfigureSupplyTiming(lifetime, cleanup string) error {
	parse := func(raw string, fallback, limit time.Duration) (time.Duration, error) {
		if raw == "" {
			return fallback, nil
		}
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Minute || d > limit || d%time.Second != 0 {
			return 0, fmt.Errorf("invalid supply duration")
		}
		return d, nil
	}
	d, err := parse(lifetime, 7*24*time.Hour, 365*24*time.Hour)
	if err != nil {
		return err
	}
	interval, err := parse(cleanup, time.Hour, 24*time.Hour)
	if err != nil {
		return err
	}
	s.supplyLifetime = int64(d / time.Second)
	s.supplyCleanup = interval
	return nil
}

// The worker checks the catalog at installation. Existing offers retain
// the exact ID/quantity pairs approved at that time.
func decodeBundle(raw string, catalog map[string]string) (map[string]int, bool) {
	values := map[string]int{}
	if raw == "" {
		return values, true
	}
	for _, part := range strings.Split(raw, ",") {
		id, s, ok := strings.Cut(part, ":")
		n, err := strconv.Atoi(s)
		if !ok || err != nil || n <= 0 || n > 100000 || strconv.Itoa(n) != s || id == "" || values[id] != 0 || len(values) >= 20 || (catalog != nil && catalog[id] == "") {
			return nil, false
		}
		values[id] = n
	}
	return values, true
}

func sortedRefs(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

type supplyReceipt struct {
	Deadline int64 `json:"deadline,omitempty"`
	ID       int   `json:"id"`
	Claimed  bool  `json:"claimed"`
}
type supplyOffer struct {
	title             string
	campaign, expires int64
	fuel, manda       int
	items             string
}

func (p *Player) loadOffers(ctx context.Context, tx *sql.Tx, now int64, path string) error {
	// Event rewards require lobby entry. An inbox refresh can only redisplay
	// an existing event receipt. Scheduled broadcasts snapshot saves at opening.
	rows, err := tx.QueryContext(ctx, `SELECT id,expires,fuel,manda,login_end,lifetime,message,items FROM supply_campaigns c
 WHERE target IN(0,?) AND expires>? AND starts<=?
 AND (login_end>0 OR (CASE WHEN target=0 AND starts>0 THEN starts*1000 ELSE created_ms END)>?)
 AND NOT EXISTS(SELECT 1 FROM supply_reset_blocks WHERE pvid=? AND campaign=c.id)
 ORDER BY id`, p.PVID, now, now, p.SupplyBornMS, p.PVID)
	if err != nil {
		return err
	}
	defer rows.Close()
	current := map[int64]supplyReceipt{}
	for rows.Next() {
		var o supplyOffer
		var end, lifetime int64
		if err := rows.Scan(&o.campaign, &o.expires, &o.fuel, &o.manda, &end, &lifetime, &o.title, &o.items); err != nil {
			return err
		}
		if o.title == "" {
			o.title = "World supplies"
		}
		r, ok := p.Inbox[o.campaign]
		if end > 0 {
			if !ok {
				if path != "/lobby/Enter" || now >= end {
					continue
				}
				r.Deadline = now + lifetime
			}
			// Keep expired receipts until campaign cleanup to prevent requalification.
			if r.Deadline <= now {
				current[o.campaign] = r
				continue
			}
			o.expires = r.Deadline
		}
		if !ok && path == "/supply/SpecialListReward" {
			continue
		}
		if !ok {
			r.ID = p.NextID
			p.NextID++
		}
		current[o.campaign] = r
		if !r.Claimed {
			p.offers = append(p.offers, o)
		}
	}
	p.Inbox = current
	return rows.Err()
}

// ParseSpecialSupply iterates gem_list as native JSON. A string "[]" can
// become one phantom gem. Items, cards and skins are string-encoded lists.
func (p *Player) inboxRows(now int64) []Object {
	rows := p.Supply.specials(now)
	for _, o := range p.offers {
		r := p.Inbox[o.campaign]
		bundle, _ := decodeBundle(o.items, nil)
		stack := []Object{}
		for _, ref := range sortedRefs(bundle) {
			if ref != "RP1" && ref != "FC1" && ref != "BP1" {
				stack = append(stack, Object{"id": ref, "qty": bundle[ref]})
			}
		}
		encoded, _ := json.Marshal(stack)
		rows = append(rows, Object{"id": r.ID, "expire_date": o.expires, "npc_id": "N001", "title": o.title,
			"gold": bundle["RP1"], "ap": o.fuel, "free_iap": o.manda, "iap": 0, "bp": bundle["BP1"], "honor": bundle["FC1"], "user_exp": 0, "vip_exp": 0,
			"is_skin_duplicate": 0, "str_id": "", "str_param": "", "item_list": string(encoded), "card_list": "[]", "gem_list": []Object{}, "skin_list": "[]"})
	}
	return rows
}

func (p *Player) claimInbox(ids []int, now int64) Reply {
	if len(ids) == 0 || len(ids) > len(p.offers)+2+len(p.Supply.CruiseParcels)+len(p.Supply.EpisodeParcels) {
		return reject("invalid parcel list")
	}
	byID := map[int]supplyOffer{}
	for _, o := range p.offers {
		byID[p.Inbox[o.campaign].ID] = o
	}
	var total gift
	stacks := map[string]int{}
	cruise := make(map[int]bool, len(p.Supply.CruiseParcels))
	for _, id := range p.Supply.CruiseParcels {
		cruise[id] = true
	}
	episodes := make(map[int]episodeParcel, len(p.Supply.EpisodeParcels))
	for _, parcel := range p.Supply.EpisodeParcels {
		episodes[parcel.ID] = parcel
	}
	vincentCount := 0
	legend := false
	for _, id := range ids {
		if parcel, ok := episodes[id]; ok {
			delete(episodes, id)
			total.gold += parcel.Gold
			total.free += parcel.Free
			continue
		}
		if cruise[id] {
			delete(cruise, id)
			vincentCount++
			for _, material := range cruiseMaterials {
				stacks[material.ID] += material.Qty
			}
			continue
		}
		if id > 0 && id == p.Supply.VincentParcel {
			if p.VincentGranted || legend {
				return reject("invalid parcel list")
			}
			legend = true
			vincentCount++
			continue
		}
		if id == p.Supply.ParcelID && len(p.Supply.welcomeParcel(now)) == 1 {
			p.Supply.Collected = true
			total.gold += 250
			continue
		}
		o, ok := byID[id]
		if !ok || o.expires <= now {
			return reject("invalid parcel list")
		}
		delete(byID, id)
		bundle, valid := decodeBundle(o.items, nil)
		if !valid {
			return reject("invalid parcel contents")
		}
		for ref, n := range bundle {
			stacks[ref] += n
		}
		total.ap += o.fuel
		total.free += o.manda
		r := p.Inbox[o.campaign]
		r.Claimed = true
		p.claimedCampaigns = append(p.claimedCampaigns, o.campaign)
		p.Inbox[o.campaign] = r
	}
	total.gold += stacks["RP1"]
	bp, honor := stacks["BP1"], stacks["FC1"]
	for _, key := range []string{"RP1", "BP1", "FC1"} {
		delete(stacks, key)
	}
	for _, item := range p.Items {
		if item.Lock == 0 && item.Qty > 2147483647-stacks[item.Ref] {
			return reject("item capacity")
		}
	}
	if p.BP > 2147483647-bp || p.Club.Honor > 2147483647-honor || p.AP > 2147483647-total.ap || p.Free > 2147483647-total.free || p.Gold > 2147483647-total.gold {
		return reject("wallet full")
	}
	if vincentCount > 0 && vincentCount > p.hunterSlotsLeft() {
		return reject("inventory full")
	}
	p.Supply.EpisodeParcels = slices.DeleteFunc(p.Supply.EpisodeParcels, func(parcel episodeParcel) bool {
		_, pending := episodes[parcel.ID]
		return !pending
	})
	out := p.collect(total, now)
	if vincentCount > 0 {
		cards := make([]Object, 0, vincentCount)
		for range vincentCount {
			id := p.issue(vincentRef, vincentRank, 0, now)
			cards = append(cards, p.card(id).wire())
		}
		out["card"] = cards
		p.Supply.CruiseParcels = slices.DeleteFunc(p.Supply.CruiseParcels, func(id int) bool { return !cruise[id] })
	}
	if legend {
		p.VincentGranted = true
		p.Supply.VincentParcel = 0
	}
	user := out["user"].(Object)
	if bp > 0 {
		user["bp"] = pair(p.BP, p.BP+bp)
		p.BP += bp
		user["bp_charge_time"] = p.chargeTime("bp")
	}
	if honor > 0 {
		user["honor"] = pair(p.Club.Honor, p.Club.Honor+honor)
		p.Club.Honor += honor
	}
	items := []Object{}
	for _, ref := range sortedRefs(stacks) {
		items = append(items, p.grantStack(ref, stacks[ref]))
	}
	out["item"] = items
	out["target_inst_id"], out["gem"], out["skin"] = ids, []Object{}, []Object{}
	return ok(out)
}

func (w *ErasureWorker) RunSupplies(ctx context.Context, log *slog.Logger, pv *Integration) {
	if pv == nil || !strings.HasSuffix(w.base, fmt.Sprintf("/v1/account-delete-world-%d/", pv.world)) {
		log.Error("supply_world_mismatch")
		return
	}
	q := *w
	id := fmt.Sprint(pv.world)
	q.base = strings.TrimSuffix(q.base, "/v1/account-delete-world-"+id+"/") + "/v1/supply-world-" + id + "/"
	var next time.Time
	for ctx.Err() == nil {
		if now := q.store.now(); !now.Before(next) {
			if _, err := q.store.db.ExecContext(ctx, "DELETE FROM supply_campaigns WHERE expires<=?", now.Unix()); err != nil {
				log.Warn("supply_cleanup_pending")
			}
			next = now.Add(q.store.supplyCleanup)
		}
		delay := 2 * time.Second
		if err := q.consumeJob(ctx, pv.installSupply); err != nil {
			log.Warn("supply_distribution_pending")
			delay = 10 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (i *Integration) installSupply(ctx context.Context, j delivery) error {
	p := j.Payload
	grant, hasGrant := p["grant_id"]
	if hasGrant {
		if len(grant) != 43 || !jobToken.MatchString(grant) || p["audience"] != "player" {
			return invalidJob
		}
		p = maps.Clone(p)
		delete(p, "grant_id")
	}
	raw, hasItems := p["items"]
	bundle, valid := decodeBundle(raw, i.store.supplyItems)
	if !valid || (hasItems && (raw == "" || i.store.supplyItems == nil || len(p) != 12)) || (!hasItems && len(p) != 11) || !validSupplyMessage(p["message"]) || !jobToken.MatchString(j.ID) || p["type"] != "world.supply.v1" || p["server_id"] != fmt.Sprint(i.world) || p["authority"] == "" {
		return invalidJob
	}
	var target, fuel, manda, start, end, lifetime int64
	for key, dest := range map[string]*int64{"starts_at": &start, "ends_at": &end, "claim_seconds": &lifetime, "pvid": &target, "fuel": &fuel, "free_manda": &manda} {
		n, e := strconv.ParseInt(p[key], 10, 64)
		if e != nil || n < 0 || fmt.Sprint(n) != p[key] {
			return invalidJob
		}
		*dest = n
	}
	if fuel > 100000 || manda > 100000 || (fuel+manda == 0 && len(bundle) == 0) || target > 4294967295 {
		return invalidJob
	}
	fixedDeadline := p["audience"] == "all" && end != 0
	if lifetime != i.store.supplyLifetime || end > 2147483647 || (!fixedDeadline && max(start, end) > 2147483647-lifetime) {
		return invalidJob
	}
	switch p["audience"] {
	case "login":
		if target != 0 || end <= start || end <= i.store.now().Unix() {
			return invalidJob
		}
	case "all":
		if target != 0 || (fixedDeadline && end <= max(start, j.Scheduled/1000)) {
			return invalidJob
		}
	case "player":
		if target == 0 || end != 0 {
			return invalidJob
		}
	default:
		return invalidJob
	}
	var auth struct {
		World     int32  `json:"world_id"`
		Authority string `json:"supply_authority"`
	}
	if err := i.post(ctx, "world-ready", Object{}, &auth); err != nil {
		return err
	}
	if auth.World != i.world || auth.Authority != p["authority"] {
		return invalidJob
	}
	tx, err := i.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := i.store.now().UnixMilli()
	if !i.store.SuppliesEnabled || j.Scheduled <= 0 || j.Scheduled > now || j.Expires <= now || j.Until <= now || j.Expires-j.Scheduled > 300000 {
		return invalidJob
	}
	expires := max(j.Scheduled/1000, start, end) + lifetime
	loginEnd := end
	if fixedDeadline {
		if end <= now/1000 {
			return invalidJob
		}
		// A shared expiry must never activate per-login eligibility.
		expires, loginEnd = end, 0
	}
	// An erased person's delayed job must not recreate a personal record.
	// The broker forgets old submission keys. Keep a separate receipt past
	// campaign expiry so a delayed retry can never create a second parcel.
	if hasGrant {
		var old int64
		err = tx.QueryRow("SELECT player FROM event_grants WHERE grant_id=?", grant).Scan(&old)
		if err == nil {
			if old != target {
				return invalidJob
			}
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO supply_campaigns(job,created_ms,expires,target,fuel,manda,starts,login_end,lifetime,message,items)
 SELECT ?,?,?,?,?,?,?,?,?,?,? WHERE ?=0 OR EXISTS(SELECT 1 FROM players WHERE pvid=?)
 ON CONFLICT(job) DO NOTHING`, j.ID, j.Scheduled, expires, target, fuel, manda, start, loginEnd, lifetime, p["message"], raw, target, target)
	if err != nil {
		return err
	}
	if hasGrant {
		_, err = tx.ExecContext(ctx, "INSERT INTO event_grants SELECT ?,target,id,?,NULL FROM supply_campaigns WHERE job=? AND target=?", grant, now/1000, j.ID, target)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// The native supply title is a single line. Exclude markup, format
// placeholders and invisible control characters.
func validSupplyMessage(text string) bool {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 48 || text != strings.TrimSpace(text) || strings.ContainsAny(text, "<>%") {
		return false
	}
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}
