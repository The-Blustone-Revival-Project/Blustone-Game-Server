// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// One campaign per broker job. No recipient expansion, save scans or remote
// calls inside the transaction. Only a player's own inbox allocates local IDs.
const supplySchema = `
CREATE TABLE IF NOT EXISTS supply_campaigns(
 id INTEGER PRIMARY KEY AUTOINCREMENT, job TEXT UNIQUE NOT NULL,
 created_ms INTEGER NOT NULL, expires INTEGER NOT NULL, target INTEGER NOT NULL,
  fuel INTEGER NOT NULL,manda INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS supply_expiry ON supply_campaigns(expires);
CREATE INDEX IF NOT EXISTS supply_target ON supply_campaigns(target,expires);`

type supplyReceipt struct {
	ID      int  `json:"id"`
	Claimed bool `json:"claimed"`
}
type supplyOffer struct {
	campaign, expires int64
	fuel, manda       int
}

func (p *Player) loadOffers(ctx context.Context, tx *sql.Tx, now int64, listing bool) error {
	// A new or reset save cannot inherit an older offer.
	rows, err := tx.QueryContext(ctx, `SELECT id,expires,fuel,manda FROM supply_campaigns c
 WHERE target IN(0,?) AND expires>? AND created_ms>? ORDER BY id`, p.PVID, now, p.SupplyBornMS)
	if err != nil {
		return err
	}
	defer rows.Close()
	current := map[int64]supplyReceipt{}
	for rows.Next() {
		var o supplyOffer
		if err := rows.Scan(&o.campaign, &o.expires, &o.fuel, &o.manda); err != nil {
			return err
		}
		r, ok := p.Inbox[o.campaign]
		if !ok && !listing {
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

func (p *Player) inboxRows(now int64) []Object {
	rows := p.Supply.specials(now)
	for _, o := range p.offers {
		r := p.Inbox[o.campaign]
		rows = append(rows, Object{"id": r.ID, "expire_date": o.expires, "npc_id": "N001", "title": "World supplies",
			"gold": 0, "ap": o.fuel, "free_iap": o.manda, "iap": 0, "bp": 0, "honor": 0, "user_exp": 0, "vip_exp": 0,
			"is_skin_duplicate": 0, "str_id": "", "str_param": "", "item_list": "[]", "card_list": "[]", "gem_list": "[]", "skin_list": "[]"})
	}
	return rows
}

func (p *Player) claimInbox(ids []int, now int64) Reply {
	if len(ids) == 0 || len(ids) > len(p.offers)+1 {
		return reject("invalid parcel list")
	}
	byID := map[int]supplyOffer{}
	for _, o := range p.offers {
		byID[p.Inbox[o.campaign].ID] = o
	}
	var total gift
	for _, id := range ids {
		if id == p.Supply.ParcelID && len(p.Supply.welcomeParcel(now)) == 1 {
			p.Supply.Collected = true
			total.gold = 250
			continue
		}
		o, ok := byID[id]
		if !ok || o.expires <= now {
			return reject("invalid parcel list")
		}
		delete(byID, id)
		total.ap += o.fuel
		total.free += o.manda
		p.Inbox[o.campaign] = supplyReceipt{ID: id, Claimed: true}
	}
	if p.AP > 2147483647-total.ap || p.Free > 2147483647-total.free || p.Gold > 2147483647-total.gold {
		return reject("wallet full")
	}
	out := p.collect(total, now)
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
			next = now.Add(time.Hour)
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
	if len(p) != 7 || !jobToken.MatchString(j.ID) || p["type"] != "world.supply.v1" || p["server_id"] != fmt.Sprint(i.world) || p["authority"] == "" {
		return invalidJob
	}
	var target, fuel, manda int64
	for key, dest := range map[string]*int64{"pvid": &target, "fuel": &fuel, "free_manda": &manda} {
		n, e := strconv.ParseInt(p[key], 10, 64)
		if e != nil || n < 0 || fmt.Sprint(n) != p[key] {
			return invalidJob
		}
		*dest = n
	}
	if fuel > 100000 || manda > 100000 || fuel+manda == 0 || target > 4294967295 {
		return invalidJob
	}
	switch p["audience"] {
	case "all":
		if target != 0 {
			return invalidJob
		}
	case "player":
		if target == 0 {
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
	// An erased person's delayed job must not recreate a personal record.
	_, err = tx.ExecContext(ctx, `INSERT INTO supply_campaigns(job,created_ms,expires,target,fuel,manda)
 SELECT ?,?,?,?,?,? WHERE ?=0 OR EXISTS(SELECT 1 FROM players WHERE pvid=?)
 ON CONFLICT(job) DO NOTHING`, j.ID, j.Scheduled, j.Scheduled/1000+7*daySeconds, target, fuel, manda, target, target)
	if err != nil {
		return err
	}
	return tx.Commit()
}
