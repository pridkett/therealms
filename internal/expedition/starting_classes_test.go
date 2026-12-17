package expedition

import (
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestBardSpendsOneCharmAndUsesInfluenceInParley(t *testing.T) {
	state := startingClassTrial(t, founder.Bard)
	for seed := uint64(0); ; seed++ {
		dice := battle{state: State{Seed: seed}}
		roll := dice.roll(20)
		if roll == 10 || roll == 11 {
			state.Seed = seed
			break
		}
	}
	charm := Command{Kind: CastControl, Actor: "starter", Target: "slinger", Spell: CharmPerson}
	if !slices.ContainsFunc(Actions(state), func(a Command) bool {
		return a.Kind == CastControl && a.Actor == "starter" && a.Target == "slinger" && a.Spell == CharmPerson && a.At == (Point{11, 8}) && a.Cost != nil && *a.Cost == 4
	}) {
		t.Fatal("the ordinary action list did not expose the bard's Charm Person")
	}
	next, events := spellOrder(t, state, charm)
	assertInOrder(t, events, "control_applied")
	if bard, foe := spellActor(t, next, "starter"), spellActor(t, next, "slinger"); remaining(bard, CharmPerson) != 0 || bard.AP != 4 ||
		foe.Control == nil || foe.Control.Spell != CharmPerson || foe.Control.TurnsLeft != 3 {
		t.Fatalf("bard's prepared action = %+v", events)
	}
	state.Approach, state.Actors[2].Kind = ApproachToll, "collector"
	_, events = spellOrder(t, state, Command{Kind: Intimidate, Target: "slinger"})
	assertInOrder(t, events, "parley_agreed")
}

func TestMonkUnarmedStrikeLeavesSixAP(t *testing.T) {
	state := startingClassTrial(t, founder.Monk)
	state.Actors[1].At = Point{8, 8}
	state.Actors[2].At = Point{7, 7}
	next, events := spellOrder(t, state, Command{Kind: Attack, Target: "slinger"})
	monk := spellActor(t, next, "starter")
	if len(events) == 0 || monk.AP != 6 || monk.Defense != 15 || monk.Founder.Weapon.ID != "unarmed" {
		t.Fatalf("unarmed turn = %+v / %+v", monk, events)
	}
}

func TestDruidThornAndEntangleUseDistinctCommitments(t *testing.T) {
	state := startingClassTrial(t, founder.Druid)
	state, _ = spellOrder(t, state, Command{Kind: Attack, Target: "slinger"})
	druid := spellActor(t, state, "starter")
	if druid.Founder.Weapon.ID != string(founder.Thorn) || druid.AP != 5 || remaining(druid, Entangle) != 1 || druid.Cures != 1 {
		t.Fatalf("repeatable Thorn changed prepared uses: %+v", druid)
	}
	state, started := spellOrder(t, state, Command{Kind: StartSpell, Spell: Entangle})
	assertInOrder(t, started, "spell_started")
	state, ready := spellOrder(t, roundTrip(t, state), Command{Kind: EndTurn})
	assertInOrder(t, ready, "spell_ready")
	aim := Point{10, 8}
	preview, err := PreviewSpell(state, aim)
	if err != nil || !slices.Equal(preview.Actors, []string{"guard", "slinger"}) {
		t.Fatalf("Entangle preview = %+v, %v", preview, err)
	}
	for seed := uint64(0); ; seed++ {
		dice := battle{state: State{Seed: seed}}
		if dice.roll(20)+bindingSave(spellActor(t, state, "guard")) < 12 && dice.roll(20)+bindingSave(spellActor(t, state, "slinger")) < 12 {
			state.Seed = seed
			break
		}
	}
	next, released := spellOrder(t, state, Command{Kind: ReleaseSpell, Spell: Entangle, At: aim})
	assertInOrder(t, released, "spell_released", "entangled", "entangled")
	for _, id := range []string{"guard", "slinger"} {
		if actor := spellActor(t, next, id); !actor.Bound || actor.HP != spellActor(t, state, id).HP {
			t.Fatalf("roots did not immobilize %s without damage: %+v", id, actor)
		}
	}
	if druid := spellActor(t, next, "starter"); druid.Casting != nil || remaining(druid, Entangle) != 0 || druid.Cures != 1 {
		t.Fatalf("committed preparation = %+v", druid)
	}
	next, _ = spellOrder(t, next, Command{Kind: EndTurn})
	if guard := spellActor(t, next, "guard"); !guard.Still || guard.Bound || slices.ContainsFunc(Actions(next), func(c Command) bool { return c.Kind == Move }) {
		t.Fatalf("the ally could still move while rooted: %+v", guard)
	}
}

func startingClassTrial(t *testing.T, class founder.Class) State {
	t.Helper()
	hero, err := founder.NewRecruit(class, "starter", "Novice", "Westgate", 1)
	if err != nil {
		t.Fatal(err)
	}
	actors, err := companyActors([]founder.Hero{hero})
	if err != nil {
		t.Fatal(err)
	}
	state := spellTrial()
	actor := actors[0]
	actor.At, actor.AP = state.Actors[0].At, actor.MaxAP
	state.Actors[0], state.Active, state.Initiative[0] = actor, actor.ID, actor.ID
	return state
}
