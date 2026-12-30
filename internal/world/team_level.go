// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"math"
	"sort"
)

// Preserve ten tutorial steps. The subsequent geometric costs reach
// 1,916,250 XP after 149 steps (1,825 days at 420 fuel and 30 XP/12 fuel).
const teamCap = 150

var teamThresholds = func() [teamCap]int {
	var levels [teamCap]int
	cost, total := 100.0, 0.0
	for i := 1; i < teamCap; i++ {
		if i > 10 {
			cost *= 1.050308028322699
		}
		total += cost
		levels[i] = int(math.Round(total))
	}
	return levels
}()

func teamLevel(exp int) int {
	return sort.Search(len(teamThresholds), func(i int) bool { return teamThresholds[i] > exp })
}

// Retain earned levels and fractional progress. Carry XP beyond the old
// cap forward without replaying past fuel awards.
func (p *Player) migrateTeamXP() {
	if p.TeamCurve {
		return
	}
	p.TeamCurve = true
	index := min(99, p.XP/100)
	if index == 99 {
		p.XP = teamThresholds[index] + (p.XP - 9900)
		p.MaxAP += teamLevel(p.XP) - 100
	} else {
		p.XP = teamThresholds[index] + (p.XP%100)*(teamThresholds[index+1]-teamThresholds[index])/100
	}
}
