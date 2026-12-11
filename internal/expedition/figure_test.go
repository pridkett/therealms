package expedition

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/content"
)

func TestPeopleAreDressedFromTheHeroesParts(t *testing.T) {
	entries, err := Bestiary()
	if err != nil {
		t.Fatal(err)
	}
	dressed := map[string]bool{}
	for _, e := range entries {
		if e.Actor.Figure != nil {
			dressed[e.ID] = true
		}
	}
	for _, id := range []string{"orchard-keeper", "orchard-pruner", "engineer", "toll-collector", "bellwater-watch", "sella", "oren", "tovis", "mara-ferry", "fen"} {
		if !dressed[id] {
			t.Errorf("%s should be dressed from the heroes' parts", id)
		}
	}
	for _, id := range []string{"reed-boar", "vat-troll", "sunbreak-dragon", "mooring-drake"} {
		if dressed[id] {
			t.Errorf("%s is a beast and should not wear a hero's figure", id)
		}
	}
	look, err := FigureLook(content.Figure{Class: "ranger", Ancestry: "human", Weapon: "millwright-hook", Cloak: "#a5532d"})
	if err != nil || look.WeaponID != "millwright-hook" || look.Appearance.Palette != "#a5532d" {
		t.Fatalf("a pruner's hook and rust cloak should carry through: %+v %v", look, err)
	}
	for _, bad := range []content.Figure{
		{Class: "pirate", Ancestry: "human"},
		{Class: "ranger", Ancestry: "human", Weapon: "trident"},
		{Class: "ranger", Ancestry: "human", Cloak: "crimson"},
		{Class: "ranger", Ancestry: "human", Faces: "north"},
	} {
		if err := CheckFigure(bad); err == nil || !strings.Contains(err.Error(), "figure") {
			t.Errorf("%+v should be refused: %v", bad, err)
		}
	}
}
