package expedition

import (
	"errors"
	"slices"
	"testing"
)

func TestNegotiatedExitSettlesAnAvoidanceAwardOnce(t *testing.T) {
	scene, err := New(ApproachToll, 1, 42)
	if err != nil {
		t.Fatal(err)
	}
	action, ok := findParleyAction(scene, OfferSafePassage)
	if !ok {
		t.Fatal("the collector did not offer contextual safe passage")
	}
	for _, fallback := range []Action{Bluff, Intimidate} {
		if _, ok := findParleyAction(scene, fallback); !ok {
			t.Fatalf("the generic %s approach is unavailable", fallback)
		}
	}
	out, events, err := Apply(scene, action)
	if err != nil || out.Result == nil || out.Result.Outcome != Departed ||
		out.Result.CrewSaved != 2 || !out.Result.FreightReady ||
		len(out.Result.Awards) != 1 || out.Result.Awards[0].CombatXP != 15 || out.Result.Awards[0].MissionXP != 120 {
		t.Fatalf("parley did not earn its single half-combat award: %+v, %v", out.Result, err)
	}
	if !slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "parley_agreed" }) {
		t.Fatal("the agreement has no visible consequence")
	}
	if _, _, err := Apply(roundTrip(t, out), action); !errors.Is(err, ErrIllegal) {
		t.Fatalf("a concluded parley was submitted again: %v", err)
	}
	scene.AssignWestgateRelief()
	relief, _, err := Apply(scene, action)
	if err != nil || relief.Result != nil || relief.westgateRescueComplete() || !relief.CrossingOpen || relief.savedCrew() != 2 || relief.Active == "" {
		t.Fatalf("the relief crew needs a living party to test the lever after parley: %+v, %v", relief, err)
	}

	ordinary, err := New(ApproachLoading, 4, 26)
	if err != nil {
		t.Fatal(err)
	}
	if _, allowed := findParleyAction(ordinary, OfferSafePassage); allowed {
		t.Fatal("an ordinary drake encounter allowed a scripted negotiation")
	}
}

func findParleyAction(scene State, kind Action) (Command, bool) {
	for _, order := range Actions(scene) {
		if order.Kind == kind {
			return order, true
		}
	}
	return Command{}, false
}

func TestCreaturesUseCoverPursuitAndMorale(t *testing.T) {
	hero := Actor{ID: "fighter", Team: Party, At: Point{8, 3}, HP: 14, Defense: 14}
	slinger := Actor{ID: "reed-slinger", Kind: "slinger", Team: Foes, At: Point{5, 3}, HP: 5, AP: 6}
	b := battle{state: State{Actors: []Actor{slinger, hero}, Seed: 27}}
	b.enemyTurn(b.actor(slinger.ID))
	after := b.actor(slinger.ID)
	if _, behindCover := sightline(b.state, hero.At, after.At); after.At == slinger.At || !behindCover {
		t.Fatalf("slinger ignored available cover: %+v", after.At)
	}

	hero.At = Point{8, 8}
	runner := Actor{ID: "silt-runner", Kind: "runner", Team: Foes, At: Point{4, 8}, HP: 5, AP: 6}
	b = battle{state: State{Actors: []Actor{runner, hero}, Seed: 27}}
	b.enemyTurn(b.actor(runner.ID))
	if at := b.actor(runner.ID).At; distance(at, hero.At) >= distance(runner.At, hero.At) {
		t.Fatalf("pack hunter did not pursue the visible target: %+v", at)
	}

	slinger.At, slinger.HP = Point{11, 2}, 2
	drake := Actor{ID: "mooring-drake", Kind: "drake", Team: Foes, HP: 0}
	b = battle{state: State{Actors: []Actor{slinger, hero, drake}, Seed: 27}}
	b.enemyTurn(b.actor(slinger.ID))
	if !b.actor(slinger.ID).Escaped || b.state.CombatXP != 0 ||
		!slices.ContainsFunc(b.events, func(e Event) bool { return e.Kind == "enemy_fled" }) {
		t.Fatal("fleeing slinger did not leave play normally")
	}
}
