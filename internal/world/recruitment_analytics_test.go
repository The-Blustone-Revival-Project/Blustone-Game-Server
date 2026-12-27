// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func captureRecruitments(s *Server) func(*testing.T) []Object {
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewJSONHandler(&buf, nil))
	return func(t *testing.T) []Object {
		t.Helper()
		var events []Object
		for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			var row Object
			if err := json.Unmarshal(line, &row); err != nil {
				t.Fatal(err)
			}
			if row["msg"] != "hunter_recruited" {
				continue
			}
			for key := range row {
				switch key {
				case "time", "level", "msg", "source", "ticket", "hunter_ref", "stars", "duplicate", "batch_size", "slot", "bonus", "manda_spent":
				default:
					t.Fatal("unexpected recruitment field", key)
				}
			}
			events = append(events, row)
		}
		return events
	}
}

func TestRecruitmentBookOrder(t *testing.T) {
	p := fresh(17, 100)
	var b recruitmentBatch
	b.issue(p, "test", 3, 100)
	b.issue(p, "test", 3, 100)
	if b.grants[0].duplicate || !b.grants[1].duplicate {
		t.Fatal("same batch duplicate not recognized")
	}
}
