// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Snapshot per recipient because supported is personal. An old membership
// cannot receive updates intended for a later join, even on broker retry.
func enqueueGuild(tx *sql.Tx, target, source uint32, m chatMember, expires int64, v map[string]string) error {
	if v == nil {
		v = map[string]string{"type": "guild.expel.v1"}
	}
	v["pvid"] = fmt.Sprint(target)
	v["membership"] = m.ID
	v["guild"] = fmt.Sprint(m.Guild)
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO guild_outbox(target,source,payload,expires) VALUES(?,?,?,?)", target, source, b, expires)
	return e
}
func publishFuel(tx *sql.Tx, id, now int64) error {
	var owner uint32
	var guild, created, expires int64
	var count int
	e := tx.QueryRow(`SELECT pvid,guild,created,expires,(SELECT count(*) FROM fuel_help WHERE request=r.id) FROM fuel_requests r WHERE id=?`, id).Scan(&owner, &guild, &created, &expires, &count)
	if e != nil {
		return e
	}
	rows, e := tx.Query(`SELECT pvid,token,EXISTS(SELECT 1 FROM fuel_help WHERE request=? AND helper=m.pvid) FROM chat_members m WHERE guild=?`, id, guild)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var target uint32
		var token string
		var used int
		if e = rows.Scan(&target, &token, &used); e != nil {
			return e
		}
		v := map[string]string{"type": "guild.fuel.v1", "requester": fmt.Sprint(owner), "id": fmt.Sprint(id), "regdate": fmt.Sprint(created), "expdate": fmt.Sprint(expires), "supports": fmt.Sprint(count), "supported": fmt.Sprint(used)}
		if e = enqueueGuild(tx, target, owner, chatMember{guild, token}, min(expires, now+120), v); e != nil {
			return e
		}
	}
	return rows.Err()
}

func pruneFuel(tx *sql.Tx, now int64) error {
	for _, q := range []string{"DELETE FROM guild_outbox WHERE expires<=?", "DELETE FROM fuel_help WHERE request IN (SELECT id FROM fuel_requests WHERE expires<=?)", "DELETE FROM fuel_requests WHERE expires<=?"} {
		if _, e := tx.Exec(q, now); e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) requestGuildFuel(ctx context.Context, world string, j delivery) error {
	v := j.Payload
	id, e := strconv.ParseUint(v["pvid"], 10, 32)
	if e != nil || id == 0 || fmt.Sprint(id) != v["pvid"] || v["world"] != world || v["type"] != "guild.request_fuel.v1" || len(v) != 5 || j.Expires == 0 {
		return invalidJob
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := s.now().Unix()
	if j.Expires <= now*1000 {
		return nil
	}
	var m chatMember
	e = tx.QueryRow("SELECT guild,token FROM chat_members WHERE pvid=?", id).Scan(&m.Guild, &m.ID)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if fmt.Sprint(m.Guild) != v["guild"] || m.ID != v["membership"] {
		return nil
	}
	var offset int64
	if e = tx.QueryRow("SELECT coalesce(json_extract(CAST(state AS TEXT),'$.Supply.LastOffset'),0) FROM players WHERE pvid=?", id).Scan(&offset); e != nil {
		return e
	}
	clock := Calendar{Clock: &activityClock{Offset: offset}}
	day := clock.rewardDay(now)
	if clock.rewardDay(j.Scheduled/1000) != day {
		return nil
	}
	if e = pruneFuel(tx, now); e != nil {
		return e
	}
	// A second delivery or button tap can't extend the request.
	result, e := tx.Exec("INSERT OR IGNORE INTO fuel_requests(pvid,guild,created,expires) VALUES(?,?,?,?)", id, m.Guild, now, clock.dayStart(day+1))
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n == 1 {
		if s.track {
			if e = updateJourney(ctx, tx, id, func(j *journey) {
				j.Lifetime.counters()["support_requested"]++
				j.Run.counters()["support_requested"]++
			}); e != nil {
				return e
			}
		}
		req, e := result.LastInsertId()
		if e != nil {
			return e
		}
		if e = publishFuel(tx, req, now); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// No network I/O while the single SQLite writer is held. A lost HTTP
// response retries the same event key and the chat consumer deduplicates.
func (w *ErasureWorker) sendGuild(ctx context.Context, world string) error {
	var id, expires int64
	var payload []byte
	now := w.store.now().Unix()
	e := w.store.db.QueryRowContext(ctx, "SELECT id,payload,expires FROM guild_outbox WHERE expires>? ORDER BY (source=0) DESC,id LIMIT 1", now).Scan(&id, &payload, &expires)
	if e != nil {
		return e
	}
	var v map[string]string
	if json.Unmarshal(payload, &v) != nil {
		return invalidJob
	}
	v["world"] = world
	// The broker compares the entire body on retries, including the lifetime.
	ttl := int64(120)
	if v["type"] == "guild.expel.v1" {
		ttl = 600
	}
	data, _ := json.Marshal(map[string]any{"payload": v, "at": time.Unix(expires-ttl, 0).UTC(), "ttl_seconds": ttl})
	req, e := http.NewRequestWithContext(ctx, "POST", w.base+"submit", bytes.NewReader(data))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s/%d/%s", world, id, payload))))
	res, e := w.client.Do(req)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return invalidJob
	}
	_, e = w.store.db.ExecContext(ctx, "DELETE FROM guild_outbox WHERE id=?", id)
	return e
}

func (w *ErasureWorker) StartGuildChat(ctx context.Context, log *slog.Logger, world, amount string) error {
	if amount != "" {
		n, err := strconv.Atoi(amount)
		if err != nil || n < 1 || n > 1000 {
			return invalidJob
		}
		w.store.fuelPerHelp = n
	}
	base, ok := strings.CutSuffix(w.base, "account-delete-world-"+world+"/")
	if !ok {
		return invalidJob
	}
	if e := w.store.installGuildChat(ctx); e != nil {
		return e
	}
	in, out := *w, *w
	in.base = base + "guild-fuel-" + world + "/"
	out.base = base + "guild-chat-" + world + "/"
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if e := in.consumeJob(ctx, func(ctx context.Context, j delivery) error { return w.store.requestGuildFuel(ctx, world, j) }); e != nil && ctx.Err() == nil {
					log.Warn("guild_fuel_pending")
				}
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var cleanup int64
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				now := w.store.now().Unix()
				if cleanup <= now {
					tx, e := w.store.db.BeginTx(ctx, nil)
					if e == nil {
						e = pruneFuel(tx, now)
						if e == nil {
							e = tx.Commit()
						} else {
							tx.Rollback()
						}
					}
					if e == nil {
						cleanup = now + 60
					} else {
						log.Warn("guild_cleanup_pending")
					}
				}
				for range 64 {
					if e := out.sendGuild(ctx, world); e != nil {
						if e != sql.ErrNoRows && ctx.Err() == nil {
							log.Warn("guild_delivery_pending")
						}
						break
					}
				}
			}
		}
	}()
	return nil
}
