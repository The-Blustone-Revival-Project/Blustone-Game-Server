// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "search.db")
	s := server(t, db)
	call(t, s, "/explore/GetInst", 9, 2001)
	opening(t, s, 9)
	for i := 1; i <= 10; i++ {
		winStage(t, s, 9, i)
	}
	op := func(path string, code int, fields ...string) Object {
		return call(t, s, "/explore/"+path, 9, code, fields...).(Object)
	}
	start := func(id, h string, code int) Object {
		return op("Begin", code, "owner", "0", "type", "1", "ref_id", id, "inst_id", "0", "friend_pvid", "0", "friend_leader_id", "0", "vfid", h, "wave_info", "1")
	}
	finish := func(id, n, code int) Object {
		return op("End", code, "log_id", strconv.Itoa(id), "cleared_wave", strconv.Itoa(n), "play_info", `{"clear":1,"item_use":[]}`)
	}
	ack := func(step string, code int) { call(t, s, "/tuto/Clear", 9, code, "type", "37", "step", step) }
	// Cruise dispatch runs in the background through both Search modes.
	call(t, s, "/world/SetDeck", 9, 1, "deck_info", `[{"type":2,"list":[1]}]`)
	job := call(t, s, "/mission/Entrust", 9, 1, "stage_id", stageID(4), "cnt", "1", "is_tuto", "0", "deck_type", "2").(Object)
	ack("1", 2001)
	ack("0", 1)
	start("017", lantern, 2001)
	call(t, s, "/world/SetDeck", 9, 1, "deck_info", `[{"type":1,"list":[2]}]`)
	start("017", "other", 2001)
	start("local_search_card_001", "", 2001)
	if len(start("017", lantern, 1)["consume_result"].([]any)) != 0 {
		t.Fatal("free lesson")
	}
	call(t, s, startPath, 9, 2001, "stage_id", "n_02_01")
	s.Store.Close()
	s = server(t, db)
	if start("017", lantern, 1)["log_id"] != float64(1) {
		t.Fatal("repeat begin")
	}
	finish(1, 1, 2001)
	required := lapisRequirement(t, s, 9)
	first := finish(1, 2, 1)
	if boxes := first["reward_item"].([]any); len(boxes) != 1 || boxes[0].(Object)["qty"] != required {
		t.Fatal(boxes)
	}
	if first["item"].([]any)[0].(Object)["ref_id"] != "local_library_trace_017" || first["item"].([]any)[0].(Object)["added"] != required || len(finish(1, 2, 1)["item"].([]any)) != 0 {
		t.Fatal("trace replay")
	}
	if start("017", lantern, 1)["log_id"] != float64(1) || len(finish(1, 2, 1)["item"].([]any)) != 0 {
		t.Fatal("lesson replay")
	}
	ack("1", 1)
	ack("1", 1)
	if len(op("GetInst", 1)["inst"].([]any)) != 0 {
		t.Fatal("lesson issued owner prize")
	}
	if len(call(t, s, "/lobby/GetCardInven", 9, 1).([]any)) != 3 || len(call(t, s, "/lobby/GetItemInven", 9, 1).(Object)["item"].([]any)) != 1 {
		t.Fatal("guided recruitment must issue one card and consume only the traces")
	}
	if len(call(t, s, "/abyss/GetHelperList", 9, 1).(Object)["virtual"].([]any)) != 1 {
		t.Fatal("helper status")
	}
	start("017", "", 2001)
	op("Retry", 2001, "ref_id", "017", "price", "10", "price_type", "1")
	call(t, s, "/mission/ReqAchieveReward", 9, 1, "area_id", "Z001", "target_achieve_cnt", "30")
	for i := 0; i < 2; i++ {
		r := op("Retry", 1, "ref_id", "017", "price", "10", "price_type", "1")
		if r["user"].(Object)["free_iap_qty"] != float64(20) {
			t.Fatal("retry debit")
		}
	}
	op("Entrust", 1, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0")
	expiring := op("GetInst", 1)["inst"].([]any)[0].(Object)
	op("Reset", 2001, "price_type", "1", "price", "30")
	if _, err := s.Store.apply(context.Background(), 9, func(p *Player, _ int64) Reply { p.Free += 10; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	op("Reset", 1, "price_type", "1", "price", "30")
	op("Reset", 1, "price_type", "1", "price", "30")
	if len(op("GetInst", 1)["play_log"].([]any)) != 0 {
		t.Fatal("reset")
	}
	const sienna = "local_search_card_020"
	start(sienna, "", 2001)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	op("Reward", 2001, "ref_id", "017", "inst_id", strconv.Itoa(int(expiring["inst_id"].(float64))))
	call(t, s, "/mission/EndEntrust", 9, 1, "entrust_id", strconv.Itoa(int(job["entrust_id"].(float64))))
	winStage(t, s, 9, 11)
	if len(start(sienna, lantern, 1)["consume_result"].([]any)) != 1 {
		t.Fatal("missing spend")
	}
	if len(start(sienna, lantern, 1)["consume_result"].([]any)) != 0 {
		t.Fatal("double spend")
	}
	if len(finish(3, 4, 1)["reward_item"].([]any)) != 4 {
		t.Fatal("boxes")
	}
	state := op("GetInst", 1)
	row := state["inst"].([]any)[0].(Object)
	play := state["play_log"].([]any)[0].(Object)
	if row["pvid"] != 9.0 || row["inst_id"] != play["inst_id"] || play["owner"] != row["pvid"] || row["ref_id"] != play["ref_id"] {
		t.Fatal("missing host join")
	}
	i := strconv.Itoa(int(row["inst_id"].(float64)))
	op("Reward", 2001, "ref_id", "017", "inst_id", i)
	op("Reward", 2001, "ref_id", sienna, "inst_id", "0")
	call(t, s, "/explore/Reward", 10, 2001, "ref_id", sienna, "inst_id", i)
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	prize := op("Reward", 1, "ref_id", sienna, "inst_id", i)["item"].([]any)[0].(Object)
	if prize["ref_id"] != "local_library_trace_020" || prize["added"] != 1.0 || len(op("GetInst", 1)["inst"].([]any)) != 0 {
		t.Fatal(prize)
	}
	op("Reward", 2001, "ref_id", sienna, "inst_id", i)
}

func TestSearchDefeatRefund(t *testing.T) {
	db := filepath.Join(t.TempDir(), "refund.db")
	s := server(t, db)
	const ref = "local_search_card_020"
	cost := s.searches[ref].Cost
	for i := 0; i < 3; i++ {
		id := 91 + i
		_, err := s.Store.apply(t.Context(), uint32(id), func(p *Player, _ int64) Reply {
			for stage := 1; stage <= 20; stage++ {
				p.Stars[stageID(stage)] = 3
			}
			p.grantStack("AIRSHIP_TICKET", cost+i)
			return ok(nil)
		})
		if err != nil {
			t.Fatal(err)
		}
		call(t, s, "/explore/Begin", id, 1, "ref_id", ref, "type", "1", "inst_id", "0", "owner", "0", "friend_pvid", "0", "friend_leader_id", "0", "wave_info", "1")
	}
	s.Store.Close()
	s = server(t, db)
	for i := 0; i < 3; i++ {
		id := 91 + i
		wave, clear := i, "0"
		if i == 2 {
			wave, clear = len(s.searches[ref].Waves), "1"
		}
		end := func(code int, log string) Object {
			return call(t, s, "/explore/End", id, code, "log_id", log, "cleared_wave", strconv.Itoa(wave), "play_info", `{"clear":`+clear+`,"item_use":[]}`).(Object)
		}
		end(2001, "2")
		result := end(1, "1")
		want := cost
		if i == 2 {
			want = 0
		}
		refunded := 0
		for _, v := range result["item"].([]any) {
			row := v.(Object)
			if row["ref_id"] == "AIRSHIP_TICKET" {
				refunded += int(row["added"].(float64))
			}
		}
		if refunded != want || len(result["reward_item"].([]any)) != wave {
			t.Fatal(result)
		}
		if len(end(1, "1")["item"].([]any)) != 0 {
			t.Fatal("duplicate settlement")
		}
		p, err := saved(t.Context(), s.Store.db, uint32(id))
		if err != nil {
			t.Fatal(err)
		}
		total := 0
		for _, it := range p.Items {
			if it.Ref == "AIRSHIP_TICKET" {
				total += it.Qty
			}
		}
		if total != i+want {
			t.Fatalf("player %d has %d capsules, want %d", id, total, i+want)
		}
	}
}

func TestGuidedDefeatNoRefund(t *testing.T) {
	p := fresh(1, 1)
	p.Search.Active = &searchRun{Play: searchPlay{Log: 1}, Guided: true, Terms: searchOffer{Cost: 3}}
	p.Search.Active.Terms.Waves = make([]struct{ HP, Atk int }, 2)
	if response := p.endSearch(1, 0, false); response.Code != 1 || len(p.Items) != 0 {
		t.Fatal(response, p.Items)
	}
}

func TestLapisTutorialPartner(t *testing.T) {
	for _, accepted := range []bool{false, true} {
		t.Run(map[bool]string{false: "recommended", true: "friend"}[accepted], func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "partner.db")
			s := server(t, db)
			const uid = 42
			opening(t, s, uid)
			for i := 1; i <= 10; i++ {
				winStage(t, s, uid, i)
			}
			if _, err := s.Store.apply(t.Context(), 43, func(p *Player, now int64) Reply {
				p.Leader = p.issue("004", 1, 0, now)
				return ok(nil)
			}); err != nil {
				t.Fatal(err)
			}
			connect := func() {
				s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
					who := Identity{Valid: true, PVID: id, VIP: new(uint32), PeerVIP: map[uint32]uint32{43: 0}}
					if accepted {
						who.Friends = []uint32{43}
					}
					return who, nil
				}
			}
			connect()
			profile := call(t, s, "/world/GetUserDetail", uid, 1, "list", "[43]").([]any)[0].(Object)
			leader := strconv.Itoa(int(profile["inst_id_leader"].(float64)))
			begin := func(peer, card, vfid string, code int) Object {
				return call(t, s, "/explore/Begin", uid, code, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0", "friend_pvid", peer, "friend_leader_id", card, "vfid", vfid, "wave_info", "1").(Object)
			}
			ack(t, s, uid, 37, 0, 1)
			// Reopen a save at the checkpoint left by a rejected partner.
			s.Store.Close()
			s = server(t, db)
			connect()
			begin("42", leader, "", 2001)
			begin("43", leader, lantern, 2001)
			begin("43", "bad", "", 2001)
			check := func(result Object) {
				t.Helper()
				if result["log_id"] != 1.0 || len(result["consume_result"].([]any)) != 0 {
					t.Fatal(result)
				}
			}
			check(begin("43", leader, "", 1))
			s.Store.Close()
			s = server(t, db)
			connect()
			check(begin("44", "9000000001", "0", 1))
			finish := func() []any {
				return call(t, s, "/explore/End", uid, 1, "log_id", "1", "cleared_wave", "2", "play_info", `{"clear":1,"item_use":[]}`).(Object)["item"].([]any)
			}
			if items := finish(); len(items) != 1 || items[0].(Object)["added"] != 20.0 {
				t.Fatal(items)
			}
			if used := call(t, s, "/abyss/GetHelperList", uid, 1).(Object); len(used["friend"].([]any)) != 0 || len(used["virtual"].([]any)) != 0 {
				t.Fatal("lesson consumed a partner", used)
			}
			check(begin("43", leader, "", 1))
			if len(finish()) != 0 {
				t.Fatal("duplicate tutorial reward")
			}
			ack(t, s, uid, 37, 1, 1)
			ack(t, s, uid, 37, 1, 1)
			if len(call(t, s, "/lobby/GetCardInven", uid, 1).([]any)) != 3 {
				t.Fatal("expected one Lapis")
			}
			begin("44", "9000000001", "", 2001)
		})
	}
}

func TestLapisTutorialDefeatRetry(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 56
	opening(t, s, uid)
	for stage := 1; stage <= 10; stage++ {
		winStage(t, s, uid, stage)
	}
	ack(t, s, uid, 37, 0, 1)
	start := func(log int) {
		got := call(t, s, "/explore/Begin", uid, 1, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0", "friend_pvid", "0", "friend_leader_id", "0", "vfid", lantern, "wave_info", "0").(Object)
		if got["log_id"] != float64(log) || len(got["consume_result"].([]any)) != 0 {
			t.Fatal(got)
		}
	}
	start(1)
	call(t, s, "/lobby/Enter", uid, 1)
	start(2)
	loss := call(t, s, "/explore/End", uid, 1, "log_id", "2", "cleared_wave", "1", "play_info", `{"clear":0,"item_use":[]}`).(Object)
	if len(loss["item"].([]any)) != 0 || len(call(t, s, "/explore/GetInst", uid, 1).(Object)["play_log"].([]any)) != 0 {
		t.Fatal(loss)
	}
	start(3)
	call(t, s, "/explore/End", uid, 1, "log_id", "3", "cleared_wave", "2", "play_info", `{"clear":1,"item_use":[]}`)
	start(3)
	ack(t, s, uid, 37, 1, 1)
}

func lapisRequirement(t *testing.T, s *Server, uid int) float64 {
	t.Helper()
	for _, raw := range call(t, s, "/reference/GetItem", uid, 1).(Object)["item"].([]any) {
		item := raw.(Object)
		if item["use_type"] == 3.0 && item["effect"] == guideSearch {
			qty := item["collect_qty"].(float64)
			if qty != 20 || item["id"] != s.searches[guideSearch].TraceID || qty != float64(s.searches[guideSearch].Collect) {
				t.Fatal("Lapis catalog mismatch", item)
			}
			return qty
		}
	}
	t.Fatal("missing Lapis traces")
	return 0
}

func TestLapisVictoryReplay(t *testing.T) {
	for _, initial := range []int{0, 8, 10, 13, 20, 23} {
		t.Run(strconv.Itoa(initial), func(t *testing.T) {
			s := server(t, ":memory:")
			const uid = 58
			opening(t, s, uid)
			for stage := 1; stage <= 10; stage++ {
				winStage(t, s, uid, stage)
			}
			ack(t, s, uid, 37, 0, 1)
			offer := s.searches[guideSearch]
			if offer.Collect != 20 {
				t.Fatal(offer.Collect)
			}
			if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
				p.Search.Cleared = map[string]bool{guideSearch: true}
				p.Search.LastID = 1
				p.Search.Last = &searchResult{Guided: true, Log: 1, Wave: 2, Max: 2, Boxes: []Object{{"ref_id": offer.TraceID, "qty": 10}}}
				if initial > 0 {
					p.grantStack(offer.TraceID, initial)
				}
				return ok(nil)
			}); err != nil {
				t.Fatal(err)
			}
			check := func(want float64) {
				t.Helper()
				for _, row := range call(t, s, "/lobby/GetItemInven", uid, 1).(Object)["item"].([]any) {
					it := row.(Object)
					if it["ref_id"] == offer.TraceID {
						if it["qty"] != want {
							t.Fatalf("expected %v, got %v", want, it["qty"])
						}
						return
					}
				}
				if want != 0 {
					t.Fatalf("expected %v Lapis traces", want)
				}
			}
			check(float64(initial))
			check(float64(initial))
			call(t, s, "/explore/Begin", uid, 1, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0", "friend_pvid", "0", "friend_leader_id", "0", "vfid", lantern, "wave_info", "1")
			finish := func(log string, code int) Object {
				return call(t, s, "/explore/End", uid, code, "log_id", log, "cleared_wave", "2", "play_info", `{"clear":1,"item_use":[]}`).(Object)
			}
			finish("2", 2001)
			check(float64(initial))
			required := lapisRequirement(t, s, uid)
			need := max(0, required-float64(initial))
			replay := finish("1", 1)
			items := replay["item"].([]any)
			if need > 0 {
				if len(items) != 1 || items[0].(Object)["added"] != need || replay["reward_item"].([]any)[0].(Object)["qty"] != need {
					t.Fatal(items)
				}
			} else if len(items) != 0 {
				t.Fatal(items)
			}
			if items := finish("1", 1)["item"].([]any); len(items) != 0 {
				t.Fatal(items)
			}
			check(float64(initial) + need)
			if initial == 13 {
				// Even spending traces before the acknowledgement cannot farm a replay.
				if _, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
					for i, it := range p.Items {
						if it.Ref == offer.TraceID {
							p.Items[i].Qty--
						}
					}
					return ok(nil)
				}); err != nil {
					t.Fatal(err)
				}
				if items := finish("1", 1)["item"].([]any); len(items) != 0 {
					t.Fatal(items)
				}
				check(19)
				return
			}
			ack(t, s, uid, 37, 1, 1)
			ack(t, s, uid, 37, 1, 1)
			check(float64(initial) + need - required)
			if len(call(t, s, "/lobby/GetCardInven", uid, 1).([]any)) != 3 {
				t.Fatal("expected one Lapis")
			}
		})
	}
}
