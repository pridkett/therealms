package expedition

import (
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/camp"
)

func TestCampUsesLocalThreatsAndShelter(t *testing.T) {
	state, err := New(ApproachLoading, 1, 8)
	if err != nil {
		t.Fatal(err)
	}
	actor := &state.Actors[0]
	actor.At = Point{X: 3, Y: 7}
	slinger := slices.IndexFunc(state.Actors, func(a Actor) bool { return a.Kind == "slinger" })
	state.Actors[slinger].At = Point{X: 5, Y: 7}
	if site, reason := CampSite(state); site != "" || reason == "" {
		t.Fatalf("a close foe gave the party a campsite: %s, %s", site, reason)
	}
	state.Actors[slinger].At = Point{X: 11, Y: 3}
	drake := slices.IndexFunc(state.Actors, func(a Actor) bool { return a.Kind == "drake" })
	state.Actors[drake].At = Point{X: 11, Y: 7}
	if site, _ := CampSite(state); site != camp.Passage || site.Risk() != 2 {
		t.Fatalf("occupied passage risk = %s, %d", site, site.Risk())
	}
	state.Actors[slinger].HP, state.Actors[drake].HP = 0, 0
	if site, _ := CampSite(state); site != camp.Shelter || site.Risk() != 8 {
		t.Fatalf("cleared loading room risk = %s, %d", site, site.Risk())
	}
	actor.Casting = &Casting{}
	if site, reason := CampSite(state); site != "" || reason == "" {
		t.Fatalf("a caster kept a readied charge while camping: %s, %s", site, reason)
	}
}
