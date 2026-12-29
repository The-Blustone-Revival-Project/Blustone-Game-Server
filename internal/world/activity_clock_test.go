// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"testing"
	"time"
)

func TestActivityLocalClockAcrossUTCMidnight(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 708
	const midnight = int64(1800000000 / daySeconds * daySeconds)
	now := midnight - 3600 // 08:00 in Tokyo, still the previous UTC date
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	clock := &activityClock{Offset: 9 * 3600}
	for i := range clock.Ends {
		clock.Ends[i] = now + int64(i)*4*3600
	}
	validate := s.Validate
	s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
		who, e := validate(ctx, id, otp)
		who.Clock, who.Country = clock, "CA"
		return who, e
	}
	extra := call(t, s, "/reference/GetExtra", uid, 1).(Object)
	for _, k := range []string{"server_utc", "utc_0", "server_timestamp"} {
		if extra[k] != float64(now) {
			t.Fatalf("shifted %s", k)
		}
	}
	if extra["local_time"] != float64(midnight+8*3600) {
		t.Fatal("wrong local gauge")
	}
	state := call(t, s, "/lobby/V2_GetSupplyInst", uid, 1).(Object)
	if state["activity_refresh_utc"] != float64(midnight+3*3600) {
		t.Fatal("refresh must be an absolute instant")
	}
	checkDailyUpdate(t, s, uid, call(t, s, activityClaim, uid, 1, "id", "local_fuel_0").(Object), "fuel", 1)
	now = midnight
	call(t, s, activityClaim, uid, 2001, "id", "local_fuel_0")
	now = midnight + 3*3600
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_1")
	now = clock.Ends[4]
	call(t, s, "/supply/Refresh", uid, 6) // previous-day context is no longer usable
	for i := range clock.Ends {
		clock.Ends[i] += daySeconds
	}
	fuelGoal := func() float64 {
		for _, raw := range call(t, s, "/dailyquest/GetInstList", uid, 1).([]any) {
			row := raw.(Object)
			if row["daily_quest_id"] == "fuel" {
				return row["cur_val"].(float64)
			}
		}
		t.Fatal("no fuel goal")
		return -1
	}
	now = clock.Ends[0] - 1
	if fuelGoal() != 1 {
		t.Fatal("lost progress before 08:00")
	}
	now = clock.Ends[0]
	if fuelGoal() != 0 {
		t.Fatal("stale goal after local reset")
	}
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_0")
	if fuelGoal() != 1 {
		t.Fatal("first delivery should count for the new day")
	}
}

func TestActivityOldSaveAndDateLine(t *testing.T) {
	const day = int64(20500)
	c := Calendar{Visits: 2, Day: day}
	c.Fuel[0] = day*daySeconds + 8*3600
	c.visit(day*daySeconds + 10*3600)
	if c.FuelDay != day || c.Fuel[0] == 0 {
		t.Fatal("lost old UTC claim")
	}
	// Midnight under the old schedule is noon on the same date to the west.
	now := (day + 1) * daySeconds
	c.Clock = &activityClock{Offset: -12 * 3600}
	c.visit(now)
	if c.FuelDay != day || c.Fuel[0] == 0 || c.Visits != 2 {
		t.Fatal("westbound reset or shifted attendance")
	}
	c.visit(now + 12*3600)
	if c.FuelDay != day+1 || c.Fuel[0] != 0 || c.Visits != 2 {
		t.Fatal("local midnight did not reset fuel alone")
	}
	c.visit(now + 20*3600)
	if c.Visits != 3 {
		t.Fatal("missing 08:00 visit")
	}
}

func TestLocalRewardDayAndMarket(t *testing.T) {
	const midnight = int64(1800000000 / daySeconds * daySeconds)
	for _, offset := range []int64{9 * 3600, -5 * 3600, 19800, 0} {
		c := Calendar{Clock: &activityClock{Offset: offset}}
		boundary := midnight + resetHour - offset
		c.visit(boundary - 1)
		c.LoginClaimed = true
		shop := shelf{Interval: 8 * 3600, Reset: 5}
		before := shop.localWindow(MarketState{}, boundary-1, c)
		after := shop.localWindow(MarketState{ResetShop: "paid", ResetDay: before.day}, boundary, c)
		c.visit(boundary)
		if c.LoginClaimed || c.Visits != 2 || before.deadline != boundary || after.day != before.day+1 || after.used != 0 || after.slot != before.slot+1 || after.deadline != boundary+8*3600 {
			t.Fatalf("offset %d: %+v -> %+v", offset, before, after)
		}
		c.LoginClaimed = true
		c.visit(boundary + daySeconds - 1)
		if !c.LoginClaimed || c.Visits != 2 {
			t.Fatal("extra sign-in before the next 08:00")
		}
		c.Clock.Offset = -12 * 3600
		c.visit(boundary)
		if !c.LoginClaimed || c.Visits != 2 {
			t.Fatal("backward offset reopened sign-in")
		}
	}
}
