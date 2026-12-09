package expedition

import "github.com/pridkett/therealms/internal/founder"

func exactShare(pool, count int) *founder.Experience {
	if pool == 0 || pool%count == 0 {
		return nil
	}
	share := (founder.Experience{}).Add(founder.Experience{Numerator: int64(pool), Denominator: int64(count)})
	return &share
}

func (a Award) CombatExperience() founder.Experience {
	if a.CombatShare != nil {
		return *a.CombatShare
	}
	return founder.Experience{Numerator: int64(a.CombatXP), Denominator: 1}
}

func (a Award) MissionExperience() founder.Experience {
	if a.MissionShare != nil {
		return *a.MissionShare
	}
	return founder.Experience{Numerator: int64(a.MissionXP), Denominator: 1}
}

func (a Award) TotalExperience() founder.Experience {
	return a.CombatExperience().Add(a.MissionExperience())
}

func (a *Award) ClearMissionExperience() { a.MissionXP, a.MissionShare = 0, nil }

type CarriedItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Instance string `json:"instance,omitempty"`
	Seed     int64  `json:"appearance_seed,omitempty"`
}

func (b *battle) awardCarriedItem(item *CarriedItem, actorID string) {
	if item == nil {
		return
	}
	b.state.BorneRewards = append(b.state.BorneRewards, Item{ID: item.ID, Name: item.Name, Holder: actorID, Instance: item.Instance, Seed: item.Seed})
}
