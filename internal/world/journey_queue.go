// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Start before accepting requests. No broker calls occur under a save lock.
// Retry the immutable event until the broker durably accepts all subscriptions.
func (w *ErasureWorker) StartGameplay(ctx context.Context, log *slog.Logger, world string) {
	w.store.track = true
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for range 32 {
					if err := w.publishJourney(ctx, world); err != nil {
						if err != sql.ErrNoRows && ctx.Err() == nil {
							log.Warn("gameplay_delivery_pending")
						}
						break
					}
				}
			}
		}
	}()
}
func (w *ErasureWorker) publishJourney(ctx context.Context, world string) error {
	var id, rev, seq, at, bid, season int64
	var win, revenge bool
	var body []byte
	now := w.store.now().Unix()
	err := w.store.db.QueryRowContext(ctx, "SELECT pvid,revision,body,seq,at,bid,season,won,revenge FROM gameplay_outbox WHERE due<=? ORDER BY due,seq LIMIT 1", now).Scan(&id, &rev, &body, &seq, &at, &bid, &season, &win, &revenge)
	if err != nil {
		return err
	}
	base, _, ok := strings.Cut(w.base, "/account-delete-world-")
	if !ok {
		return invalidJob
	}
	payload := map[string]string{"type": "player.progress.v1", "server_id": world, "pvid": fmt.Sprint(id), "revision": fmt.Sprint(rev), "occurred_at": fmt.Sprint(at), "projection": base64.RawURLEncoding.EncodeToString(body)}
	if bid != 0 {
		payload["type"] = "fight_club.attack.v1"
		payload["battle_id"] = fmt.Sprint(bid)
		payload["season"] = fmt.Sprint(season)
		payload["result"] = "loss"
		if win {
			payload["result"] = "win"
		}
		payload["revenge"] = fmt.Sprint(revenge)
	}
	data, _ := json.Marshal(map[string]any{"payload": payload, "max_attempts": 30})
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/gameplay-world-"+world+"/submit", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("%x", sha256.Sum256(data)))
	res, err := w.client.Do(req)
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode != 200 {
			err = invalidJob
		}
	}
	if err != nil {
		_, _ = w.store.db.ExecContext(ctx, "UPDATE gameplay_outbox SET due=? WHERE seq=?", now+15, seq)
		return err
	}
	_, err = w.store.db.ExecContext(ctx, "DELETE FROM gameplay_outbox WHERE seq=?", seq)
	return err
}
