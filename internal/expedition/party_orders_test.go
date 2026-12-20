package expedition

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRoutinePartyOrders(t *testing.T) {
	s, err := New(ApproachGallery, 4, 13)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Apply(s, Command{Kind: LeaveParty}); err == nil {
		t.Fatal("left before objectives")
	}
	for i := range s.Actors {
		a := &s.Actors[i]
		if a.Team == Foes {
			a.Escaped = true
		}
		if a.Team == Crew {
			a.Escaped = true
			a.Crew = Safe
		}
	}
	s.CrossingOpen, s.PinFreed = true, true
	if !slices.ContainsFunc(Actions(s), func(c Command) bool { return c.Kind == LeaveParty }) {
		t.Fatal("party departure not offered")
	}
	manual := s
	for manual.Round == s.Round {
		manual, _, err = Apply(manual, Command{Kind: EndTurn})
		if err != nil {
			t.Fatal(err)
		}
	}
	next, _, err := Apply(s, Command{Kind: EndRound})
	if err != nil || !reflect.DeepEqual(manual, next) {
		t.Fatalf("batch diverged from ordinary orders: %v", err)
	}
	left, events, err := Apply(next, Command{Kind: LeaveParty})
	if err != nil || left.Result == nil || left.Result.Outcome != Departed || !slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "move" }) {
		t.Fatalf("party departure: %v, %v", events, err)
	}
}

func TestCostsAndSpellAllegiance(t *testing.T) {
	s, err := New(ApproachGallery, 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	a := &s.Actors[0]
	a.Cures, a.Binds = 1, 1
	s.Actors = append(s.Actors, Actor{ID: "friend", Team: Crew, At: Point{12, 3}, HP: 3, MaxHP: 5, Crew: Escorting}, Actor{ID: "enemy", Team: Foes, At: Point{11, 2}, HP: 3, MaxHP: 5})
	var cure, bind bool
	for _, order := range Actions(s) {
		if order.Cost == nil {
			t.Fatalf("missing cost: %+v", order)
		}
		switch order.Kind {
		case Cure:
			if order.Target == "enemy" {
				t.Fatal("offered curing enemy")
			}
			if order.Target == "friend" && *order.Cost == 4 {
				cure = true
			}
		case Bind:
			if order.Target == "friend" {
				t.Fatal("offered binding escort")
			}
			if order.Target == "enemy" && *order.Cost == 4 {
				bind = true
			}
		}
	}
	if !cure || !bind {
		t.Fatalf("missing usable spells: %+v", Actions(s))
	}
}

func TestBlockedEscortAndDuplicateNames(t *testing.T) {
	pack, err := BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewOrchard(pack, ApproachOrchardUpper, nil, 0, true, false)
	if err != nil {
		t.Fatal(err)
	}
	s.Actors[0].Name = "Wren"
	distinguishNames(s.Actors)
	b := battle{state: s}
	worker := b.actor("pruner-2")
	if worker == nil || worker.Name != "Wren of the Vale" {
		t.Fatal("crew kept a hero name")
	}
	worker.Crew, worker.AP = Escorting, 3
	b.guideEngineer(worker)
	if len(b.events) != 1 || b.events[0].Kind != "escort_blocked" || !strings.Contains(b.events[0].Text, worker.Name) {
		t.Fatalf("no explanation: %+v", b.events)
	}
}

func TestEndRoundStopsAtDelayedCaster(t *testing.T) {
	s := patrolTestState()
	s.Actors[0].Kind = "wizard"
	s.Actors[0].Spells = []SpellUse{{Spell: Fireball, Remaining: 1}}
	s.Actors = append(s.Actors, Actor{ID: "guard", At: Point{5, 8}, Kind: "fighter", Team: Foes, HP: 10, MaxHP: 10})
	waiting, _ := playInitiativeAction(t, s, Command{Kind: Delay})
	resumed, _ := playInitiativeAction(t, roundTrip(t, waiting), Command{Kind: EndRound})
	if resumed.Active != "leader" || resumed.Actors[0].AP != 8 || resumed.Round != s.Round {
		t.Fatal("the resumed turn was spent")
	}
	for kind, reach := range map[Action]int{Attack: 6, StartSpell: 8} {
		if !slices.ContainsFunc(Actions(resumed), func(c Command) bool { return c.Kind == kind && c.Range == reach }) {
			t.Fatalf("missing %s at range %d", kind, reach)
		}
	}
	if _, _, err := Apply(resumed, Command{Kind: EndRound}); err == nil {
		t.Fatal("end_round consumed resumed turn")
	}
}
