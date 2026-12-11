package expedition

import "testing"

func TestOrchardGoalsTrackTheRescue(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	state, err := NewOrchard(pack, ApproachOrchardLower, nil, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	goals := state.Goals()
	if len(goals) != 2 || goals[0].Text != "Open the spillway" || goals[1].Text != "Guide both pruners to the shelter" || goals[1].Of != 2 {
		t.Fatalf("the orchard's goals come from its pack: %+v", goals)
	}
	state.CrossingOpen = true
	for i := range state.Actors {
		if state.Actors[i].Team == Crew {
			state.Actors[i].Crew = Safe
			break
		}
	}
	goals = state.Goals()
	if !goals[0].Done || goals[1].Done || goals[1].Count != 1 {
		t.Fatalf("one pruner of two is safe: %+v", goals)
	}
	for i := range state.Actors {
		if state.Actors[i].Team == Crew {
			state.Actors[i].Crew = Safe
		}
	}
	goals = state.Goals()
	if len(goals) != 3 || !goals[1].Done || goals[2].Done || goals[2].Text != "Leave by the western orchard path" {
		t.Fatalf("with the rescue done, the way out is the last goal: %+v", goals)
	}
}
