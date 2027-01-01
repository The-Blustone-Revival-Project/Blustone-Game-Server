// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"slices"
	"strconv"
)

// Integrated progress uses the PV-approved peer projection. Lab opponents
// remain private to each fixture player.
func (p *Player) friendProgress(path string, who Identity, f url.Values) Reply {
	rows := []Object{}
	switch path {
	case "/world/GetFriendMissionRecord":
		if who.VIP != nil {
			for _, id := range who.Friends {
				if friend := who.Peers[id]; friend != nil {
					rows = append(rows, Object{"pvid": id, "profile_url": defaultPhoto, "stage": stageID(max(1, len(friend.Stars)))})
				}
			}
			return ok(rows)
		}
		for _, g := range guilds {
			id := p.guildLeader(g)
			if slices.Contains(who.Friends, id) {
				friend := p.localHunter(id)
				rows = append(rows, Object{"pvid": id, "profile_url": defaultPhoto, "stage": stageID(len(friend.Stars))})
			}
		}
		return ok(rows)
	case "/world/GetFriendlyBattleInfo", "/arena/BattleStart":
		id, valid := number(f, "target_pvid")
		if !valid || id == 0 || uint32(id) == p.PVID {
			return reject("invalid friendly target")
		}
		if !slices.Contains(who.Friends, uint32(id)) {
			return Reply{10177, nil}
		}
		if p.Club.Season == 0 || p.Club.Active != 0 || p.Battle != nil || p.Abyss.Active != nil || p.Search.Active != nil || path == "/arena/BattleStart" && p.dispatchConflict(p.Club.Attack) {
			return reject("friendly match unavailable")
		}
		for i, g := range guilds {
			if p.guildLeader(g) == uint32(id) {
				if path == "/arena/BattleStart" {
					if f.Get("bid") != "0" || f.Get("is_revenge") != "0" || f.Has("deck_info") {
						return reject("invalid friendly match")
					}
					// The local spar ends on the device. Never open a ranked
					// reservation, debit an invitation or award chips.
					return p.combatPreview(i)
				}
				return ok(Object{"rival": p.defender(i, who.Name)})
			}
		}
		return reject("no private defense")
	}
	if path == "/mirage/GetFriendInfo" {
		if p.cruiseProgress() < 25 {
			return reject("Mirage locked")
		}
		for i, g := range guilds {
			if slices.Contains(who.Friends, p.guildLeader(g)) {
				// The two private captains have reached floors two and one respectively.
				rows = append(rows, Object{"floor": 2 - i, "nick_list": []string{g.Leader}})
			}
		}
		return ok(rows)
	}
	if p.Club.Season == 0 {
		return reject("enter Fight Club first")
	}
	for _, participant := range p.standings(who.Name) {
		b := participant["battle"].(Object)
		id := b["pvid"].(uint32)
		if id == p.PVID || slices.Contains(who.Friends, id) {
			rows = append(rows, Object{"pvid": id, "rank": b["rank"], "rating_point": b["rating_point"], "win": b["win"], "lose": b["lose"]})
		}
	}
	return ok(Object{"list": rows})
}

// Only a current PV friendship permits borrowing a real leader. Public
// profile visibility and a matching instance ID are insufficient.
func helperID(raw string, who Identity) (uint32, bool) {
	id, err := strconv.ParseUint(raw, 10, 32)
	peer := uint32(id)
	return peer, err == nil && peer != 0 && peer != who.PVID && slices.Contains(who.Friends, peer)
}

func (p *Player) helper(f url.Values, who Identity) (string, Object, bool) {
	vfid := f.Get("vfid")
	if vfid == "0" {
		vfid = ""
	}
	leader := f.Get("friend_leader_id")
	if f.Get("friend_pvid") == "0" {
		if vfid == "" {
			return "", nil, leader == "0"
		}
		if vfid != lantern || (leader != "0" && leader != "900000001") {
			return "", nil, false
		}
		return lantern, Object{"inst_id": 900000001, "card_ref_id": "001", "ref_id": "001", "vfid": lantern}, true
	}
	id, valid := helperID(f.Get("friend_pvid"), who)
	if !valid || vfid != "" {
		return "", nil, false
	}
	friend := who.Peers[id]
	if who.VIP == nil {
		// Only the isolated lab projects simulated captains.
		for _, g := range guilds {
			if p.guildLeader(g) == id {
				friend = p.localHunter(id)
				break
			}
		}
	}
	if friend == nil || !friend.hasRepresentative() || leader != strconv.Itoa(friend.Leader) {
		return "", nil, false
	}
	card := friend.card(friend.Leader)
	row := friend.cardView(card)
	row["pvid"], row["card_ref_id"] = id, card.Ref
	return strconv.FormatUint(uint64(id), 10), row, true
}
