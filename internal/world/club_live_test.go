// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const resultWin = `{"is_win":1,"clear_time":9,"dead_cnt":0,"player_total_hp":51,"player_total_hp_max":60,"enemy_total_hp":0,"enemy_total_hp_max":15,"atk_max":5,"atk_total":15,"atk_cnt":3}`

func liveServer(t *testing.T, db string, now *time.Time, socket string) *Server {
	t.Helper()
	s := server(t, db)
	s.Store.now = func() time.Time { return *now }
	if e := s.Store.EnableFightClub("", socket); e != nil {
		t.Fatal(e)
	}
	if e := s.Store.TickFightClub(t.Context()); e != nil {
		t.Fatal(e)
	}
	return s
}
func enroll(t *testing.T, s *Server, id int) {
	t.Helper()
	opening(t, s, id)
	call(t, s, "/tuto/Clear", id, 1, "type", "3", "step", "0")
	call(t, s, "/arena/Enter", id, 1)
}
func challenge(t *testing.T, s *Server, id, peer, bid, code int) any {
	t.Helper()
	revenge := "0"
	if bid > 0 {
		revenge = "1"
	}
	return call(t, s, "/arena/BattleStart", id, code, "target_pvid", strconv.Itoa(peer), "is_friendship", "0", "is_revenge", revenge, "bid", strconv.Itoa(bid))
}
func victory(t *testing.T, s *Server, id, peer int, rev string, code int) any {
	t.Helper()
	return call(t, s, "/arena/BattleComplete", id, code, "target_pvid", strconv.Itoa(peer), "is_revenge", rev, "play_info", resultWin)
}
func TestLiveClub(t *testing.T) {
	now := time.Unix(1800000000, 0)
	db := filepath.Join(t.TempDir(), "live.db")
	s := liveServer(t, db, &now, "")
	enroll(t, s, 42)
	rival := func() float64 {
		return call(t, s, "/arena/FindRival", 42, 1).(Object)["arena"].(Object)["rival_pvid"].(float64)
	}
	if rival() != 0 {
		t.Fatal("synthetic opponent")
	}
	enroll(t, s, 43)
	challenge(t, s, 42, 43, 0, 2001)
	if rival() != 43 {
		t.Fatal("missing rival")
	}
	first := challenge(t, s, 42, 43, 0, 1)
	call(t, s, "/arena/SaveComment", 43, 1, "comment_info", `{"win_message":"changed"}`)
	if !reflect.DeepEqual(first, challenge(t, s, 42, 43, 0, 1)) {
		t.Fatal("snapshot changed")
	}
	victory(t, s, 42, 43, "1", 2001)
	win := victory(t, s, 42, 43, "0", 1)
	s.Store.Close()
	s = liveServer(t, db, &now, "")
	if !reflect.DeepEqual(win, victory(t, s, 42, 43, "0", 1)) {
		t.Fatal("lost receipt")
	}
	incoming := func(id int) []any {
		return call(t, s, "/arena/GetDefenseList", id, 1).(Object)["arena"].(Object)["defense_list"].([]any)
	}
	records := incoming(43)
	if len(records) != 1 || records[0].(Object)["defense"].(Object)["is_win"] != float64(0) {
		t.Fatal(records)
	}
	bid := int(records[0].(Object)["bid"].(float64))
	challenge(t, s, 42, 43, bid, 2001)
	now = now.Add(time.Second)
	challenge(t, s, 43, 42, bid, 1)
	victory(t, s, 43, 42, "1", 1)
	challenge(t, s, 43, 42, bid, 2001)
	if incoming(43)[0].(Object)["revenged"] != float64(1) {
		t.Fatal("missing revenge")
	}
	challenge(t, s, 42, 43, int(incoming(42)[0].(Object)["bid"].(float64)), 2001)
	page := func(id int) Object {
		return call(t, s, "/arena/GetGlobalRankList", id, 1, "page", "1", "page_scale", "10").(Object)["list"].([]any)[0].(Object)["battle"].(Object)
	}
	if row := page(43); row["pvid"] != float64(42) || row["rating_point"] != float64(15) {
		t.Fatal(row)
	}
	if call(t, s, "/arena/GetMyRank", 43, 1).(Object)["rank"] != float64(2) {
		t.Fatal("tie")
	}
	rival()
	challenge(t, s, 42, 43, 0, 1)
	now = time.Unix(((clubSeason(now.Unix())+1)*7-3)*daySeconds, 0)
	victory(t, s, 42, 43, "0", 2001)
	for range 2 {
		if bp := call(t, s, "/scheduler/RefreshFuel", 42, 1).(Object)["bp"]; bp != float64(7) {
			t.Fatal("over-cap refund", bp)
		}
	}
	call(t, s, "/arena/Enter", 42, 1)
	if row := page(42); row["rating_point"] != float64(13) || row["win"] != float64(0) {
		t.Fatal(row)
	}
	prev := call(t, s, "/arena/PrevSeasonRanking", 42, 1).([]any)
	if len(prev) != 2 || prev[0].(Object)["point"] != float64(15) {
		t.Fatal(prev)
	}
	call(t, s, "/arena/WeeklyReward", 42, 1)
	call(t, s, "/arena/WeeklyReward", 42, 2001)
	now = now.Add(14 * 24 * time.Hour)
	call(t, s, "/arena/Enter", 43, 1)
	call(t, s, "/arena/WeeklyReward", 43, 1)
	call(t, s, "/arena/WeeklyReward", 43, 2001)
	if page(43)["rating_point"] != float64(9) {
		t.Fatal("missed weeks")
	}
	tx, e := s.Store.db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if e = deletePlayer(t.Context(), tx, 42); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	if page(43)["pvid"] != float64(43) {
		t.Fatal("erasure")
	}
}
func TestLiveClubConcurrent(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := liveServer(t, ":memory:", &now, "")
	enroll(t, s, 21)
	enroll(t, s, 22)
	call(t, s, "/arena/FindRival", 21, 1)
	challenge(t, s, 21, 22, 0, 1)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { victory(t, s, 21, 22, "0", 1) })
	}
	wg.Wait()
	var n, points int
	if e := s.Store.db.QueryRow("SELECT count(*),max(points) FROM fc_battles JOIN fc_scores ON attacker=id WHERE won=1").Scan(&n, &points); e != nil || n != 1 || points != 15 {
		t.Fatal(n, points, e)
	}
}
func TestLiveClubSocket(t *testing.T) {
	bin := os.Getenv("CLUB_TEST_BINARY")
	if bin == "" {
		t.Skip("provide CLUB_TEST_BINARY for the separate service")
	}
	socket := filepath.Join(t.TempDir(), "rank.sock")
	start := func() *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), bin)
		cmd.Env = append(os.Environ(), "FIGHT_SOCKET="+socket)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		})
		for range 100 {
			if c, err := net.DialTimeout("unix", socket, 100*time.Millisecond); err == nil {
				c.Close()
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return cmd
	}
	cmd := start()
	now := time.Unix(1800000000, 0)
	s := liveServer(t, ":memory:", &now, socket)
	enroll(t, s, 53)
	enroll(t, s, 54)
	index := s.Store.competition.index
	check := func(want uint32) {
		t.Helper()
		for range 200 {
			var v string
			if err := s.Store.db.QueryRow("SELECT version FROM fc_seasons").Scan(&v); err != nil {
				t.Fatal(err)
			}
			if r, ok := index.query(indexRequest{Version: v, Limit: 10}); ok && len(r.IDs) == 2 && r.IDs[0] == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("service did not converge")
	}
	check(53)
	call(t, s, "/arena/FindRival", 54, 1)
	challenge(t, s, 54, 53, 0, 1)
	victory(t, s, 54, 53, "0", 1)
	check(54)
	index.metrics.take()
	cmd.Process.Kill()
	cmd.Wait()
	if call(t, s, "/arena/GetMyRank", 54, 1).(Object)["rank"] != float64(1) {
		t.Fatal("fallback")
	}
	if v := index.metrics.take(); v.Fallbacks == 0 || v.Unavailable+v.Timeout == 0 || v.DirectSQL != 0 {
		t.Fatal(v)
	}
	start()
	for index.rebuilding.Load() {
		time.Sleep(time.Millisecond)
	}
	index.retry.Store(0)
	check(54)
	if v := index.metrics.take(); v.Hits == 0 {
		t.Fatal(v)
	}
}

func TestLiveClubReaders(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s := liveServer(t, filepath.Join(t.TempDir(), "readers.db"), &now, "")
	s.Store.track = true
	for _, id := range []int{101, 102, 103} {
		enroll(t, s, id)
	}
	find := func() int {
		return int(call(t, s, "/arena/FindRival", 101, 1).(Object)["arena"].(Object)["rival_pvid"].(float64))
	}
	first := find()
	out := call(t, s, "/arena/RefreshRival", 101, 1, "price_type", "2", "price", "100").(Object)
	peer := find()
	if first == peer || out["user"].(Object)["gold"].(Object)["cur"] != float64(9900) {
		t.Fatal("refresh", out)
	}
	challenge(t, s, 101, peer, 0, 1)
	var group sync.WaitGroup
	for range 32 {
		group.Go(func() {
			rows := call(t, s, "/arena/GetGlobalRankList", 101, 1, "page", "1", "page_scale", "50").(Object)["list"].([]any)
			if len(rows) != 3 {
				t.Error(len(rows))
				return
			}
			for i, item := range rows {
				if item.(Object)["battle"].(Object)["rank"] != float64(i+1) {
					t.Error("rank")
				}
			}
		})
	}
	victory(t, s, 101, peer, "0", 1)
	group.Wait()
	victory(t, s, 101, peer, "0", 1)
	var attacks int
	if err := s.Store.db.QueryRow("SELECT count(*) FROM gameplay_outbox WHERE bid>0 AND pvid=101 AND won=1 AND revenge=0").Scan(&attacks); err != nil || attacks != 1 {
		t.Fatal("live attack event", err, attacks)
	}
	if journeyCounts(t, s.Store, uint32(peer))["club_defense_losses"] != 1 {
		t.Fatal("defense telemetry")
	}
	if find() != first {
		t.Fatal("repeated rival")
	}
	challenge(t, s, 101, first, 0, 1)
	call(t, s, "/arena/BattleComplete", 101, 1, "target_pvid", strconv.Itoa(first), "is_revenge", "0", "play_info", strings.Replace(resultWin, `"is_win":1`, `"is_win":0`, 1))
	if row := call(t, s, "/arena/Enter", 101, 1).(Object)["user"].(Object)["battle"].(Object); row["rating_point"] != float64(5) || row["lose"] != float64(1) {
		t.Fatal(row)
	}
	if journeyCounts(t, s.Store, uint32(first))["club_defense_wins"] != 1 {
		t.Fatal("defense win")
	}
	if err := s.Store.EnableFightClub("101", ""); err == nil {
		t.Fatal("invalid carry")
	}
}

func TestLiveClubUpgrade(t *testing.T) {
	s := server(t, ":memory:")
	enroll(t, s, 2)
	call(t, s, "/arena/FindRival", 2, 1)
	challenge(t, s, 2, 4, 0, 1)
	if err := s.Store.EnableFightClub("80", ""); err != nil {
		t.Fatal(err)
	}
	if value := call(t, s, "/scheduler/RefreshFuel", 2, 1).(Object)["bp"]; value != float64(6) {
		t.Fatal("NPC invitation", value)
	}
	enter := call(t, s, "/arena/Enter", 2, 1).(Object)["user"].(Object)
	if enter["battle"].(Object)["rating_point"] != float64(0) {
		t.Fatal(enter)
	}
	challenge(t, s, 2, 4, 0, 2001)
	enroll(t, s, 7)
	call(t, s, "/arena/FindRival", 2, 1)
	challenge(t, s, 2, 7, 0, 1)
	victory(t, s, 2, 7, "0", 1)
	now := s.Store.now()
	for i := 1; i <= 2; i++ {
		now = now.Add(7 * 24 * time.Hour)
		s.Store.now = func() time.Time { return now }
		row := call(t, s, "/arena/Enter", 2, 1).(Object)["user"].(Object)
		if i == 1 {
			if row["battle"].(Object)["rating_point"] != float64(12) {
				t.Fatal(row)
			}
			call(t, s, "/arena/Enter", 7, 1)
			call(t, s, "/arena/FindRival", 2, 1)
			challenge(t, s, 2, 7, 0, 1)
			victory(t, s, 2, 7, "0", 1)
		}
	}
	call(t, s, "/arena/WeeklyReward", 2, 1)
	call(t, s, "/arena/WeeklyReward", 2, 2001)
	call(t, s, "/arena/Enter", 2, 1)
	call(t, s, "/arena/WeeklyReward", 2, 1)
	call(t, s, "/arena/WeeklyReward", 2, 2001)
}
