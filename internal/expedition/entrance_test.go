package expedition

import (
	"fmt"
	"github.com/pridkett/therealms/internal/founder"
	"slices"
	"strings"
	"testing"
)

func TestCrowdedEntrances(t *testing.T) {
	var heroes []founder.Hero
	for i := 0; i < 6; i++ {
		id := fmt.Sprint(i)
		heroes = append(heroes, founder.Hero{ID: id, Name: id, Class: founder.Fighter, HP: 10, MaxHP: 10, Gear: founder.Kit{Weapon: founder.Weapon{Range: 1, AP: 3, DamageSides: 6}}})
	}
	check := func(s State, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range s.Actors[:6] {
			count := 0
			for _, d := range steps {
				if stepCost(s, a.At, add(a.At, d)) > 0 {
					count++
				}
			}
			if count < 2 {
				t.Errorf("%s %s: %s at %v has %d immediate moves", s.SiteID(), s.Approach, a.ID, a.At, count)
			}
		}
	}
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []Approach{ApproachOrchardUpper, ApproachOrchardLower} {
		check(NewOrchard(pack, a, heroes, 1, false, false))
	}
	for _, site := range []string{LibrarySite, TannerySite, FerrySite, CastleSite} {
		for _, a := range []Approach{SignatureNorth, SignatureSouth} {
			check(NewSignature(site, a, heroes, 0, 15))
		}
	}
}

func TestRefusedOrchardParleyCostsNoAP(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewOrchard(pack, ApproachOrchardUpper, nil, 1, false, false)
	if err != nil {
		t.Fatal(err)
	}
	s.Orchard.KeeperInfluence = -20
	if !slices.Contains(s.VisibleInitiative(), "pruner-1") {
		t.Fatal("missing crew")
	}
	for _, a := range Actions(s) {
		if a.Kind != OfferSafePassage {
			continue
		}
		if a.Range != 4 || a.Cost == nil || *a.Cost != 0 || !strings.Contains(a.Effect, "13") {
			t.Fatal(a)
		}
		next, events, err := Apply(s, a)
		if err != nil || !next.ParleyClosed || next.Active != s.Active || next.Actors[0].AP != s.Actors[0].AP || len(events) == 0 || events[0].Kind != "parley_refused" || !strings.Contains(events[0].Text, "d20") {
			t.Fatalf("%+v, %v", events, err)
		}
		return
	}
	t.Fatal("missing parley")
}
