package expedition

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestOrchardCrossingsAndSpillwayRescue(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		name     string
		approach Approach
		relief   bool
	}{
		{"keeper", ApproachOrchardUpper, false},
		{"stair", ApproachOrchardLower, false},
		{"relief-lining", ApproachOrchardLower, true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			initial, err := NewOrchard(pack, trial.approach, nil, 0, trial.relief, false)
			if err != nil {
				t.Fatal(err)
			}
			state := initial
			order := func(kind Action, target string, at Point) []Event {
				t.Helper()
				next, events, err := Apply(state, Command{Kind: kind, Target: target, At: at})
				if err != nil {
					t.Fatalf("%s at %v: %v", kind, at, err)
				}
				state = next
				return events
			}
			if trial.approach == ApproachOrchardUpper {
				order(OfferSafePassage, "orchard-keeper", Point{})
				if !state.Orchard.UpperOpen || initial.Orchard.UpperOpen || state.PinFreed || state.CrossingOpen {
					t.Fatal("the keeper's agreement must only open the upper crossing in the resulting state")
				}
			} else {
				order(Move, "", Point{6, 7})
				order(FreePin, OrchardStair, Point{})
				if !state.PinFreed || state.Orchard.UpperOpen || state.CrossingOpen != trial.relief {
					t.Fatal("clearing rubble must only open the lower crossing")
				}
				order(EndTurn, "", Point{})
			}
			order(Move, "", Point{8, 5})
			beforeSpillway, _ := state.Actor(state.Active)
			if beforeSpillway.AP < 3 {
				order(EndTurn, "", Point{})
				beforeSpillway, _ = state.Actor(state.Active)
			}
			feature, action, event := OrchardSpillway, TurnWinch, "orchard_spillway_opened"
			if trial.relief {
				feature, action, event = OrchardInspection, TestLever, "orchard_lining_checked"
			}
			spillway := order(action, feature, Point{})
			started, _ := state.Actor(state.Active)
			if !state.CrossingOpen || state.LeverTested != trial.relief || beforeSpillway.AP-started.AP != 3 || !slices.ContainsFunc(spillway, func(e Event) bool { return e.Kind == event }) {
				t.Fatalf("spillway receipt did not reuse the winch cost with a site-specific effect: %+v", spillway)
			}
			for i, square := range []Point{{10, 3}, {10, 7}} {
				order(EndTurn, "", Point{})
				order(Move, "", square)
				order(Escort, []string{"pruner-1", "pruner-2"}[i], Point{})
			}
			for i := 0; i < 9 && state.savedCrew() < 2; i++ {
				order(EndTurn, "", Point{})
			}
			if state.savedCrew() != 2 {
				t.Fatal("both workers must find the shelter using the chosen crossing")
			}
			for _, square := range []Point{{8, 5}, {3, 5}} {
				order(Move, "", square)
				order(EndTurn, "", Point{})
			}
			order(Leave, "", Point{})
			if state.Result.Outcome != Departed || state.Result.HarvestReady == trial.relief || state.Result.FreightReady || state.Result.Awards[0].MissionXP != 120 {
				t.Fatalf("orchard settlement = %+v", state.Result)
			}
			stored, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			var loaded State
			if err := json.Unmarshal(stored, &loaded); err != nil || loaded.Orchard.Pack.Manifest.Version != pack.Manifest.Version {
				t.Fatalf("saved orchard lost its pinned pack: %v", err)
			}
		})
	}
}

func TestOrchardBoarBecomesVisibleAtTheStair(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	state, err := NewOrchard(pack, ApproachOrchardLower, nil, 2, false, false)
	if err != nil {
		t.Fatal(err)
	}
	visible := func(s State) bool {
		return slices.ContainsFunc(s.VisibleActors(), func(actor Actor) bool { return actor.ID == "reed-boar" })
	}
	if visible(state) || slices.Contains(state.VisibleInitiative(), "reed-boar") {
		t.Fatal("the unopened stair disclosed the boar")
	}
	for _, command := range []Command{
		{Kind: Move, At: Point{6, 7}}, {Kind: FreePin, Target: OrchardStair}, {Kind: Move, At: Point{8, 7}},
	} {
		var events []Event
		state, events, err = Apply(state, command)
		if err != nil {
			t.Fatal(err)
		}
		atBoar := command.At == (Point{8, 7})
		if visible(state) != atBoar || slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "orchard_boar_seen" }) != atBoar {
			t.Fatalf("boar visibility after %+v: %v, %+v", command, visible(state), events)
		}
	}
}

func TestOrchardQuestionsRequireParley(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewOrchard(pack, ApproachOrchardUpper, nil, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	ask := Command{Kind: AskCrew, Target: "orchard-keeper"}
	next, events, err := Apply(s, ask)
	if err != nil || len(events) != 1 || s.Orchard.AskedCrew || !next.Orchard.AskedCrew || next.ParleyClosed || next.Orchard.UpperOpen {
		t.Fatal(events, err)
	}
	if _, _, err := Apply(next, ask); err == nil {
		t.Fatal("duplicate question")
	}
	if _, _, err := Apply(next, Command{Kind: OfferSafePassage, Target: ask.Target}); err != nil {
		t.Fatal(err)
	}
	s.ParleyClosed = true
	if _, _, err := Apply(s, ask); err == nil {
		t.Fatal("closed parley")
	}
	s.ParleyClosed = false
	for i := range s.Actors {
		if s.Actors[i].ID == ask.Target {
			s.Actors[i].At = Point{X: 11, Y: 5}
		}
	}
	if _, _, err := Apply(s, ask); err == nil {
		t.Fatal("out of reach")
	}
}
