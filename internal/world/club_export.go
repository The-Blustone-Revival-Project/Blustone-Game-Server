// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

var errExportSize = errors.New("world contribution too large")

// Use one read snapshot. Never expose an opponent snapshot, target ID,
// shared battle identifier or another participant's score or message.
func (s *Store) exportPlayer(ctx context.Context, id uint64) (Object, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Object{"save": nil}, nil
	}
	if err != nil {
		return nil, err
	}
	var save map[string]json.RawMessage
	if err = json.Unmarshal(raw, &save); err != nil {
		return nil, err
	}
	if data, ok := save["Club"]; ok {
		var club map[string]json.RawMessage
		if err = json.Unmarshal(data, &club); err != nil {
			return nil, err
		}
		for _, k := range []string{"rival", "recent", "revenge", "Active", "Last", "Previous", "Practice"} {
			delete(club, k)
		}
		save["Club"], err = json.Marshal(club)
		if err != nil {
			return nil, err
		}
	}
	fc := Object{}
	var defense []byte
	err = tx.QueryRowContext(ctx, "SELECT body FROM fc_defenses WHERE id=?", id).Scan(&defense)
	if err == nil {
		fc["published_defense"] = json.RawMessage(defense)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	size := len(defense)
	for _, part := range []struct{ key, query string }{
		{"seasons", `SELECT json_object('season',season,'points',points,'ranked_at_ns',at,'wins',wins,'losses',losses,'final_rank',final,'claimed',claimed,'nickname',nick,'image',img,'message',msg) FROM fc_scores WHERE id=? ORDER BY season`},
		{"battles", `SELECT json_object('season',season,'role',CASE WHEN attacker=?1 THEN 'attack' ELSE 'defense' END,'revenge',revenge>0,'started',started,'finished',finished,'attacker_won',won,'points_change',CASE WHEN attacker=?1 THEN delta ELSE 0 END) FROM fc_battles WHERE attacker=?1 OR defender=?1 ORDER BY bid`},
		{"event_supplies", `SELECT json_object('received',received,'collected',collected) FROM event_grants WHERE player=? ORDER BY received`},
	} {
		rows, e := tx.QueryContext(ctx, part.query, id)
		if e != nil {
			return nil, e
		}
		records := []json.RawMessage{}
		for rows.Next() {
			var v []byte
			if e = rows.Scan(&v); e != nil {
				rows.Close()
				return nil, e
			}
			size += len(v)
			if size > 2<<20 {
				rows.Close()
				return nil, errExportSize
			}
			records = append(records, json.RawMessage(v))
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
		fc[part.key] = records
	}
	return Object{"save": save, "fight_club": fc}, nil
}
