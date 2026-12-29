// SPDX-License-Identifier: GPL-3.0-only
package world

// Independent of guild level. RewardStep counts paid stars across cycles.
var contributionStars = [...]struct{ Threshold, Bundles int }{
	{750000, 1}, {2250000, 1}, {5000000, 2}, {10000000, 2},
}

func contributionRefs() []Object {
	refs := []Object{}
	for _, star := range contributionStars {
		n := star.Bundles
		refs = append(refs, Object{"contribution": star.Threshold, "reward": Object{"ap": 60 * n, "gold": 5000 * n, "item_list": []Object{{"id": "GC2", "qty": n}}}})
	}
	return refs
}

func (p *Player) claimContribution(out Object) bool {
	m := &p.Guild
	n := 0
	points := m.totalContribution()
	for {
		step := m.RewardStep
		star := contributionStars[step%len(contributionStars)]
		if points < (step/len(contributionStars))*10000000+star.Threshold {
			break
		}
		n += star.Bundles
		m.RewardStep++
	}
	if p.Gold > 2147483647-5000*n || p.AP > 2147483647-60*n {
		return false
	}
	u := Object{"gold": pair(p.Gold, p.Gold+5000*n), "guild_contribution": m.Contribution}
	items := []Object{}
	if n > 0 {
		p.Gold += 5000 * n
		u["ap"] = pair(p.AP, p.AP+60*n)
		p.AP += 60 * n
		u["ap"].(Object)["ap_charge_time"] = p.chargeTime("ap")
		items = append(items, p.grantStack("GC2", n))
	}
	out["user"], out["item"], out["card"], out["special"], out["achievement"] = u, items, []Object{}, []Object{}, []Object{}
	return true
}
