// SPDX-License-Identifier: GPL-3.0-only
//go:build clubscale

package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLiveClubScale(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s, e := Open(filepath.Join(t.TempDir(), "standings.db"), func() time.Time { return now })
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.EnableFightClub("90", ""); e != nil {
		t.Fatal(e)
	}
	if e = s.TickFightClub(t.Context()); e != nil {
		t.Fatal(e)
	}
	season := clubSeason(now.Unix())
	_, e = s.db.Exec(`WITH RECURSIVE x(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM x WHERE i<3000000)
 INSERT INTO fc_scores(season,id,points,at,nick,img,msg,wins)
 SELECT ?,i,100+i%10000,i,'Sample','009','Good game',2 FROM x`, season)
	if e != nil {
		t.Fatal(e)
	}
	now = now.Add(7 * 24 * time.Hour)
	begin := time.Now()
	if e = s.TickFightClub(t.Context()); e != nil {
		t.Fatal(e)
	}
	t.Log("3000000 records, one week elapsed", time.Since(begin))
	var n int
	if e = s.db.QueryRow(`SELECT count(*) FROM fc_scores s JOIN fc_scores t ON s.id=t.id AND s.season+1=t.season WHERE s.season=? AND s.final BETWEEN 1 AND 3000000 AND t.points=s.points*90/100 AND t.wins=0`, season).Scan(&n); e != nil || n != 3000000 {
		t.Fatal(n, e)
	}
	if e = s.db.QueryRow("SELECT count(DISTINCT final) FROM fc_scores WHERE season=?", season).Scan(&n); e != nil || n != 3000000 {
		t.Fatal(n, e)
	}
}
