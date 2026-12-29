// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

const activityClaim = "/supply/ActivityReward"

func TestActivitySchedule(t *testing.T) {
	const midnight = int64(1800000000 / daySeconds * daySeconds)
	const uid = 705
	db := filepath.Join(t.TempDir(), "fuel.db")
	s := server(t, db)
	now := midnight + 8*3600 - 1
	clock := func() time.Time { return time.Unix(now, 0) }
	s.Store.now = clock
	menu := call(t, s, "/reference/V2_GetSupply", uid, 1).(Object)["activity"].([]any)
	if len(menu) != 4 {
		t.Fatal("wrong number of deliveries", len(menu))
	}
	check := func(path string, next int, want [4]int) {
		t.Helper()
		state := call(t, s, path, uid, 1).(Object)
		rows := state["activity"].([]any)
		if len(rows) != 4 || state["activity_refresh_utc"] != float64(midnight+int64(next)*3600) {
			t.Fatal("wrong refresh", state)
		}
		for i, row := range rows {
			entry := row.(Object)
			if entry["id"] != menu[i].(Object)["id"] || entry["status"] != float64(want[i]) {
				t.Fatal("wrong delivery state", now, rows)
			}
		}
	}
	check("/lobby/V2_GetSupplyInst", 8, [4]int{})
	var status [4]int
	for i, hour := range []int{8, 12, 16, 20} {
		row := menu[i].(Object)
		id := row["id"].(string)
		if row["start_time"] != fmt.Sprintf("%02d:00", hour) || row["end_time"] != fmt.Sprintf("%02d:00", hour+4) || row["ap"] != float64(45) {
			t.Fatal("wrong cell", row)
		}
		now = midnight + int64(hour)*3600 - 1
		call(t, s, activityClaim, uid, 2001, "id", id)
		now++
		status[i] = 1
		check("/supply/Refresh", hour+4, status)
		result := call(t, s, activityClaim, uid, 1, "id", id).(Object)
		target := result["target_inst"].(Object)
		ap := result["user"].(Object)["ap"].(Object)
		if target["id"] != id || target["status"] != float64(2) || ap["prev"] != float64(50+45*i) ||
			ap["cur"] != float64(50+45*(i+1)) || ap["ap_charge_time"] != float64(0) {
			t.Fatal("wrong fuel receipt", result)
		}
		if i == 1 {
			s.Store.Close()
			s = server(t, db)
			s.Store.now = clock
		}
		status[i] = 2
		check("/lobby/V2_GetSupplyInst", hour+4, status)
		call(t, s, activityClaim, uid, 2001, "id", id)
		// A second player skips earlier windows and claims in the last second.
		now += 4*3600 - 1
		call(t, s, activityClaim, uid+1+i, 1, "id", id)
		now++
		call(t, s, activityClaim, uid+11+i, 2001, "id", id)
	}
	check("/supply/Refresh", 32, [4]int{})
	now += 8 * 3600
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_0")
	balance := call(t, s, "/lobby/Enter", uid, 1).(Object)["user"].(Object)["ap"]
	if balance != float64(50+5*45) {
		t.Fatal("fuel lost or duplicated", balance)
	}
}

func TestActivityOmitsZeroBonusAwards(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 729
	rows := call(t, s, "/reference/GetGuildLevelBenefits", uid, 1).([]any)
	if len(rows) != len(s.balance.tiers) {
		t.Fatal("missing guild tiers")
	}
	for i, raw := range rows {
		amount, present := raw.(Object)["ap"]
		want := *s.balance.tiers[i].Fuel
		if present != (want > 0) || present && amount != float64(want) {
			t.Fatalf("guild level %d fuel %v, want %d or omitted for zero", i, amount, want)
		}
	}
	vip := call(t, s, "/reference/GetLevel", uid, 1).(Object)["vip"].([]any)
	for _, raw := range vip {
		perks, _ := raw.(Object)["benefit"].([]any)
		for _, entry := range perks {
			perk := entry.(Object)
			if perk["benefit_id"] == "UPGRADE_REWARD_ACTIVITY_SUPPLY_AP" && perk["param"] == "0" {
				t.Fatal("zero veteran fuel perk")
			}
		}
	}
}

func TestActivityVeteranAndGuild(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 730
	now := time.Unix(1800000000, 0) // 08:00 UTC
	s.Store.now = func() time.Time { return now }
	var xp uint32
	validate := s.Validate
	s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
		identity, err := validate(ctx, id, otp)
		identity.VIP = &xp
		return identity, err
	}
	vip := call(t, s, "/reference/GetLevel", uid, 1).(Object)["vip"].([]any)
	if len(vip) != 16 {
		t.Fatal("need an unranked row and fifteen veteran levels")
	}
	thresholds := []uint32{0, 40, 280, 560, 1200, 2400, 3600, 4800, 7200, 10800, 14600, 21920, 29200, 43800, 58400, 73000}
	for i, name := range []string{"Beginner", "Professional", "Expert", "Guru", "Legendary"} {
		for rank := 1; rank <= 3; rank++ {
			level := 3*i + rank
			row := vip[level].(Object)
			xp = uint32(row["min_exp"].(float64))
			if row["title"] != fmt.Sprintf("%s %d", name, rank) || xp != thresholds[level] {
				t.Fatal("unexpected veteran reference", row)
			}
			receipt := call(t, s, activityClaim, uid+level, 1, "id", "local_fuel_0").(Object)
			if receipt["user"].(Object)["ap"].(Object)["cur"] != float64(50+45+i*5) {
				t.Fatal("incorrect veteran fuel", row, receipt)
			}
		}
	}
	xp = 29200 // Guru 3
	opening(t, s, uid)
	call(t, s, "/guild/Apply", uid, 1, "guild_id", "11")
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.Gold = 150000
		return ok(Object{})
	}); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []string{"100000", "49000"} {
		call(t, s, "/guild/Donate", uid, 1, "amount", amount)
	}
	guild := call(t, s, "/guild/GetDetailInfo", uid, 1, "guild_id", "[11]").(Object)["guilds"].([]any)[0].(Object)
	if guild["contribution"] != float64(15000) {
		t.Fatal("captain contribution missing")
	}
	check := func(i, want int) {
		t.Helper()
		receipt := call(t, s, activityClaim, uid, 1, "id", fmt.Sprintf("local_fuel_%d", i)).(Object)
		ap := receipt["user"].(Object)["ap"].(Object)
		if ap["cur"].(float64)-ap["prev"].(float64) != float64(want) {
			t.Fatal("incorrect combined supply", ap)
		}
		now = now.Add(4 * time.Hour)
	}
	// Seed level four independently of the donation rate under test.
	if _, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.Guild.Contribution = 3120000 - captainContribution
		return ok(Object{})
	}); err != nil {
		t.Fatal(err)
	}
	check(0, 45+15+4)
	call(t, s, "/guild/Leave", uid, 1)
	check(1, 45+15)
	call(t, s, "/guild/Apply", uid, 1, "guild_id", "12")
	xp = 14599 // Just below Guru 1, application still pending.
	check(2, 45+10)
	xp = 0
	check(3, 45)
}

func TestActivityLegacyReceipts(t *testing.T) {
	var c Calendar
	if err := json.Unmarshal([]byte(`{"Visits":1,"Day":1,"Fuel":[86500,108100]}`), &c); err != nil {
		t.Fatal(err)
	}
	c.visit(daySeconds + 8*3600)
	if c.fuelStatus(0, daySeconds+8*3600) != 2 || c.fuelStatus(1, daySeconds+12*3600) != 2 ||
		c.fuelStatus(2, daySeconds+16*3600) != 1 || c.fuelStatus(3, daySeconds+20*3600) != 1 {
		t.Fatal("legacy receipts did not map to the first two deliveries")
	}
}

func TestVeteranDaysRejectInvalidSchedule(t *testing.T) {
	var s Server
	days := []int{1, 7, 14, 30, 60, 90, 120, 180, 270, 365, 548, 730, 1095, 1460, 1825}
	for _, invalid := range [][]int{days[:14], append([]int{0}, days[1:]...), append([]int{7}, days[1:]...), append(days[:14:14], 53687092)} {
		if s.publishVeteranLevels(invalid, 50) == nil {
			t.Fatal("accepted invalid progression", invalid)
		}
	}
}
