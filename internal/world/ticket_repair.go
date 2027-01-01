// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// RepairMandaTickets is for the offline operator command only. A negative
// expected count is a preview. Never run normal login or settlement hooks.
func RepairMandaTickets(ctx context.Context, db *sql.DB, expected int, now time.Time) (players, tickets int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	// Read the candidate IDs first so we never mutate a table under an open cursor.
	rows, err := tx.QueryContext(ctx, `SELECT pvid FROM players WHERE EXISTS (
 SELECT 1 FROM json_each(CAST(state AS TEXT),'$.Items') WHERE json_extract(value,'$.ref_id')='914'
 ) ORDER BY pvid`)
	if err != nil {
		return 0, 0, err
	}
	var ids []uint32
	for rows.Next() {
		var id uint32
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		var raw []byte
		if err = tx.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&raw); err != nil {
			return 0, 0, err
		}
		after, n, err := convertMandaTickets(raw, id, now.Unix())
		if err != nil {
			return 0, 0, fmt.Errorf("candidate %d: %w", players+1, err)
		}
		if expected >= 0 {
			result, err := tx.ExecContext(ctx, "UPDATE players SET state=? WHERE pvid=? AND state=?", after, id, raw)
			if err != nil {
				return 0, 0, err
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return 0, 0, errors.New("save changed during repair")
			}
		}
		players++
		tickets += n
	}
	if expected < 0 {
		return players, tickets, nil
	}
	if tickets != expected {
		return 0, 0, fmt.Errorf("expected %d tickets, found %d; rolling back", expected, tickets)
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}
	return players, tickets, nil
}

func convertMandaTickets(raw []byte, id uint32, now int64) ([]byte, int, error) {
	var p Player
	if json.Unmarshal(raw, &p) != nil || p.PVID != id || !p.valid(id) || p.Book == nil {
		return nil, 0, errors.New("invalid save")
	}
	// Preserve unrecognized fields even on existing cards and unrelated stacks.
	var doc map[string]json.RawMessage
	var items, cards []json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc["Items"], &items) != nil || json.Unmarshal(doc["Cards"], &cards) != nil {
		return nil, 0, errors.New("unexpected inventory format")
	}
	kept := items[:0]
	purchased := p.Market.Lots["local_market_manda/914"].Sequence
	total := 0
	for i, item := range p.Items {
		if item.Ref != "914" {
			kept = append(kept, items[i])
			continue
		}
		if item.Qty > purchased-total || item.Qty > 2147483647-p.NextID || item.Qty > 1000-total || item.Lock < 0 || item.Lock > 1 {
			return nil, 0, errors.New("unexpected ticket stack or insufficient purchase history")
		}
		for range item.Qty {
			card := p.card(p.issue("914", 4, 0, now))
			card.Lock = item.Lock
			b, err := json.Marshal(card)
			if err != nil {
				return nil, 0, err
			}
			cards = append(cards, b)
		}
		total += item.Qty
	}
	if total == 0 {
		return nil, 0, errors.New("empty repair")
	}
	for key, value := range map[string]any{"Cards": cards, "Items": kept, "Book": p.Book, "NextID": p.NextID} {
		b, err := json.Marshal(value)
		if err != nil {
			return nil, 0, err
		}
		doc[key] = b
	}
	out, err := json.Marshal(doc)
	var check Player
	if err != nil || json.Unmarshal(out, &check) != nil || !check.valid(id) || len(check.Cards) != len(cards) {
		return nil, 0, errors.New("invalid repaired save")
	}
	return out, total, nil
}
