// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

type scoreEntry struct {
	ID     uint32
	Points int
	At     int64
}
type indexRequest struct {
	Version, Next string
	Change        *scoreEntry
	ID            uint32
	Offset, Limit int
}
type indexResponse struct {
	Rank int
	IDs  []uint32
}
type clubIndex struct {
	db         *sql.DB
	http       *http.Client
	rebuilding atomic.Bool
	retry      atomic.Int64
}

func newClubIndex(socket string, db *sql.DB) *clubIndex {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}, IdleConnTimeout: 15 * time.Second}
	return &clubIndex{db: db, http: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// An opaque random generation prevents a rejected transaction ever sharing
// its speculative cache contents with a subsequent commit. On any mismatch
// serve SQL, then republish committed rows off the battle request path.
func (i *clubIndex) query(q indexRequest) (result indexResponse, ok bool) {
	if i == nil || time.Now().Unix() < i.retry.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	raw, _ := json.Marshal(q)
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://club/rank", bytes.NewReader(raw))
	res, err := i.http.Do(req)
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&result) == nil && len(result.IDs) <= q.Limit && result.Rank >= 0 {
			return result, true
		}
	}
	if err != nil {
		i.retry.Store(time.Now().Unix() + 5)
	}
	if i.rebuilding.CompareAndSwap(false, true) {
		go i.restore(q.Version)
	}
	return result, false
}
func (i *clubIndex) restore(wanted string) {
	defer i.rebuilding.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var generation string
	var season int64
	if e := i.db.QueryRowContext(ctx, "SELECT season,version FROM fc_seasons ORDER BY season DESC LIMIT 1").Scan(&season, &generation); e != nil {
		return
	}
	// Ignore a conflict from an older concurrent reader.
	if generation != wanted {
		// A writer may also have missed its very first mutation while this
		// goroutine waited for commit. Probe the new version before giving up.
		if _, ok := i.query(indexRequest{Version: generation}); ok {
			return
		}
	}
	// Read short batches to let gameplay interleave on the single connection.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	var last uint32
	count := 0
	for {
		rows, e := i.db.QueryContext(ctx, "SELECT id,points,at FROM fc_scores WHERE season=? AND id>? ORDER BY id LIMIT 2048", season, last)
		if e != nil {
			return
		}
		n := 0
		for rows.Next() {
			var entry scoreEntry
			if rows.Scan(&entry.ID, &entry.Points, &entry.At) != nil || enc.Encode(entry) != nil {
				rows.Close()
				return
			}
			last = entry.ID
			n++
		}
		rows.Close()
		if rows.Err() != nil {
			return
		}
		count += n
		if n < 2048 {
			break
		}
	}
	var current string
	if i.db.QueryRowContext(ctx, "SELECT version FROM fc_seasons ORDER BY season DESC LIMIT 1").Scan(&current) != nil || generation != current {
		return
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://club/snapshot", &buf)
	req.Header.Set("X-Version", generation)
	req.Header.Set("X-Count", strconv.Itoa(count))
	res, err := i.http.Do(req)
	if err != nil {
		slog.Warn("fight_club_index_unavailable")
		return
	}
	res.Body.Close()
	if res.StatusCode == 204 {
		slog.Info("fight_club_index_restored", "entries", count)
	} else {
		slog.Warn("fight_club_index_rejected", "status", res.StatusCode)
	}
}
func (a *contest) change(entry scoreEntry) error {
	next := rand.Text()
	if _, err := a.tx.Exec("UPDATE fc_seasons SET version=? WHERE season=?", next, a.season); err != nil {
		return err
	}
	a.index.query(indexRequest{Version: a.version, Next: next, Change: &entry})
	a.version = next
	return nil
}
func (a *contest) rank(id uint32) int {
	if r, ok := a.index.query(indexRequest{Version: a.version, ID: id}); ok {
		return r.Rank
	}
	var n int
	e := a.tx.QueryRow(`SELECT 1+(SELECT count(*) FROM fc_scores WHERE season=x.season AND points>x.points)
 +(SELECT count(*) FROM fc_scores WHERE season=x.season AND points=x.points AND (at,id)<(x.at,x.id))
 FROM fc_scores x WHERE season=? AND id=?`, a.season, id).Scan(&n)
	if e != nil && e != sql.ErrNoRows {
		a.err = e
	}
	return n
}
func (a *contest) page(offset, size int) ([]uint32, error) {
	if r, ok := a.index.query(indexRequest{Version: a.version, Offset: offset, Limit: size}); ok {
		return r.IDs, nil
	}
	rows, e := a.tx.Query("SELECT id FROM fc_scores WHERE season=? ORDER BY points DESC,at,id LIMIT ? OFFSET ?", a.season, size, offset)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var ids []uint32
	for rows.Next() {
		var id uint32
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
