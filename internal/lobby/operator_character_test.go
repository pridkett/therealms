package lobby

import (
	"image"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestOperatorCharacterStagesIndependentScoresAndAppearance(t *testing.T) {
	appearance := founder.Appearance{Face: "scarred", Palette: "river", FacialHair: "beard", Seed: 4}
	view := world.OperatorCharacter{
		OperatorCharacterRef: world.OperatorCharacterRef{WorldID: "test", RulerID: "ruler", HeroID: "hero"},
		Revision:             7,
		CompanyGold:          24,
		Hero: founder.Hero{
			Name: "Orin", HP: 11, MaxHP: 11, Appearance: appearance,
			Gear: founder.Kit{Pack: []founder.Item{{ID: "arrow", Name: "Arrows", Quantity: 20}}},
		},
	}
	e := operatorCharacterEditor{}
	e.load(view)
	if e.dirty() {
		t.Fatal("opening the saved sheet staged an edit")
	}
	e.hero.Gear.Pack[0].Quantity = 30
	e.hero.Scores = founder.Scores{
		Strength: 18, Dexterity: 18, Constitution: 18, Intelligence: 18, Wisdom: 18, Charisma: 18,
	}
	e.hero.Appearance = appearance.WithSeed(53)
	e.gold = 75
	edit := e.edit()
	if edit.Revision != 7 || edit.HeroID != "hero" || edit.AcknowledgeActive || edit.Name != nil {
		t.Fatalf("incorrect staged edit identity or approval: %+v", edit)
	}
	if edit.Scores == nil || edit.Scores.Total() != 108 || edit.CompanyGold == nil || *edit.CompanyGold != 75 {
		t.Fatalf("expected six independent scores and a gold change: %+v", edit)
	}
	if edit.AppearanceSeed == nil || *edit.AppearanceSeed != 53 || edit.Appearance == nil ||
		!edit.Appearance.HasScar() || edit.Appearance.FacialHair != "beard" {
		t.Fatalf("expected a reproducible visual change preserving details: %+v", edit)
	}
	if edit.Pack == nil || (*edit.Pack)[0].Quantity != 30 || view.Hero.Gear.Pack[0].Quantity != 20 {
		t.Fatalf("inventory changes were not isolated from the opened sheet: %+v", edit.Pack)
	}
}

func TestOperatorCharacterKitOverridesUseSelectedKitAsBaseline(t *testing.T) {
	kits := founder.Kits(founder.Fighter)
	e := operatorCharacterEditor{}
	e.load(world.OperatorCharacter{Hero: founder.Hero{Gear: kits[0]}})
	e.hero.Gear = kits[1]
	e.hero.Gear.Weapon = kits[0].Weapon
	edit := e.edit()
	if edit.KitID == nil || *edit.KitID != kits[1].ID || edit.WeaponID == nil || *edit.WeaponID != kits[0].Weapon.ID {
		t.Fatalf("expected selected kit with an explicit override to the previous weapon: %+v", edit)
	}
}

func TestOperatorCharacterDisambiguatesDeathAndActiveWarning(t *testing.T) {
	for _, tc := range []struct {
		hero    founder.Hero
		label   string
		revived bool
	}{
		{hero: founder.Hero{HP: -10}, label: "Dead", revived: true},
		{hero: founder.Hero{HP: 0, Destroyed: true}, label: "Gone", revived: true},
		{hero: founder.Hero{HP: -1}, label: "Dying", revived: false},
	} {
		e := operatorCharacterEditor{}
		e.load(world.OperatorCharacter{Hero: tc.hero})
		if operatorCharacterCondition(e.hero) != tc.label {
			t.Fatalf("condition %s should be %s", operatorCharacterCondition(e.hero), tc.label)
		}
		e.hero.HP, e.hero.Destroyed = 1, false
		if e.edit().Revive != tc.revived {
			t.Fatalf("%s had incorrect revive flag", tc.label)
		}
	}
	e := operatorCharacterEditor{}
	if e.warning() != "" {
		t.Fatal("offline character displayed an active warning")
	}
	e.view.Active = true
	frame := e.paint(image.Pt(640, 400), identityImages{}, 'W')
	if !slices.Contains(frame.text, "Player active · Live play can conflict with character edits.") || len(frame.controls) != len(e.actions()) {
		t.Fatalf("active sheet omitted warning or a control: %+v", frame.text)
	}
}
