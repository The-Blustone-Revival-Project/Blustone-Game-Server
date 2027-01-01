// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"slices"
	"strings"
)

type episodeCatalog struct {
	IDs      []string
	Chapters []struct {
		ID      string
		Stories []string
		Items   []struct {
			Ref string `json:"ref_id"`
			Qty int
		}
	}
}

// r_ marks viewing an entry. Only unprefixed story IDs earn chapter credit.
// The native episode battle is local and is separate from an expedition.
func (e episodeCatalog) update(p *Player, path, id string) Reply {
	if path == "/episode/Read" {
		if !slices.Contains(e.IDs, strings.TrimPrefix(id, "r_")) {
			return reject("unknown episode")
		}
		if slices.Contains(p.Episodes, id) {
			return ok(p.quests())
		}
		if !strings.HasPrefix(id, "r_") {
			if p.cruiseProgress() < 13 {
				return reject("Airport missions locked")
			}
			for _, chapter := range e.Chapters {
				n := slices.Index(chapter.Stories, id)
				if n > 0 && !slices.Contains(p.Episodes, chapter.Stories[n-1]) {
					return reject("previous story incomplete")
				}
			}
		}
		p.Episodes = append(p.Episodes, id)
		return ok(p.quests())
	}
	if slices.Contains(p.EpisodeRewards, id) {
		return reject("episode reward claimed")
	}
	for _, chapter := range e.Chapters {
		if chapter.ID != id {
			continue
		}
		for _, story := range chapter.Stories {
			if !slices.Contains(p.Episodes, story) {
				return reject("unfinished chapter")
			}
		}
		out := p.quests()
		items := []Object{}
		// The episode popup treats the absolute free Manda balance as a
		// reward and ignores gold. Deliver currency via the supply wallet
		// handler instead. A null user skips the client's wallet sync.
		parcel := episodeParcel{Chapter: id}
		for _, item := range chapter.Items {
			switch item.Ref {
			case "FMD1":
				parcel.Free += item.Qty
			case "RP1":
				parcel.Gold += item.Qty
			default:
				items = append(items, p.grantStack(item.Ref, item.Qty))
			}
		}
		if parcel.Gold > 0 || parcel.Free > 0 {
			parcel.ID = p.NextID
			p.NextID++
			p.Supply.EpisodeParcels = append(p.Supply.EpisodeParcels, parcel)
		}
		out["item"], out["user"] = items, nil
		p.EpisodeRewards = append(p.EpisodeRewards, id)
		return ok(out)
	}
	return reject("unknown chapter")
}
