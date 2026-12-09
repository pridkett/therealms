package expedition

import (
	"reflect"
	"slices"
	"testing"
)

func trapTrial(found bool, seed uint64) State {
	state, err := Explore(ApproachLoading, 4, seed)
	if err != nil {
		panic(err)
	}
	for i := range state.Actors {
		actor := &state.Actors[i]
		switch {
		case actor.ID == state.Active:
			actor.At = Point{X: 3, Y: 9}
		case actor.Team == Party:
			actor.At = Point{X: i, Y: 8}
			actor.Perception = 1
		case actor.Team == Foes:
			actor.Concealed = true
		}
	}
	state.Inspection.Open, state.Inspection.Trap.Found, state.Seed = true, found, seed
	return state
}

func TestSearchCostsDoubleAndDiscoveryIsSeparate(t *testing.T) {
	// Seed 0 gives a 16 on the first check, allowing the fighter to see the
	// aperture on the search step before anyone reaches for the latch.
	state := trapTrial(false, 0)
	lead, _ := state.Actor(state.Active)
	if lead.Kind == "thief" {
		t.Fatalf("fixture needs an ordinary non-thief scout, got %s", lead.Kind)
	}
	next, toggled, err := Apply(state, Command{Kind: SearchMode})
	if err != nil || !next.Exploration.Searching || next.Seed != state.Seed ||
		next.Exploration.Elapsed != state.Exploration.Elapsed || len(toggled) != 1 || next.Inspection.Trap.Found {
		t.Fatalf("toggle spent time, rolled, or disclosed a trap: %+v, %v", toggled, err)
	}
	door := Point{X: 3, Y: 10}
	quote, err := PreviewMove(next, door)
	if err != nil || quote.Cost != 2 {
		t.Fatalf("search movement quote = %+v, %v", quote, err)
	}
	discovered, events, err := Apply(next, Command{Kind: Move, At: door})
	if err != nil || !discovered.Inspection.Trap.Found || discovered.Exploration.Elapsed != next.Exploration.Elapsed+2 ||
		discovered.Inspection.Trap.Physical.Condition != TrapArmed {
		t.Fatalf("search did not disclose an armed trap after the paid step: %+v, %v", events, err)
	}
	if !slices.ContainsFunc(events, func(e Event) bool {
		return e.Kind == "trap_discovered" && e.Actor == lead.ID && e.Check != nil && e.Check.Difficulty == 14
	}) {
		t.Fatalf("non-thief discovery did not report its check: %+v", events)
	}
	trap := discovered.ObservedTile(inspectionRack)
	if trap.Trap != TrapArmed || trap.TrapDifficulty != 14 {
		t.Fatalf("visible physical condition = %+v", trap)
	}
	if _, _, err := Apply(next, Command{Kind: DisarmTrap, Actor: lead.ID, Target: InspectionRackID}); err == nil {
		t.Fatal("disarming an undiscovered aperture was allowed")
	}
}

func TestTrapDisarmOutcomesAndNaturalOneOrder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		seed      uint64
		bonus     int
		event     string
		condition TrapCondition
		dc        int
		damageMin int
		damageMax int
	}{
		{"success", 9, 5, "trap_disarmed", TrapDisarmed, 14, 0, 0},
		{"one short", 7, 5, "trap_narrow_miss", TrapArmed, 15, 0, 0},
		{"ordinary trigger", 20, 5, "trap_triggered", TrapSprung, 14, 1, 4},
		{"critical trigger", 29, 5, "trap_critical", TrapSprung, 14, 6, 12},
		{"successful natural one", 29, 13, "trap_disarmed", TrapDisarmed, 14, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := trapTrial(true, tc.seed)
			for i := range s.Actors {
				if s.Actors[i].ID == s.Active {
					s.Actors[i].At = inspectionDoor
				}
			}
			thief := &s.Actors[slices.IndexFunc(s.Actors, func(a Actor) bool { return a.Kind == "thief" })]
			thief.Founder = &FounderLoadout{TrapSkill: tc.bonus}
			thief.HP, thief.MaxHP = 20, 20
			next, events, err := Apply(s, Command{Kind: DisarmTrap, Actor: thief.ID, Target: InspectionRackID})
			updated, _ := next.Actor(thief.ID)
			physical := next.Inspection.Trap.Physical
			damage := thief.HP - updated.HP
			if err != nil || physical.Condition != tc.condition || physical.Difficulty != tc.dc || next.Exploration.Elapsed != 1 ||
				damage < tc.damageMin || damage > tc.damageMax {
				t.Fatalf("trap=%+v damage=%d, events=%+v, %v", physical, damage, events, err)
			}
			applied := events[len(events)-1]
			if applied.Kind != tc.event || applied.Actor != thief.ID || applied.Check == nil ||
				applied.Check.Difficulty != 14 || applied.Check.Bonus != tc.bonus {
				t.Fatalf("wrong resolved check: %+v", applied)
			}
			if !reflect.DeepEqual(s.Inspection.Trap.Physical, NewInspectionTrap()) {
				t.Fatal("attempt changed the input snapshot")
			}
		})
	}
}

func TestSearchTimeLetsTheGalleryPatrolReachContact(t *testing.T) {
	usual, err := Explore(ApproachGallery, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	usual.Exploration.Elapsed = 1
	searching := usual
	active := *usual.Exploration
	active.Searching = true
	searching.Exploration = &active
	path := Command{Kind: Move, At: Point{X: 11, Y: 2}}
	walking, _, err := Apply(usual, path)
	if err != nil || walking.Exploration == nil || walking.Exploration.Elapsed != 2 {
		t.Fatalf("normal pace reached contact early: %v", err)
	}
	contact, events, err := Apply(searching, path)
	if err != nil || contact.Exploration != nil || !slices.ContainsFunc(events, func(event Event) bool {
		return event.Kind == "first_contact" && event.Target == "reed-slinger" && event.At == (Point{X: 8, Y: 3})
	}) {
		t.Fatalf("search time did not let the sentry close the distance: %+v, %v", events, err)
	}
}

func TestTrapSearchDoesNotRerollAnAlreadyTriedMethod(t *testing.T) {
	s := trapTrial(false, 29)
	for i := range s.Actors {
		if s.Actors[i].Team == Party && s.Actors[i].ID != s.Active {
			s.Actors[i].Escaped = true
		}
	}
	step := Command{Kind: Move, At: inspectionDoor}
	miss, _, err := Apply(s, step)
	if err != nil || miss.Inspection.Trap.Found || miss.Seed == s.Seed {
		t.Fatalf("first passive attempt did not fail as planned: %v", err)
	}
	back, _, err := Apply(miss, Command{Kind: Move, At: Point{X: 3, Y: 9}})
	if err != nil {
		t.Fatal(err)
	}
	toggle, _, err := Apply(back, Command{Kind: SearchMode})
	if err != nil || toggle.Seed != miss.Seed {
		t.Fatalf("moving across observed floor or toggling rerolled the trap: %v", err)
	}
	tried, _, err := Apply(toggle, step)
	if err != nil || tried.Seed == miss.Seed || tried.Inspection.Trap.Checked[tried.Active] != 3 {
		t.Fatalf("the separate deliberate search did not use its check: %v", err)
	}
}
