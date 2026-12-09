package expedition

import (
	"fmt"
	"slices"
	"testing"
)

func TestLastSurvivorReprieveDistinguishesSixDeadAndSixGone(t *testing.T) {
	actors := make([]Actor, 6)
	for i := range actors {
		actors[i] = Actor{ID: fmt.Sprintf("hero-%d", i+1), Team: Party, HP: -10}
	}
	if got := (Actor{Team: Party, HP: 0}).Condition(); got != Unconscious {
		t.Fatalf("at 0 HP = %s", got)
	}
	if got := (Actor{Team: Party, HP: -10}).Condition(); got != Dead {
		t.Fatalf("at -10 HP = %s", got)
	}
	b := battle{state: State{Actors: slices.Clone(actors), Seed: 73}}
	b.advance()
	restored := roundTrip(t, b.state)
	if restored.Result == nil || restored.Result.Outcome != Defeated || restored.Result.Reprieved == "" {
		t.Fatalf("six dead need a single reprieve, got %+v", restored.Result)
	}
	var alive int
	for _, actor := range restored.Actors {
		if actor.Condition() == Conscious {
			alive++
			if actor.HP != 1 || actor.ID != restored.Result.Reprieved {
				t.Fatalf("unrecorded reprieve %+v", actor)
			}
		}
	}
	if alive != 1 {
		t.Fatalf("reconnect restored %d adventurers", alive)
	}
	for i := range actors {
		actors[i].Destroyed = true
	}
	b = battle{state: State{Actors: actors, Seed: 73}}
	b.advance()
	if b.state.Result == nil || b.state.Result.Reprieved != "" {
		t.Fatalf("all-Gone company received a reprieve: %+v", b.state.Result)
	}
}
