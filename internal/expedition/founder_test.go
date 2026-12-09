package expedition

import (
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestCompanyUsesRecordedEquipmentAndAmmunition(t *testing.T) {
	ranger := founder.Hero{
		ID: "ranger", Name: "Alden", Class: founder.Ranger,
		Ancestry: founder.Elf, Appearance: founder.Appearance{Face: "narrow", Palette: "forest"},
		Scores: founder.Scores{Strength: 10, Dexterity: 18, Constitution: 14, Intelligence: 10, Wisdom: 12, Charisma: 8},
		Level:  1, HP: 7, MaxHP: 12, Gear: founder.Kits(founder.Ranger)[0],
	}
	ranger.Gear.Pack[0].Quantity = 1
	projected, err := companyActors([]founder.Hero{ranger})
	if err != nil {
		t.Fatal(err)
	}
	archer := projected[0]
	if archer.HP != 7 || archer.Defense != ranger.Sheet().Defense || archer.initiativeDexterity() != 4 ||
		equippedWeapon(archer).toHit != 6 || equippedWeapon(archer).bonus != 4 ||
		archer.Founder.Ancestry != founder.Elf {
		t.Fatalf("company projection = %+v", archer)
	}
	archer.At, archer.AP = Point{3, 8}, 8
	target := Actor{ID: "test-slinger", Kind: "slinger", Name: "Slinger", Team: Foes, HP: 30, Defense: 1, At: Point{7, 8}}
	initial := State{Actors: []Actor{archer, target}, Active: archer.ID, Round: 1}
	next, _, err := Apply(initial, Command{Kind: Attack, Target: target.ID})
	if err != nil || next.Actors[0].Ammunition != 0 || next.Actors[0].AP != 4 || initial.Actors[0].Ammunition != 1 {
		t.Fatalf("firing one arrow = %+v, %v", next, err)
	}
	if _, _, err := Apply(next, Command{Kind: Attack, Target: target.ID}); err == nil {
		t.Fatal("empty quiver allowed a shot")
	}
}
