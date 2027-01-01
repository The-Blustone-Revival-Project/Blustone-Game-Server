// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
)

// Platform-V player IDs and native battle IDs are unsigned 32-bit values.
func clubID(f url.Values, key string) (int, bool) {
	n, err := strconv.ParseUint(f.Get(key), 10, 32)
	return int(n), err == nil
}

// Route ranked and social Fight Club calls before the offline fixture handlers.
func (a *contest) serve(p *Player, who Identity, path string, f url.Values, stats hunterStats) Reply {
	c := &p.Club
	if c.Season == 0 {
		return reject("enter Fight Club first")
	}
	switch path {
	case "/arena/GetGlobalRankList":
		page, x := number(f, "page")
		size, y := number(f, "page_scale")
		if !x || !y || page < 1 || size < 1 || size > 100 {
			return reject("invalid page")
		}
		start := (page - 1) * size
		ids, e := a.page(start, size)
		if e != nil {
			return a.fail(e)
		}
		result := []Object{}
		for i, id := range ids {
			row, e := a.participant(id, start+i+1)
			if e != nil {
				return a.fail(e)
			}
			result = append(result, row)
		}
		return ok(Object{"season_no": a.season, "list": result})
	case "/arena/PrevSeasonRanking":
		// No paging parameters on this native request. Keep the full archive
		// in SQL but bound the legacy, unpaginated response.
		rows, e := a.tx.Query("SELECT id,nick,img,msg,points FROM fc_scores WHERE season=? AND final>0 ORDER BY final LIMIT 100", a.season-1)
		if e != nil {
			return a.fail(e)
		}
		defer rows.Close()
		result := []Object{}
		for rows.Next() {
			var id uint32
			var name, img, msg string
			var score int
			if e = rows.Scan(&id, &name, &img, &msg, &score); e != nil {
				return a.fail(e)
			}
			result = append(result, Object{"country": "", "nick": name, "point": score, "msg": msg, "img": img, "pvid": id})
		}
		if rows.Err() != nil {
			return a.fail(rows.Err())
		}
		return ok(result)
	case "/arena/GetFriendRankList":
		ids := append([]uint32{p.PVID}, who.Friends...)
		list := []Object{}
		for _, id := range ids {
			rank := a.rank(id)
			if rank == 0 {
				continue
			}
			var points, w, l int
			if e := a.tx.QueryRow("SELECT points,wins,losses FROM fc_scores WHERE season=? AND id=?", a.season, id).Scan(&points, &w, &l); e != nil {
				return a.fail(e)
			}
			list = append(list, Object{"pvid": id, "rank": rank, "rating_point": points, "win": w, "lose": l})
		}
		slices.SortFunc(list, func(x, y Object) int { return x["rank"].(int) - y["rank"].(int) })
		return ok(Object{"list": list})
	case "/arena/FindRival", "/arena/RefreshRival":
		return a.find(p, path == "/arena/RefreshRival", f)
	case "/arena/GetDefenseList":
		return a.history(p)
	case "/world/GetFriendlyBattleInfo", "/arena/BattleStart":
		if path == "/arena/BattleStart" && f.Get("is_friendship") == "0" {
			return a.start(p, f, stats)
		}
		id, valid := clubID(f, "target_pvid")
		if !valid || id == 0 || uint32(id) == p.PVID || !slices.Contains(who.Friends, uint32(id)) {
			return Reply{10177, nil}
		}
		if c.Active != 0 || p.Battle != nil || p.Abyss.Active != nil || p.Search.Active != nil || path == "/arena/BattleStart" && p.dispatchConflict(c.Attack) {
			return reject("friendly match unavailable")
		}
		row, e := a.participant(uint32(id), 0)
		if e == sql.ErrNoRows {
			return reject("no defense")
		}
		if e != nil {
			return a.fail(e)
		}
		if path == "/world/GetFriendlyBattleInfo" {
			return ok(Object{"rival": row})
		}
		if f.Get("is_friendship") != "1" || f.Get("bid") != "0" || f.Get("is_revenge") != "0" || f.Has("deck_info") {
			return reject("invalid friendly match")
		}
		return p.preview(row)
	case "/arena/BattleComplete":
		return p.clubComplete(f, a.now)
	case "/arena/WeeklyReward":
		if c.Pending == nil {
			return reject("no weekly reward")
		}
		res, e := a.tx.Exec("UPDATE fc_scores SET claimed=1 WHERE season=? AND id=? AND claimed=0 AND final>0", c.Pending.Season, p.PVID)
		if e != nil {
			return a.fail(e)
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return reject("already claimed")
		}
	case "/arena/Enter", "/arena/GetMyRank", "/arena/SaveComment":
	default:
		return reject("unknown arena operation")
	}
	return p.arena(who.Name, path, f, a.now, stats)
}

func (a *contest) find(p *Player, refresh bool, f url.Values) Reply {
	c := &p.Club
	out := Object{"refresh_price": clubPrice(), "achievement": []Object{}}
	if refresh && (c.Active != 0 || f.Get("price_type") != "2" || f.Get("price") != "100" || p.Gold < 100) {
		return reject("refresh unavailable")
	}
	if c.Active != 0 {
		var snapshot json.RawMessage
		if err := a.tx.QueryRow("SELECT snapshot FROM fc_battles WHERE attacker=? AND finished IS NULL", p.PVID).Scan(&snapshot); err != nil {
			return a.fail(err)
		}
		out["arena"] = Object{"rival_list": []json.RawMessage{snapshot}, "rival_pvid": c.Active}
		return ok(out)
	}
	rank := a.rank(p.PVID)
	if rank == 0 {
		return reject("register defense first")
	}
	start := max(0, rank-51)
	ids, e := a.page(start, 100)
	if e != nil {
		return a.fail(e)
	}
	pointsByID := make(map[uint32]int, len(ids))
	raw, _ := json.Marshal(ids)
	rows, err := a.tx.Query("SELECT id,points FROM fc_scores WHERE season=? AND id IN (SELECT value FROM json_each(?))", a.season, string(raw))
	if err != nil {
		return a.fail(err)
	}
	for rows.Next() {
		var id uint32
		var points int
		if err = rows.Scan(&id, &points); err != nil {
			rows.Close()
			return a.fail(err)
		}
		pointsByID[id] = points
	}
	rows.Close()
	if rows.Err() != nil {
		return a.fail(rows.Err())
	}
	// Prefer fresh opponents within 10%, then widen the band. In a tiny
	// league allow repeats. Keep an offered target stable across reconnects.
	best := int(^uint(0) >> 1)
	var id uint32
	candidates := 0
	for _, peer := range ids {
		if peer == p.PVID {
			continue
		}
		if !refresh && peer == c.Rival {
			id = peer
			break
		}
		points, ok := pointsByID[peer]
		if !ok {
			return a.fail(errors.New("missing ranked opponent"))
		}
		distance := max(points-c.Rating, c.Rating-points)
		tier := 0
		for width := max(1, c.Rating/10); width < distance; width *= 2 {
			tier++
		}
		if slices.Contains(c.Recent, peer) {
			tier += 40
		}
		if refresh && peer == c.Rival {
			tier += 100
		}
		if tier < best {
			best = tier
			candidates = 0
		}
		if tier == best {
			candidates++
			if rand.IntN(candidates) == 0 {
				id = peer
			}
		}
	}
	list := []Object{}
	if id != 0 {
		row, e := a.participant(id, 0)
		if e != nil {
			return a.fail(e)
		}
		list = append(list, row)
		if refresh && id != c.Rival && c.Rival != 0 {
			p.Gold -= 100
			out["user"] = Object{"gold": pair(p.Gold+100, p.Gold)}
		}
	}
	c.Rival = id
	out["arena"] = Object{"rival_list": list, "rival_pvid": id}
	return ok(out)
}

func (a *contest) start(p *Player, f url.Values, stats hunterStats) Reply {
	c := &p.Club
	id, valid := clubID(f, "target_pvid")
	bid, b := clubID(f, "bid")
	target := uint32(id)
	if !valid || !b || target == 0 || target == p.PVID || f.Has("deck_info") || p.Search.Active != nil || p.Battle != nil || p.dispatchConflict(c.Attack) ||
		(bid == 0 && f.Get("is_revenge") != "0") || (bid > 0 && f.Get("is_revenge") != "1") {
		return reject("invalid Fight Club battle")
	}
	if c.Active != 0 {
		if c.Active != target || bid != c.Revenge {
			return reject("different battle active")
		}
		var body json.RawMessage
		if e := a.tx.QueryRow("SELECT snapshot FROM fc_battles WHERE attacker=? AND finished IS NULL", p.PVID).Scan(&body); e != nil {
			return a.fail(e)
		}
		return p.preview(body)
	}
	if p.BP < 1 || a.rank(p.PVID) == 0 || bid == 0 && target != c.Rival {
		return reject("unavailable opponent or invitation")
	}
	if bid > 0 {
		var eligible bool
		err := a.tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM fc_battles WHERE bid=? AND season=? AND attacker=? AND defender=? AND won=1 AND revenge=0 AND finished>0 AND NOT EXISTS(SELECT 1 FROM fc_battles WHERE revenge=?))`, bid, a.season, target, p.PVID, bid).Scan(&eligible)
		if err != nil {
			return a.fail(err)
		}
		if !eligible {
			return reject("revenge unavailable")
		}
	}
	row, e := a.participant(target, 0)
	if e == sql.ErrNoRows {
		return reject("opponent unavailable")
	}
	if e != nil {
		return a.fail(e)
	}
	body, e := json.Marshal(row)
	if e != nil {
		return a.fail(e)
	}
	if _, e = a.tx.Exec("INSERT INTO fc_battles(season,attacker,defender,revenge,started,snapshot) VALUES(?,?,?,?,?,?)", a.season, p.PVID, target, bid, a.now, body); e != nil {
		return a.fail(e)
	}
	c.Active, c.Revenge, c.ActiveTeam = target, bid, p.attackTeam(stats)
	p.BP--
	p.countEvent("invites_week_used", 1)
	return p.preview(row)
}

func (a *contest) finish(p *Player, win bool, before int) error {
	c := &p.Club
	var bid int64
	e := a.tx.QueryRow(`UPDATE fc_battles SET finished=?,won=?,delta=?,snapshot=NULL WHERE season=? AND attacker=? AND defender=? AND revenge=? AND finished IS NULL RETURNING bid`, a.now, win, c.Rating-before, a.season, p.PVID, c.Active, c.Revenge).Scan(&bid)
	if e != nil {
		return e
	}
	if _, e = a.tx.Exec(`UPDATE fc_scores SET wins=?,losses=? WHERE season=? AND id=?`, c.Wins, c.Losses, a.season, p.PVID); e != nil {
		return e
	}
	if c.Rating != before {
		if _, e = a.tx.Exec("UPDATE fc_scores SET points=?,at=? WHERE season=? AND id=?", c.Rating, a.stamp, a.season, p.PVID); e != nil {
			return e
		}
		if e = a.change(scoreEntry{p.PVID, c.Rating, a.stamp}); e != nil {
			return e
		}
	}
	if a.track {
		// Capture only the accepted attack, never a replay or a defense outcome.
		p.attackEvent = &attackFact{bid: bid, season: a.season, win: win, revenge: c.Revenge != 0}
		key := "club_defense_wins"
		if win {
			key = "club_defense_losses"
		}
		if err := updateJourney(a.ctx, a.tx, uint64(c.Active), func(j *journey) {
			j.Lifetime.counters()[key]++
			j.Run.counters()[key]++
		}); err != nil {
			return err
		}
	}
	c.Position = a.rank(p.PVID)
	c.Recent = append([]uint32{c.Active}, c.Recent[:min(len(c.Recent), 4)]...)
	c.LastRevenge = c.Revenge != 0
	c.Revenge = 0
	c.Rival = 0
	return a.err
}
func (a *contest) history(p *Player) Reply {
	rows, e := a.tx.Query(`SELECT b.bid,b.attacker,b.started,b.finished,b.won,b.revenge,coalesce(r.bid,0),coalesce(r.won,0)
 FROM fc_battles b LEFT JOIN fc_battles r ON r.revenge=b.bid
 WHERE b.season=? AND b.defender=? AND b.finished>0 ORDER BY b.bid DESC LIMIT 20`, a.season, p.PVID)
	if e != nil {
		return a.fail(e)
	}
	type record struct {
		bid                            int
		attacker                       uint32
		start, end                     int64
		won, revenge, attempt, success int
	}
	var matches []record
	for rows.Next() {
		var m record
		if e = rows.Scan(&m.bid, &m.attacker, &m.start, &m.end, &m.won, &m.revenge, &m.attempt, &m.success); e != nil {
			rows.Close()
			return a.fail(e)
		}
		matches = append(matches, m)
	}
	rows.Close()
	if rows.Err() != nil {
		return a.fail(rows.Err())
	}
	list := []Object{}
	for _, m := range matches {
		row, e := a.participant(m.attacker, 0)
		if e != nil {
			return a.fail(e)
		}
		rev, tried := 0, 0
		if m.revenge > 0 {
			rev = 1
		}
		if m.attempt > 0 || rev == 1 || m.won == 0 {
			tried = 1
		}
		row["defense"] = Object{"start_datetime": m.start, "complete_datetime": m.end, "is_win": 1 - m.won, "is_friendship": 0, "is_revenge": rev, "delta_rating_point": 0}
		row["bid"], row["revenged"], row["tried_revenge"] = m.bid, m.success, tried
		list = append(list, row)
	}
	return ok(Object{"arena": Object{"defense_list": list}})
}

// Serve a whole page from one consistent snapshot after PV authentication.
// New entrants, expired seasons and missing registrations use normal apply.
func (s *Store) clubRead(ctx context.Context, who Identity, path string, f url.Values) (Reply, bool) {
	tx, e := s.clubReads.BeginTx(ctx, nil)
	if e != nil {
		return Reply{}, false
	}
	defer tx.Rollback()
	a := contest{competition: s.competition, tx: tx, season: clubSeason(s.now().Unix())}
	if tx.QueryRowContext(ctx, "SELECT version FROM fc_seasons JOIN fc_scores USING(season) WHERE season=? AND closed=0 AND id=?", a.season, who.PVID).Scan(&a.version) != nil {
		return Reply{}, false
	}
	if path == "/arena/GetMyRank" {
		rank := a.rank(who.PVID)
		if a.err != nil {
			return Reply{}, false
		}
		return ok(Object{"rank": rank}), true
	}
	actor := Player{PVID: who.PVID, Club: Club{Live: true, Season: a.season}}
	r := a.serve(&actor, who, path, f, nil)
	return r, a.err == nil
}
