package westgateui

import (
	"bytes"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
)

func TestEditedEquipmentMatchesPreviewAndEncounterIcon(t *testing.T) {
	hero, err := founder.NewRecruit(founder.Fighter, "test-fighter", "Orin", "Westgate", 1)
	if err != nil {
		t.Fatal(err)
	}
	baseline := renderBattleIcon(hero.VisualIdentity())
	legacy := hero.VisualIdentity()
	legacy.ArmorID, legacy.Shield = "", nil
	if !bytes.Equal(renderBattleIcon(legacy).Pix, baseline.Pix) {
		t.Fatal("legacy kit fallback changed the starter gear rendering")
	}

	hero.Gear.Armor = founder.Kits(founder.Wizard)[0].Armor
	hero.Gear.Shield = false
	preview := renderBattleIcon(hero.VisualIdentity())
	if bytes.Equal(preview.Pix, baseline.Pix) {
		t.Fatal("changing armor and removing the shield left the icon unchanged")
	}
	scene, err := expedition.NewWithCompany(expedition.ApproachGallery, []founder.Hero{hero}, 1)
	if err != nil {
		t.Fatal(err)
	}
	n := slices.IndexFunc(scene.Actors, func(actor expedition.Actor) bool { return actor.ID == hero.ID })
	if n < 0 {
		t.Fatal("adventurer absent from the encounter")
	}
	look, ok := battleIdentity(scene.Actors[n])
	if !ok || look.ArmorID != hero.Gear.Armor.ID || look.Shield == nil || *look.Shield {
		t.Fatalf("encounter lost the edited gear: %+v", look)
	}
	if !bytes.Equal(renderBattleIcon(look).Pix, preview.Pix) {
		t.Fatal("the encounter and character preview display different gear")
	}
}
