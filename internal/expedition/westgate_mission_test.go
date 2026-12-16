package expedition

import (
	"errors"
	"testing"
)

func TestReliefCrewNeedsTheInspectionLever(t *testing.T) {
	state, err := New(ApproachGallery, 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	state.AssignWestgateRelief()
	state.CrossingOpen, state.PinFreed = true, true
	for i := range state.Actors {
		actor := &state.Actors[i]
		if actor.Team == Crew {
			if actor.Name != "Tess" && actor.Name != "Oren" {
				t.Fatalf("relief crew reused an original engineer: %s", actor.Name)
			}
			actor.Crew, actor.Escaped = Safe, true
		}
		if actor.ID == state.Active {
			actor.At = Point{X: 11, Y: 2}
		}
	}
	checkExit := func(s State, want Action) {
		t.Helper()
		var exits []Action
		for _, c := range Actions(s) {
			if c.Kind == Leave || c.Kind == Retreat {
				exits = append(exits, c.Kind)
			}
		}
		if len(exits) != 1 || exits[0] != want {
			t.Fatalf("exit choices %v, want only %s", exits, want)
		}
	}
	checkExit(state, Retreat)
	if _, _, err := Apply(state, Command{Kind: Leave}); !errors.Is(err, ErrIllegal) {
		t.Fatalf("a crew with an untested gate completed the mission: %v", err)
	}
	atWinch, _, err := Apply(state, Command{Kind: Move, At: Point{X: 11, Y: 3}})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := atWinch.Actor(atWinch.Active)
	inspected, events, err := Apply(atWinch, Command{Kind: TestLever, Target: WinchID})
	after, _ := inspected.Actor(inspected.Active)
	if err != nil || !inspected.LeverTested || !inspected.CrossingOpen || before.AP-after.AP != 3 {
		t.Fatalf("inspection did not cost 3 AP or preserve the crossing: %+v, %v", events, err)
	}
	if _, _, err := Apply(inspected, Command{Kind: TestLever, Target: WinchID}); !errors.Is(err, ErrIllegal) {
		t.Fatalf("the lever awarded a second inspection: %v", err)
	}
	atStair, _, err := Apply(inspected, Command{Kind: Move, At: Point{X: 11, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	checkExit(atStair, Leave)
	finished, _, err := Apply(atStair, Command{Kind: Leave})
	if err != nil || finished.Result == nil || finished.Result.Outcome != Departed ||
		len(finished.Result.Awards) != 1 || finished.Result.Awards[0].MissionXP != WestgateMissionXP {
		t.Fatalf("relief crew missed its mission reward: %+v, %v", finished.Result, err)
	}
}
