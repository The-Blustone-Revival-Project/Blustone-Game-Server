// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// The stock guild UI assumes five helpers. See docs/balance-evidence.md.
const maxFuelHelpers = 5
const defaultFuelPerHelp = 12

// The two public guilds share rooms. Every private charter has client ID
// 13, so a founder-specific room is essential to prevent cross-charter chat.
type chatMember struct {
	Guild int64
	ID    string
}

func (p *Player) chatMembership() chatMember {
	m := p.Guild
	if m.Joined <= 0 || m.ID < 11 || m.ID > 13 || p.InstanceNamespace == "" {
		return chatMember{}
	}
	room := int64(m.ID)
	if m.ID == 13 {
		room = 1<<32 + int64(p.PVID)
	}
	key := fmt.Sprintf("%s/%d/%d/%d/%d", p.InstanceNamespace, p.PVID, room, m.Joined, m.Serial)
	return chatMember{room, fmt.Sprintf("%x", sha256.Sum256([]byte(key)))}
}

func (i *Integration) guildMembership(w http.ResponseWriter, r *http.Request) {
	if !trusted(r, i.chatIdentity) {
		w.WriteHeader(403)
		return
	}
	var q struct {
		World int32
		PVID  uint32
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(&struct{}{}) != io.EOF || q.World != i.world || q.PVID == 0 {
		w.WriteHeader(400)
		return
	}
	if !i.store.guildChat || !i.admit {
		w.WriteHeader(503)
		return
	}
	var m chatMember
	err := i.store.db.QueryRowContext(r.Context(), "SELECT guild,token FROM chat_members WHERE pvid=?", q.PVID).Scan(&m.Guild, &m.ID)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(404)
		return
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(m)
}

// Rebuild the index from committed saves on startup, including saves made
// before chat existed. Queue messages never create membership.
func (s *Store) installGuildChat(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.Exec(`CREATE TABLE IF NOT EXISTS chat_members(pvid INTEGER PRIMARY KEY,guild INTEGER,token TEXT);
 CREATE INDEX IF NOT EXISTS chat_rooms ON chat_members(guild);
 CREATE TABLE IF NOT EXISTS fuel_requests(id INTEGER PRIMARY KEY AUTOINCREMENT,pvid INTEGER UNIQUE,guild INTEGER,created INTEGER,expires INTEGER);
 CREATE TABLE IF NOT EXISTS fuel_help(request INTEGER,helper INTEGER,PRIMARY KEY(request,helper));
 CREATE TABLE IF NOT EXISTS guild_outbox(id INTEGER PRIMARY KEY AUTOINCREMENT,target INTEGER,source INTEGER,payload BLOB,expires INTEGER);
 CREATE INDEX IF NOT EXISTS guild_target ON guild_outbox(target);
 CREATE INDEX IF NOT EXISTS guild_source ON guild_outbox(source);
 -- Retain each occupied slot until expiry without retaining a deleted
 -- helper's identity. Negative slot numbers cannot be player IDs.
 CREATE TRIGGER IF NOT EXISTS anonymize_fuel_help BEFORE DELETE ON players BEGIN
 UPDATE fuel_help SET helper=(SELECT min(0,min(h.helper))-1 FROM fuel_help h
 WHERE h.request=fuel_help.request) WHERE helper=old.pvid;
 END;
 CREATE TRIGGER IF NOT EXISTS guild_player_delete AFTER DELETE ON players BEGIN
 DELETE FROM chat_members WHERE pvid=old.pvid;
 DELETE FROM fuel_help WHERE helper=old.pvid OR request IN (SELECT id FROM fuel_requests WHERE pvid=old.pvid);
 DELETE FROM fuel_requests WHERE pvid=old.pvid;
 DELETE FROM guild_outbox WHERE source=old.pvid OR (target=old.pvid AND source<>0);
 END;`)
	if e != nil {
		return e
	}
	rows, e := tx.Query("SELECT pvid,state FROM players")
	if e != nil {
		return e
	}
	members := map[uint32]chatMember{}
	for rows.Next() {
		var id uint32
		var data []byte
		var p Player
		if e = rows.Scan(&id, &data); e != nil {
			rows.Close()
			return e
		}
		if json.Unmarshal(data, &p) != nil || p.PVID != id || !p.Guild.valid() {
			rows.Close()
			return invalidJob
		}
		members[id] = p.chatMembership()
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM chat_members WHERE pvid NOT IN (SELECT pvid FROM players)"); e != nil {
		return e
	}
	for id, m := range members {
		if e = syncMember(tx, id, m, s.now().Unix()); e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if s.fuelPerHelp == 0 {
		s.fuelPerHelp = defaultFuelPerHelp
	}
	s.guildChat = true
	return nil
}

func syncMember(tx *sql.Tx, id uint32, m chatMember, now int64) error {
	var old chatMember
	err := tx.QueryRow("SELECT guild,token FROM chat_members WHERE pvid=?", id).Scan(&old.Guild, &old.ID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if old == m {
		return nil
	}
	if old.ID != "" {
		if err = removeMember(tx, id); err != nil {
			return err
		}
		if err = enqueueGuild(tx, id, 0, old, now+600, nil); err != nil {
			return err
		}
	}
	if m.ID != "" {
		_, err = tx.Exec("INSERT INTO chat_members VALUES(?,?,?)", id, m.Guild, m.ID)
		return err
	}
	return nil
}
func removeMember(tx *sql.Tx, id uint32) error {
	// Retire the request until midnight. Leaving and rejoining must not
	// mint another request or make the old one visible to the new room.
	for _, q := range []string{
		"DELETE FROM chat_members WHERE pvid=?",
		"DELETE FROM fuel_help WHERE request IN (SELECT id FROM fuel_requests WHERE pvid=?)",
		"UPDATE fuel_requests SET guild=0 WHERE pvid=?",
		"DELETE FROM guild_outbox WHERE source=?",
		"DELETE FROM guild_outbox WHERE target=? AND source<>0",
	} {
		if _, e := tx.Exec(q, id); e != nil {
			return e
		}
	}
	return nil
}

type fuelAction struct {
	ctx   context.Context
	tx    *sql.Tx
	store *Store
	err   error
}
type fuelRow struct {
	id               int64
	owner            uint32
	created, expires int64
	count, used      int
}

// HTTP is the only authority for giving fuel. Requester credit, supporter
// contribution, the uniqueness receipt and all updates commit together.
func (a *fuelAction) apply(p *Player, f url.Values, now int64, give bool, out Object) bool {
	m := p.chatMembership()
	if m.ID == "" {
		return false
	}
	if give {
		id, ok := number(f, "request_id")
		if !ok || id < 1 || p.Guild.Contribution > 2147483537 {
			return false
		}
		a.err = a.support(p, m, id, now)
		if errors.Is(a.err, errFuelUnavailable) {
			a.err = nil
			return false
		}
		if a.err != nil {
			return false
		}
		p.Guild.Contribution += 10
	}
	rows, e := a.tx.Query(`SELECT r.id,r.pvid,r.created,r.expires,count(h.helper),coalesce(max(h.helper=?),0)
 FROM fuel_requests r LEFT JOIN fuel_help h ON h.request=r.id WHERE r.guild=? AND r.expires>? GROUP BY r.id ORDER BY r.id`, p.PVID, m.Guild, now)
	if e != nil {
		a.err = e
		return false
	}
	defer rows.Close()
	list := []Object{}
	for rows.Next() {
		var v fuelRow
		if a.err = rows.Scan(&v.id, &v.owner, &v.created, &v.expires, &v.count, &v.used); a.err != nil {
			return false
		}
		list = append(list, Object{"pvid": v.owner, "id": v.id, "regdate": v.created, "expdate": v.expires, "supports": v.count, "supported": v.used, "type": 1})
	}
	out["fuel_requests"] = list
	a.err = rows.Err()
	return a.err == nil
}

var errFuelUnavailable = errors.New("fuel request unavailable")

func (a *fuelAction) support(p *Player, m chatMember, id int, now int64) error {
	var owner uint32
	var data []byte
	e := a.tx.QueryRow(`SELECT r.pvid,p.state FROM fuel_requests r JOIN players p ON p.pvid=r.pvid WHERE r.id=? AND r.guild=? AND r.expires>? AND r.pvid<>?`, id, m.Guild, now, p.PVID).Scan(&owner, &data)
	if e == sql.ErrNoRows {
		return errFuelUnavailable
	}
	if e != nil {
		return e
	}
	var target Player
	if json.Unmarshal(data, &target) != nil || !target.valid(owner) || target.chatMembership().Guild != m.Guild || target.AP > 2147483647-a.store.fuelPerHelp {
		return errFuelUnavailable
	}
	// Reserve a slot in the same transaction as both player updates.
	result, e := a.tx.Exec(`INSERT OR IGNORE INTO fuel_help(request,helper)
		SELECT ?,? WHERE (SELECT count(*) FROM fuel_help WHERE request=?) < ?`,
		id, p.PVID, id, maxFuelHelpers)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errFuelUnavailable
	}
	target.advanceEnergy(now)
	before := observe(withAction(a.ctx, "/guild/ReceiveFuel", nil), a.store, &target, false)
	target.AP += a.store.fuelPerHelp
	p.countEvent("support_provided", 1)
	target.advanceEnergy(now)
	if before != nil {
		if e = before.record(a.ctx, a.tx, &target, now); e != nil {
			return e
		}
	}
	data, e = json.Marshal(target)
	if e != nil {
		return e
	}
	if _, e = a.tx.Exec("UPDATE players SET state=? WHERE pvid=?", data, owner); e != nil {
		return e
	}
	return publishFuel(a.tx, int64(id), now)
}
