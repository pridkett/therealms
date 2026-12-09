package missions

import (
	"reflect"
	"testing"
)

func TestHighlightPrefersDifferentObjectivesAndDoesNotChangeTerms(t *testing.T) {
	caseFor := func(id, verb, family string, distance int) Candidate {
		return Candidate{Distance: distance, Offer: Offer{ID: id, Title: id, Site: id, Verb: verb, Opposition: family,
			Objective: "fixed objective at " + id, Reward: "fixed reward"}}
	}
	westgate := caseFor("pump-house", "escort", "river", 1)
	orchard := caseFor("orchard", "escort", "watch", 3)
	wagon := caseFor("ford", "trace", "river", 1)
	archive := caseFor("archive", "recover", "apparitions", 2)
	fourth := caseFor("heath", "scout", "watch", 8)
	eligible := []Candidate{westgate, wagon, orchard, archive, fourth}
	recent := []History{{"escort", "pump-house", "river"}, {"recover", "archive", "apparitions"}, {"recover", "archive", "apparitions"}}
	if got, want := Highlight(eligible, nil, recent), []Offer{fourth.Offer, wagon.Offer, orchard.Offer}; !reflect.DeepEqual(got, want) {
		t.Fatalf("highlights = %+v, want %+v", got, want)
	}
	if got, want := Highlight(eligible, nil, nil), []Offer{wagon.Offer, westgate.Offer, archive.Offer}; !reflect.DeepEqual(got, want) {
		t.Fatalf("highlights without history = %+v, want %+v", got, want)
	}
	if got := Highlight(nil, []Candidate{archive, westgate}, recent); !reflect.DeepEqual(got, []Offer{westgate.Offer}) {
		t.Fatalf("fallback highlights = %+v", got)
	}
}
