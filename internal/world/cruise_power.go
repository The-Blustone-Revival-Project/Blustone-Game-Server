// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"math"
)

type cruisePowerPoint struct {
	Stage int `json:"stage"`
	Power int `json:"power"`
}

type cruisePowerCurve struct {
	PreserveTutorial bool               `json:"preserve_tutorial_stats,omitempty"`
	Opening          []int              `json:"opening"`
	Milestones       []cruisePowerPoint `json:"milestones"`
}

// Compile once at startup. Power is the preview for the entire opposing team.
func (c cruisePowerCurve) compile() ([]int, error) {
	if len(c.Opening) == 0 || len(c.Opening) >= stageCount {
		return nil, fmt.Errorf("expected 1 to %d opening stages", stageCount-1)
	}
	powers := make([]int, 0, stageCount)
	prev := 0
	for i, p := range c.Opening {
		if p <= prev || p > math.MaxInt32 {
			return nil, fmt.Errorf("invalid opening power at stage %d", i+1)
		}
		powers = append(powers, p)
		prev = p
	}
	for _, point := range c.Milestones {
		if point.Stage <= len(powers) || point.Stage > stageCount || point.Power <= prev || point.Power > math.MaxInt32 {
			return nil, fmt.Errorf("invalid milestone at stage %d", point.Stage)
		}
		span := point.Stage - len(powers)
		gain := point.Power - prev
		if gain < span {
			return nil, fmt.Errorf("insufficient power increase up to stage %d", point.Stage)
		}
		for step := 1; step <= span; step++ {
			// Round to the nearest integer without accumulating rounding error.
			powers = append(powers, prev+int((int64(gain)*int64(step)+int64(span/2))/int64(span)))
		}
		prev = point.Power
	}
	if len(powers) != stageCount {
		return nil, fmt.Errorf("last milestone must be stage %d", stageCount)
	}
	return powers, nil
}
