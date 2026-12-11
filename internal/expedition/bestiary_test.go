package expedition

import (
	"slices"
	"testing"
)

func TestBestiaryListsEveryShippedCreature(t *testing.T) {
	entries, err := Bestiary()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.ID)
		if e.Name == "" || e.SiteName == "" || e.HP <= 0 {
			t.Errorf("%s lacks a name, site or hit points: %+v", e.ID, e)
		}
	}
	for _, want := range []string{"mooring-drake", "reed-slinger", "silt-runner", "toll-collector", "engineer",
		"orchard-keeper", "reed-boar", "orchard-pruner", "vat-troll", "apparition", "bellwater-watch",
		"sunbreak-dragon", "brush-runner", "ridge-runner", "sella", "oren", "fen"} {
		if !slices.Contains(ids, want) {
			t.Errorf("the bestiary is missing %s: %v", want, ids)
		}
	}
	for _, e := range entries {
		if e.ID == "orchard-pruner" && len(e.Names) != 2 {
			t.Errorf("both pruners should be named: %v", e.Names)
		}
		if e.ID == "sunbreak-dragon" && (e.XP == 0 || !slices.Contains(e.Traits, "breath")) {
			t.Errorf("the dragon should carry its XP and breath: %+v", e)
		}
	}
}
