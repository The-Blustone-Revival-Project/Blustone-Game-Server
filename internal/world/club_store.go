// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Keep results, currency and invitations in the same SQLite transaction.
// The optional rank service is a disposable acceleration index only.
const clubSchema = `
CREATE TABLE IF NOT EXISTS fc_seasons(
 season INTEGER PRIMARY KEY, carry INTEGER NOT NULL, version TEXT NOT NULL DEFAULT (hex(randomblob(16))), closed INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS fc_scores(
 season INTEGER NOT NULL,id INTEGER NOT NULL,points INTEGER NOT NULL,at INTEGER NOT NULL,
 wins INTEGER DEFAULT 0, losses INTEGER DEFAULT 0, final INTEGER DEFAULT 0, claimed INTEGER DEFAULT 0,
 nick TEXT, img TEXT, msg TEXT, PRIMARY KEY(season,id));
CREATE INDEX IF NOT EXISTS fc_order ON fc_scores(season,points DESC,at,id);
CREATE INDEX IF NOT EXISTS fc_history ON fc_scores(season,final);
CREATE INDEX IF NOT EXISTS fc_due ON fc_scores(id,season) WHERE wins>0 AND claimed=0;
CREATE INDEX IF NOT EXISTS fc_owner ON fc_scores(id);
CREATE TABLE IF NOT EXISTS fc_defenses(id INTEGER PRIMARY KEY, body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS fc_battles(
 bid INTEGER PRIMARY KEY AUTOINCREMENT, season INTEGER NOT NULL, attacker INTEGER NOT NULL,
 defender INTEGER NOT NULL, revenge INTEGER NOT NULL, started INTEGER NOT NULL,
 finished INTEGER, won INTEGER, delta INTEGER, snapshot BLOB);
CREATE UNIQUE INDEX IF NOT EXISTS fc_one ON fc_battles(attacker) WHERE finished IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS fc_revenge ON fc_battles(revenge) WHERE revenge>0;
CREATE INDEX IF NOT EXISTS fc_incoming ON fc_battles(defender,season,bid DESC);
CREATE INDEX IF NOT EXISTS fc_outgoing ON fc_battles(attacker,season,bid DESC);
CREATE INDEX IF NOT EXISTS fc_unfinished ON fc_battles(season) WHERE finished IS NULL;
`

type competition struct {
	metrics rankingCounters
	carry   int
	index   *clubIndex
}
type contest struct {
	ctx   context.Context
	track bool
	*competition
	tx      *sql.Tx
	season  int64
	version string
	now     int64
	stamp   int64
	err     error
}

func (s *Store) EnableFightClub(carry string, socket string) error {
	if carry == "" {
		carry = "90"
	}
	n, e := strconv.Atoi(carry)
	if e != nil || n < 0 || n > 100 {
		return errors.New("invalid Fight Club carry percentage")
	}
	// File-backed worlds have one authoritative writer plus a bounded pool
	// of read-only WAL connections for leaderboard traffic.
	if s.dbPath != "" && s.dbPath != ":memory:" && !strings.Contains(s.dbPath, "?") {
		var mode string
		if e := s.db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); e != nil {
			return e
		}
		if mode != "wal" {
			return errors.New("Fight Club requires local WAL storage")
		}
		reads, e := sql.Open("sqlite", s.dbPath+"?_pragma=query_only(1)&_pragma=busy_timeout(2000)")
		if e != nil {
			return e
		}
		reads.SetMaxOpenConns(8)
		if e = reads.Ping(); e != nil {
			reads.Close()
			return e
		}
		s.clubReads = reads
	}
	s.competition = &competition{carry: n}
	if socket != "" {
		s.competition.index = newClubIndex(socket, s.db, &s.competition.metrics)
	}
	return nil
}

// Close each missed week, including when the world has been offline.
// Freeze the carry rule on creation. Archived order never depends on current names.
func (a *contest) roll() error {
	var last int64
	if err := a.tx.QueryRow("SELECT coalesce(max(season),0) FROM fc_seasons").Scan(&last); err != nil {
		return err
	}
	if last > a.season {
		return errors.New("Fight Club clock moved backwards")
	}
	if last == 0 {
		if _, err := a.tx.Exec("INSERT INTO fc_seasons(season,carry) VALUES(?,?)", a.season, a.carry); err != nil {
			return err
		}
		last = a.season
	}
	for ; last < a.season; last++ {
		boundary := ((last+1)*7 - 3) * daySeconds
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`WITH ordered AS MATERIALIZED (SELECT id,row_number() OVER(ORDER BY points DESC,at,id) AS r FROM fc_scores WHERE season=?)
 UPDATE fc_scores SET final=ordered.r FROM ordered WHERE fc_scores.season=? AND fc_scores.id=ordered.id`, []any{last, last}},
			{"UPDATE fc_seasons SET closed=1 WHERE season=?", []any{last}},
			{"UPDATE fc_battles SET finished=0,snapshot=NULL WHERE season=? AND finished IS NULL", []any{last}},
			{"INSERT INTO fc_seasons(season,carry) VALUES(?,?)", []any{last + 1, a.carry}},
			{`INSERT INTO fc_scores(season,id,points,at,nick,img,msg)
 SELECT ?,id,points*(SELECT carry FROM fc_seasons WHERE season=?)/100,?,nick,img,msg FROM fc_scores
 WHERE season=? AND points*(SELECT carry FROM fc_seasons WHERE season=?)/100>0`, []any{last + 1, last, boundary * 1e9, last, last}},
		} {
			if _, e := a.tx.Exec(q.sql, q.args...); e != nil {
				return e
			}
		}
	}
	return a.tx.QueryRow("SELECT version FROM fc_seasons WHERE season=?", a.season).Scan(&a.version)
}
func (s *Store) TickFightClub(ctx context.Context) error {
	if s.competition == nil {
		return nil
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	a := contest{competition: s.competition, tx: tx, season: clubSeason(s.now().Unix())}
	if e = a.roll(); e != nil {
		return e
	}
	return tx.Commit()
}
func (a *contest) prepare(p *Player, name, path string, stats hunterStats) error {
	c := &p.Club
	if !c.Live {
		// Never import simulated points or an NPC result into real standings.
		if c.Active != 0 {
			p.BP++
		}
		c.Live = true
		c.Active, c.ActiveTeam, c.Last, c.Pending, c.Previous, c.Practice = 0, nil, nil, nil, nil, nil
		c.Wins, c.Losses, c.Rating, c.Season, c.Next = 0, 0, 0, a.season, 0
	}
	if c.Season > a.season {
		return errors.New("future season")
	}
	if c.Season < a.season || c.Active != 0 {
		// Cancellation is persisted with the save on the next successful request,
		// even when BattleComplete itself was rejected and rolled back.
		if c.Active != 0 {
			var open bool
			if err := a.tx.QueryRow("SELECT EXISTS(SELECT 1 FROM fc_battles WHERE attacker=? AND defender=? AND season=? AND finished IS NULL)", p.PVID, c.Active, a.season).Scan(&open); err != nil {
				return err
			}
			if !open {
				p.BP++
				c.Active = 0
				c.ActiveTeam = nil
				c.Revenge = 0
			}
		}
		if c.Season < a.season {
			c.Season = a.season
			c.Wins, c.Losses, c.Rating, c.Position = 0, 0, 0, 0
			c.Last = nil
			c.Rival = 0
			c.Recent = nil
			c.LastRevenge = false
			c.Pending = nil
		}
	}
	var points int
	e := a.tx.QueryRow("SELECT points FROM fc_scores WHERE season=? AND id=?", a.season, p.PVID).Scan(&points)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	c.Rating = points
	if e == sql.ErrNoRows && path == "/arena/Enter" {
		if _, e = a.tx.Exec("INSERT INTO fc_scores(season,id,points,at) VALUES(?,?,0,?)", a.season, p.PVID, a.stamp); e != nil {
			return e
		}
		if e = a.change(scoreEntry{p.PVID, 0, a.stamp}); e != nil {
			return e
		}
	}
	if e == nil {
		if path == "/arena/Enter" || path == "/lobby/Enter" || path == "/arena/GetMyRank" || path == "/arena/SaveComment" {
			c.Position = a.rank(p.PVID)
		}
		if path == "/arena/Enter" || path == "/lobby/Enter" || path == "/arena/SaveComment" || path == "/world/SetDeck" {
			p.publish = func() error { return a.publish(p, name, stats) }
		}
	}
	// Only advertise another entitlement on Enter. A repeated claim has
	// no season ID, so it must never consume the next outstanding week.
	if path == "/arena/Enter" {
		c.Pending = nil
		var r Standing
		var wins int
		err := a.tx.QueryRow("SELECT season,final,points,wins FROM fc_scores WHERE id=? AND wins>0 AND claimed=0 AND final>0 ORDER BY season LIMIT 1", p.PVID).Scan(&r.Season, &r.Rank, &r.Rating, &wins)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			r.League = min(6, 1+wins/6)
			c.Pending = &r
		}
	}
	return a.err
}
func (a *contest) publish(p *Player, name string, stats hunterStats) error {
	row := p.defender(-1, name)
	// Never publish private inventory locks or the owner's current Mirage HP.
	for _, slot := range row["deck"].(Object) {
		card := slot.(Object)
		if card["inst_id"] != 0 {
			card["lock"] = 0
			card["mirage_remain_hp"] = 1000
		}
	}
	gems := []Object{}
	for _, j := range p.Mine.Owned {
		if j.Hunter != 0 && slices.Contains(p.Club.Defense[:], j.Hunter) {
			gems = append(gems, j.view())
		}
	}
	row["gem"] = gems
	book := row["card_book"].(Object)
	for id, rank := range p.Book {
		if len(id) != 3 || rank < 1 {
			continue
		}
		if h := stats[hunterRank{id, 5}]; h != nil && h.role >= 1 && h.role <= 4 {
			key := [5]string{"", "crt_dmg", "def", "atk", "hp"}[h.role]
			book[key] = book[key].(int) + 10000
		}
	}
	raw, e := json.Marshal(row)
	if e != nil {
		return e
	}
	if _, e = a.tx.Exec("INSERT INTO fc_defenses(id,body) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body", p.PVID, raw); e != nil {
		return e
	}
	_, e = a.tx.Exec("UPDATE fc_scores SET nick=?,img=?,msg=? WHERE season=? AND id=?", name, row["thumbnail"], p.Club.Win, a.season, p.PVID)
	return e
}
func (a *contest) fail(e error) Reply {
	if e != nil {
		a.err = e
	}
	return reject("Fight Club unavailable")
}
func (a *contest) participant(id uint32, rank int) (Object, error) {
	var raw []byte
	var wins, losses, score int
	if err := a.tx.QueryRow(`SELECT d.body,s.wins,s.losses,s.points FROM fc_scores s JOIN fc_defenses d ON d.id=s.id WHERE s.season=? AND s.id=?`, a.season, id).Scan(&raw, &wins, &losses, &score); err != nil {
		return nil, err
	}
	var row Object
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	if rank == 0 {
		rank = a.rank(id)
	}
	battle, valid := row["battle"].(Object)
	if !valid {
		return nil, errors.New("invalid defense snapshot")
	}
	c := Club{Live: true, Position: rank, Season: a.season, Wins: wins, Losses: losses, Rating: score}
	for k, v := range c.profile(id) {
		if !strings.HasSuffix(k, "_message") {
			battle[k] = v
		}
	}
	return row, a.err
}
