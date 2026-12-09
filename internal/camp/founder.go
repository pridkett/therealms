package camp

import (
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

func FromFounder(hero founder.Hero) Member {
	member := Member{ID: hero.ID, Name: hero.Name, HP: hero.HP, MaxHP: hero.MaxHP, Prepared: slices.Clone(hero.Prepared), CurePenalty: hero.CurePenalty()}
	if hero.Destroyed {
		member.HP = min(member.HP, -10)
	}
	for _, class := range founder.Classes() {
		if class.ID == hero.Class {
			member.Slots = class.PreparationSlots
			break
		}
	}
	for _, spell := range hero.KnownSpells {
		if !slices.Contains(hero.AtWillSpells, spell) {
			member.Known = append(member.Known, spell)
		}
	}
	return member
}
