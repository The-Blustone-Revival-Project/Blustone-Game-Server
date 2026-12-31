// SPDX-License-Identifier: GPL-3.0-only
// Package balance supplies the versioned defaults for standalone binaries.
package balance

import "embed"

//go:embed gem-gacha.json gem-polishing.json guild-benefits.json daily-sign-in.json veteran-days.json item-icons.json hunter-search.json hunter-ranks.json abyss.json defeat-refunds.json markets.json fight-club.json fourth-transcendence.json dispatch.json stage-balance.json cruise-power.json cruise-enemies.json daily-goals.json fishing.json slingshot.json recruitment.json
var Defaults embed.FS

// CruiseCurves contains optional, generated Cruise-only profiles.
//
//go:embed curves/*.json
var CruiseCurves embed.FS
