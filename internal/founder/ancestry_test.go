package founder

import (
	"reflect"
	"testing"
)

func TestExpandedAncestryDraftsPreserveFounderRules(t *testing.T) {
	start := apply(t, State{}, Command{Kind: ChooseTown, TownID: "westgate-ford"})
	start = apply(t, start, Command{Kind: BeginHero, Class: Fighter})
	before, err := start.Pending.Preview()
	if err != nil {
		t.Fatal(err)
	}
	for _, ancestry := range []struct {
		id    Ancestry
		label string
	}{
		{Tiefling, "Tiefling"},
		{Gnome, "Gnome"},
		{HalfElf, "Half-Elf"},
		{HalfOrc, "Half-Orc"},
	} {
		t.Run(ancestry.label, func(t *testing.T) {
			draft := *start.Pending
			draft.Ancestry = ancestry.id
			updated := apply(t, start, Command{Kind: UpdateDraft, Draft: &draft})
			saved := apply(t, updated, Command{Kind: SaveHero})
			hero := saved.Heroes[0]
			if hero.Ancestry != ancestry.id || hero.Ancestry.Label() != ancestry.label {
				t.Fatalf("saved ancestry %q (%s), expected %q (%s)", hero.Ancestry, hero.Ancestry.Label(), ancestry.id, ancestry.label)
			}
			if sheet := hero.Sheet(); !reflect.DeepEqual(sheet, before) {
				t.Fatalf("ancestry changed the starting sheet: %+v", sheet)
			}
		})
	}
	invalid := *start.Pending
	invalid.Ancestry = "unsupported"
	rejected(t, start, Command{Kind: UpdateDraft, Draft: &invalid}, ErrInvalid)
}
