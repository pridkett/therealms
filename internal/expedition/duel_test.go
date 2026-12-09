package expedition

import (
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestPracticeYardLendsControlSpellUsesWithoutChangingTheCompany(t *testing.T) {
	parties := [2]PartyInput(sharedParties(ApproachGallery))
	parties[0].Heroes[0].Prepared = []founder.PreparedUse{{Spell: founder.Binding, Prepared: 1, Remaining: 1}}
	for _, practice := range []bool{false, true} {
		s, err := NewDuel(parties, 17, practice)
		if err != nil {
			t.Fatal(err)
		}
		a := s.Actors[0]
		for _, spell := range []Spell{CharmPerson, DominatePerson} {
			lent := slices.ContainsFunc(a.Spells, func(use SpellUse) bool { return use.Spell == spell && use.Remaining == 1 })
			if lent != practice {
				t.Fatalf("practice=%v, %s available=%v", practice, spell, lent)
			}
		}
		if a.Binds != 1 || len(parties[0].Heroes[0].Prepared) != 1 {
			t.Fatal("yard changed the founder's existing spellbook")
		}
	}
}
