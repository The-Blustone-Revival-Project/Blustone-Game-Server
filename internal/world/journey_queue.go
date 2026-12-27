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
// Refresh daily so even an expired delivery eventually repairs itself.
func (w *ErasureWorker) StartStatistics(ctx context.Context, log *slog.Logger, world string) {
	w.store.track = true
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for range 32 {
					if err := w.publishJourney(ctx, world); err != nil {
						if err != sql.ErrNoRows && ctx.Err() == nil {
							log.Warn("statistics_delivery_pending")
						}
						break
					}
				}
			}
		}
	}()
}
func (w *ErasureWorker) publishJourney(ctx context.Context, world string) error {
	var id, rev int64
	var body []byte
	now := w.store.now().Unix()
	err := w.store.db.QueryRowContext(ctx, "SELECT pvid,revision,body FROM journeys WHERE due<=? ORDER BY due LIMIT 1", now).Scan(&id, &rev, &body)
	if err != nil {
		return err
	}
	base, _, ok := strings.Cut(w.base, "/account-delete-world-")
	if !ok {
		return invalidJob
	}
	payload := map[string]string{"type": "player.statistics.v1", "server_id": world, "pvid": fmt.Sprint(id), "revision": fmt.Sprint(rev), "snapshot": base64.RawURLEncoding.EncodeToString(body)}
	data, _ := json.Marshal(map[string]any{"payload": payload, "ttl_seconds": 86400, "max_attempts": 10})
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/player-statistics-world-"+world+"/submit", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("%x", sha256.Sum256(append(data, []byte(fmt.Sprint(now/86400))...))))
	res, err := w.client.Do(req)
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode != 200 {
			err = invalidJob
		}
	}
	delay := int64(86400)
	if err != nil {
		delay = 60
	}
	// A concurrent save stays dirty even when this older revision succeeds.
	_, e := w.store.db.ExecContext(ctx, "UPDATE journeys SET due=? WHERE pvid=? AND revision=?", now+delay, id, rev)
	if err != nil {
		return err
	}
	return e
}
