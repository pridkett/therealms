package expedition

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestMaintenanceRouteResumesAndRescuesCrew(t *testing.T) {
	start, err := New(ApproachGallery, 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	if !start.actorsDrakeConcealed() || TileAt(start, Point{11, 5}).Passable {
		t.Fatal("maintenance route starts with the drake submerged and channel closed")
	}
	for _, actor := range start.VisibleActors() {
		if actor.Kind == "drake" {
			t.Fatal("the visible actor list exposed the submerged drake")
		}
	}
	final, trace := runRescue(t, start, true)
	if final.Result.Outcome != Departed || final.Result.DrakeDefeated || !final.actorsDrakeConcealed() ||
		!final.Result.FreightReady || final.Result.CrewSaved != 2 {
		t.Fatalf("maintenance result = %+v", final.Result)
	}
	if got := final.Result.Awards; len(got) != 1 || got[0].CombatXP != 30 || got[0].MissionXP != 120 {
		t.Fatalf("maintenance experience = %+v", got)
	}
	if len(final.Result.Items) != 2 {
		t.Fatalf("maintenance loot = %+v", final.Result.Items)
	}
	assertInOrder(t, trace, "chain_wedged", "pin_freed", "crossing_opened", "escort_started", "crew_safe", "expedition_finished")
	if !TileAt(final, Point{11, 5}).Passable || TileAt(final, Point{9, 5}).Passable {
		t.Fatal("the winch must expose only the specified crossing")
	}
	if _, _, err := Apply(final, Command{Kind: OpenLocker}); !errors.Is(err, ErrIllegal) {
		t.Fatalf("a settled site accepted a second claim: %v", err)
	}
}

func TestLoadingRouteDefeatsEnemiesAndSplitsAwards(t *testing.T) {
	start, err := New(ApproachLoading, 4, 26)
	if err != nil {
		t.Fatal(err)
	}
	final, trace := runRescue(t, start, false)
	if final.Result.Outcome != Departed || !final.Result.DrakeDefeated ||
		final.Result.CrewSaved != 2 || !final.Result.FreightReady {
		t.Fatalf("combat result = %+v", final.Result)
	}
	assertInOrder(t, trace, "enemy_defeated", "crossing_opened", "crew_safe", "expedition_finished")
	combat, mission := 0, 0
	for _, award := range final.Result.Awards {
		combat += award.CombatXP
		mission += award.MissionXP
	}
	if combat != 150 || mission != 120 {
		t.Fatalf("combat result awards %d combat and %d mission XP: %+v", combat, mission, final.Result)
	}
	if items := final.Result.Items; len(items) != 2 || items[1].Holder != final.SlingHolder {
		t.Fatalf("combat property = %+v", items)
	}
}

func TestSecondSlingerAwardsExperienceAndPreservesTheOriginalSling(t *testing.T) {
	heroes := []Actor{
		{ID: "fighter", Team: Party, HP: 12},
		{ID: "thief", Team: Party, HP: 8},
		{ID: "cleric", Team: Party, HP: 10},
		{ID: "wizard", Team: Party, HP: 7},
		{ID: "ranger", Team: Party, HP: 9},
	}
	for _, approach := range []Approach{ApproachLoading, ApproachGallery} {
		t.Run(string(approach), func(t *testing.T) {
			state, err := newEncounter(approach, heroes, 23)
			if err != nil {
				t.Fatal(err)
			}
			b := battle{state: state}
			first, second := b.actor("reed-slinger"), b.actor("reed-slinger-2")
			if first == nil || second == nil || first.Appearance == second.Appearance || !TileAt(state, second.At).Passable {
				t.Fatalf("invalid slinger setup: first=%+v second=%+v", first, second)
			}
			b.damage("fighter", first, first.HP, "First slinger defeated.")
			b.damage("thief", second, second.HP, "Second slinger defeated.")
			if b.state.CombatXP != 60 || b.state.SlingHolder != "fighter" {
				t.Fatalf("after defeating both slingers: XP=%d, sling holder=%q", b.state.CombatXP, b.state.SlingHolder)
			}
		})
	}
}

func TestGuardSpendsOnlyOnHostileEntriesAndStopsAnIncapacitatedMover(t *testing.T) {
	fighter := Actor{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, At: Point{5, 8}, GuardAP: 6}
	ally := Actor{ID: "ally", Name: "Ilen", Kind: "thief", Team: Party, HP: 8, AP: 8, At: Point{3, 8}}
	first := Actor{ID: "first", Name: "First foe", Team: Foes, HP: 16, Defense: 1, AP: 8, At: Point{3, 9}}
	second := Actor{ID: "second", Name: "Second foe", Team: Foes, HP: 1, Defense: 1, AP: 8, At: Point{6, 10}}
	third := Actor{ID: "third", Name: "Third foe", Team: Foes, HP: 16, Defense: 1, AP: 8, At: Point{7, 8}}
	b := battle{state: State{Actors: []Actor{fighter, ally, first, second, third}, Initiative: []string{fighter.ID}, Seed: 22}}

	b.moveAlong(b.actor(ally.ID), MovePreview{Steps: []Point{{4, 8}}})
	if b.actor(fighter.ID).GuardAP != 6 {
		t.Fatal("an ally spent Guard AP")
	}
	b.moveAlong(b.actor(first.ID), MovePreview{Steps: []Point{{4, 9}, {5, 9}}})
	if got := b.actor(first.ID); got.At != (Point{5, 9}) || got.HP <= 0 || got.HP >= first.HP || got.AP != 6 {
		t.Fatalf("wounded mover should continue: %+v", got)
	}
	b.moveAlong(b.actor(second.ID), MovePreview{Steps: []Point{{6, 9}, {6, 8}}})
	if got := b.actor(second.ID); got.At != (Point{6, 9}) || got.HP > 0 || got.GuardAP != 0 {
		t.Fatalf("incapacitated mover must stop on the triggering square: %+v", got)
	}
	b.moveAlong(b.actor(third.ID), MovePreview{Steps: []Point{{6, 8}}})
	if got := b.actor(third.ID); got.HP != third.HP || b.actor(fighter.ID).GuardAP != 0 {
		t.Fatalf("third mover should face no Guard strike: %+v", got)
	}
}

func TestGuardReservesRemainingAPUntilNextActivation(t *testing.T) {
	fighter := Actor{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, MaxAP: 8, AP: 6, At: Point{5, 8}}
	thief := Actor{ID: "thief", Name: "Ilen", Kind: "thief", Team: Party, HP: 8, MaxAP: 8, At: Point{3, 8}}
	s := State{Actors: []Actor{fighter, thief}, Initiative: []string{fighter.ID, thief.ID}, Active: fighter.ID, Round: 1}
	next, events, err := Apply(s, Command{Kind: Guard})
	if err != nil || next.Active != thief.ID || next.Actors[0].GuardAP != fighter.AP || next.Actors[0].AP != 0 {
		t.Fatalf("guard activation = %+v, %v", next, err)
	}
	assertInOrder(t, events, "guard")
	next, _, err = Apply(next, Command{Kind: EndTurn})
	if err != nil || next.Active != fighter.ID || next.Actors[0].GuardAP != 0 || next.Actors[0].AP != fighter.MaxAP {
		t.Fatalf("guard expiration = %+v, %v", next, err)
	}
}

func TestDrakeTelegraphsShoveAndBollardStopsIt(t *testing.T) {
	fighter := Actor{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, At: Point{7, 7}}
	drake := Actor{ID: "mooring-drake", Name: "Mooring drake", Kind: "drake", Team: Foes, HP: 18, AP: 6, At: Point{8, 7}}
	b := battle{state: State{Actors: []Actor{fighter, drake}, DrakeCanShove: true}}
	b.enemyTurn(b.actor(drake.ID))
	if got := b.actor(fighter.ID); got.HP != fighter.HP || got.At != fighter.At {
		t.Fatal("windup applied an attack before release")
	}
	if b.state.Threat == nil || b.state.Threat.At != fighter.At || b.actor(drake.ID).AP != 2 {
		t.Fatalf("shove telegraph = %+v", b.state.Threat)
	}
	b.resolveShove(b.actor(drake.ID))
	if b.state.Threat != nil || b.actor(fighter.ID).At != fighter.At {
		t.Fatal("the bollard should keep the party member in place")
	}
	assertInOrder(t, b.events, "shove_windup", "shove_blocked")
}

func TestUnwedgedChainSurfacesDrakeWithoutOverlappingAnEngineer(t *testing.T) {
	drake := Actor{ID: "mooring-drake", Name: "Mooring drake", Kind: "drake", Team: Foes, HP: 18, At: Point{8, 7}, Concealed: true}
	engineer := Actor{ID: "engineer-1", Name: "Rilla", Kind: "engineer", Team: Crew, HP: 6, At: drake.At, Crew: Escorting}
	fighter := Actor{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, AP: 3, At: Point{11, 3}}
	next, events, err := Apply(State{Actors: []Actor{fighter, drake, engineer}, Active: fighter.ID, PinFreed: true}, Command{Kind: TurnWinch})
	if err != nil || !next.CrossingOpen || next.Actors[1].Concealed || next.Actors[1].At == next.Actors[2].At ||
		!TileAt(next, next.Actors[1].At).Passable {
		t.Fatalf("drake surfaced into an illegal square: %+v, %v", next, err)
	}
	assertInOrder(t, events, "crossing_opened", "drake_surfaces")
}

func TestRetreatCarriesCasualtiesAndTemplesExcludeGone(t *testing.T) {
	fighter := Actor{ID: "fighter", Name: "Ida", Team: Party, HP: 5, AP: 1, At: Point{2, 7}}
	wizard := Actor{ID: "wizard", Name: "Tovin", Team: Party, HP: 0, At: Point{3, 7}}
	cleric := Actor{ID: "cleric", Name: "Mara", Team: Party, HP: -10, At: Point{3, 8}}
	gone := Actor{ID: "gone", Team: Party, HP: -10, Destroyed: true}
	s := State{Actors: []Actor{fighter, wizard, cleric, gone}, Active: fighter.ID}
	next, _, err := Apply(s, Command{Kind: Retreat})
	if err != nil || next.Result == nil || next.Result.Outcome != Withdrew ||
		!next.Actors[1].Escaped || !next.Actors[2].Escaped || next.Actors[3].Escaped ||
		next.Actors[1].Condition() != Unconscious || next.Actors[2].Condition() != Dead {
		t.Fatalf("retreat = %+v, %v", next, err)
	}
	wipe := battle{state: State{Actors: []Actor{cleric, gone}, Seed: 1}}
	wipe.advance()
	if got := wipe.state.Result; got.Outcome != Defeated || got.Reprieved != cleric.ID {
		t.Fatalf("wipe = %+v", got)
	}
	save := roundTrip(t, wipe.state)
	if got := save.Result.Reprieved; got != cleric.ID {
		t.Fatalf("saved reprieve = %q", got)
	}
	noSurvivor := battle{state: State{Actors: []Actor{gone}}}
	noSurvivor.advance()
	if noSurvivor.state.Result.Reprieved != "" {
		t.Fatal("a permanently lost adventurer was restored")
	}
}

func runRescue(t *testing.T, s State, maintenance bool) (State, []Event) {
	t.Helper()
	var trace []Event
	saved := false
	for turn := 0; turn < 400 && s.Result == nil; turn++ {
		command := rescueAction(s, maintenance)
		before := roundTrip(t, s)
		next, events, err := Apply(s, command)
		if err != nil {
			t.Fatalf("round %d applying %+v: %v", s.Round, command, err)
		}
		if !reflect.DeepEqual(s, before) {
			t.Fatal("applying a command mutated the committed input")
		}
		for _, event := range events {
			trace = append(trace, event)
			if event.Kind == "crossing_opened" && !saved {
				next = roundTrip(t, next)
				saved = true
			}
		}
		s = next
	}
	if s.Result == nil || s.Result.Outcome != Departed {
		t.Fatalf("rescue did not complete: round=%d active=%s result=%+v actors=%+v tail=%+v",
			s.Round, s.Active, s.Result, s.Actors, trace[max(0, len(trace)-16):])
	}
	if !saved {
		t.Fatal("run did not exercise reloading the world after the winch")
	}
	return s, trace
}

func rescueAction(s State, maintenance bool) Command {
	actor, _ := s.Actor(s.Active)
	legal := Actions(s)
	take := func(kind Action, target string) (Command, bool) {
		for _, choice := range legal {
			if choice.Kind == kind && (target == "" || choice.Target == target) {
				return choice, true
			}
		}
		return Command{}, false
	}
	end := Command{Kind: EndTurn}
	if heal, ok := take(Cure, ""); ok {
		wounded, _ := s.Actor(heal.Target)
		if wounded.Team == Party && wounded.HP <= wounded.MaxHP/2 {
			return heal
		}
	}
	engineering := func() Command {
		fix := FreePin
		target := pinCell
		if maintenance && !s.ChainWedged {
			fix = WedgeChain
		} else if s.PinFreed {
			fix, target = TurnWinch, winchCell
		}
		if command, ok := take(fix, ""); ok {
			return command
		}
		return towards(s, actor, func(at Point) bool { return touch(s, at, target) })
	}
	if maintenance && !s.CrossingOpen {
		return engineering()
	}
	if command, ok := take(Attack, ""); ok {
		return command
	}
	for _, foe := range s.Actors {
		if foe.Team == Foes && foe.Condition() == Conscious && !foe.Concealed && !foe.Escaped {
			if spell, ok := take(Bind, foe.ID); ok && foe.Kind == "drake" && !foe.Bound {
				return spell
			}
			return towards(s, actor, func(at Point) bool { return canStrike(s, at, foe, arm(actor.Kind)) })
		}
	}
	if !s.CrossingOpen {
		return engineering()
	}
	if command, ok := take(Escort, ""); ok {
		return command
	}
	for _, engineer := range s.Actors {
		if engineer.Crew == Waiting {
			return towards(s, actor, func(at Point) bool { return touch(s, at, engineer.At) })
		}
	}
	if !s.LockerOpened {
		if command, ok := take(OpenLocker, ""); ok {
			return command
		}
		return towards(s, actor, func(at Point) bool { return touch(s, at, lockerCell) })
	}
	if s.savedCrew() != 2 {
		return end
	}
	if command, ok := take(Leave, ""); ok {
		return command
	}
	return towards(s, actor, func(at Point) bool {
		return touch(s, at, loadingExits[0]) || touch(s, at, loadingExits[1]) ||
			touch(s, at, galleryExits[0]) || touch(s, at, galleryExits[1])
	})
}

func towards(s State, actor Actor, goal func(Point) bool) Command {
	fallback := Command{Kind: EndTurn}
	if actor.AP == 0 || actor.Still || goal(actor.At) {
		return fallback
	}
	paths := findPaths(s, actor.At, roomCostLimit)
	best := MovePreview{Cost: roomCostLimit + 1}
	for y := 1; y <= Height; y++ {
		for x := 1; x <= Width; x++ {
			cell := Point{x, y}
			if plan, ok := paths.to(cell); ok && plan.Cost < best.Cost && goal(cell) {
				best = plan
			}
		}
	}
	for i := len(best.Steps) - 1; i >= 0; i-- {
		cell := best.Steps[i]
		if paths.costs[cell] <= actor.AP {
			return Command{Kind: Move, At: cell}
		}
	}
	return fallback
}

func roundTrip(t *testing.T, original State) State {
	t.Helper()
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func assertInOrder(t *testing.T, trace []Event, kinds ...string) {
	t.Helper()
	needle := 0
	for _, event := range trace {
		if needle == len(kinds) {
			return
		}
		if event.Kind == kinds[needle] {
			needle++
		}
	}
	if needle != len(kinds) {
		t.Fatalf("event %q absent after %v", kinds[needle], kinds[:needle])
	}
}
