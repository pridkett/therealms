package expedition

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestAlertLookoutCancelsPatrolOpeningActivation(t *testing.T) {
	for _, lookout := range []struct {
		name string
		rule func(*Actor)
	}{
		{"passive perception", func(a *Actor) { a.Perception = 13 }},
		{"guard on watch", func(a *Actor) { a.GuardAP = 3 }},
	} {
		t.Run(lookout.name, func(t *testing.T) {
			start := patrolTestState()
			lookout.rule(&start.Actors[1])
			result, events, err := CampAmbush(start, 12, "A patrol interrupts the rest.")
			if err != nil || len(events) != 2 || events[1].Kind != "ambush_detected" ||
				events[1].Actor != "lookout" || len(result.EarlyTurns) != 0 {
				t.Fatalf("alert patrol result = %+v, events = %+v, error = %v", result, events, err)
			}
			if result.Active != "leader" || result.Actors[0].AP != 8 || result.Actors[0].HP != start.Actors[0].HP ||
				!slices.Equal(result.Initiative, []string{"leader", "camp-patrol-12", "lookout"}) {
				t.Fatalf("alert changed the party's current activation: %+v", result)
			}
			next, turns := playInitiativeAction(t, result, Command{Kind: EndTurn})
			if next.Active != "lookout" || next.Round != 1 || !patrolStruck(turns) {
				t.Fatalf("patrol failed to take its ordinary turn: %+v, events %+v", next, turns)
			}
		})
	}
}

func TestMissedPatrolActsFirstThenRejoinsNormalInitiative(t *testing.T) {
	start := patrolTestState()
	start.Actors = append(start.Actors, Actor{ID: "fallen", Name: "Fallen lookout", Team: Party,
		At: Point{X: 4, Y: 7}, MaxHP: 8, HP: 0, Perception: 20, GuardAP: 6})
	result, events, err := CampAmbush(start, 12, "A patrol interrupts the rest.")
	if err != nil || len(events) < 3 || events[1].Kind != "ambush_surprise" || !patrolStruck(events[2:]) ||
		!slices.Equal(result.EarlyTurns, []string{"camp-patrol-12"}) {
		t.Fatalf("surprised combat = %+v, events = %+v, error = %v", result, events, err)
	}
	if start.Actors[0].HP != 100 || len(start.Initiative) != 2 || start.Seed != 2 {
		t.Fatalf("ambush changed its input: %+v", start)
	}
	if !slices.Equal(result.Initiative, []string{"leader", "camp-patrol-12", "lookout"}) {
		t.Fatalf("patrol displaced ordinary initiative: %+v", result.Initiative)
	}
	if result.InitiativeRolls[0] != start.InitiativeRolls[0] || result.InitiativeRolls[2] != start.InitiativeRolls[1] {
		t.Fatalf("patrol rerolled a current adventurer: %+v", result.InitiativeRolls)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	lookout, remaining := playInitiativeAction(t, restored, Command{Kind: EndTurn})
	if lookout.Active != "lookout" || lookout.Round != 1 || patrolStruck(remaining) {
		t.Fatalf("patrol took a second activation in the ambush round: %+v, events %+v", lookout, remaining)
	}
	resumed, nextRound := playInitiativeAction(t, lookout, Command{Kind: EndTurn})
	if resumed.Round != 2 || resumed.Active != "leader" || len(resumed.EarlyTurns) != 0 || patrolStruck(nextRound) {
		t.Fatalf("normal round did not resume with the leader: %+v, events %+v", resumed, nextRound)
	}
	next, turns := playInitiativeAction(t, resumed, Command{Kind: EndTurn})
	if next.Active != "lookout" || !patrolStruck(turns) {
		t.Fatalf("patrol did not return to its own initiative: %+v, events %+v", next, turns)
	}
}

func TestLegacyInitiativeAcceptsPatrolWithoutRerollingExistingOrder(t *testing.T) {
	start := patrolTestState()
	start.InitiativeRolls = nil
	result, _, err := CampAmbush(start, 12, "A patrol interrupts the rest.")
	if err != nil {
		t.Fatal(err)
	}
	if result.Initiative[result.Turn] != start.Active || len(result.InitiativeRolls) != 3 {
		t.Fatalf("legacy initiative lost the active adventurer: %+v", result)
	}
	remaining := slices.DeleteFunc(slices.Clone(result.Initiative), func(id string) bool { return id == "camp-patrol-12" })
	if !slices.Equal(remaining, start.Initiative) {
		t.Fatalf("legacy adventurers changed order: %v, want %v", remaining, start.Initiative)
	}
}

func TestInitiativeTiesUseDexterityThenStoredTieRoll(t *testing.T) {
	rolls := []InitiativeRoll{
		{Actor: "weak-tie", Total: 15, Dexterity: 2, Tie: 3},
		{Actor: "low-dex", Total: 15, Dexterity: 1, Tie: 20},
		{Actor: "strong-tie", Total: 15, Dexterity: 2, Tie: 14},
		{Actor: "best-roll", Total: 16, Dexterity: -1, Tie: 1},
		{Actor: "same-tie", Total: 15, Dexterity: 2, Tie: 14},
	}
	slices.SortStableFunc(rolls, compareInitiative)
	var ids []string
	for _, roll := range rolls {
		ids = append(ids, roll.Actor)
	}
	if !slices.Equal(ids, []string{"best-roll", "strong-tie", "same-tie", "weak-tie", "low-dex"}) {
		t.Fatalf("initiative tie order = %v", ids)
	}
}

func TestFounderMarchingRanksDeployForBothApproaches(t *testing.T) {
	heroes := make([]founder.Hero, 0, 6)
	for _, id := range []string{"first", "second", "third", "fourth", "fifth", "sixth"} {
		heroes = append(heroes, founder.Hero{ID: id, Name: id, Class: founder.Thief,
			Level: 1, HP: 35, MaxHP: 35, Skills: []founder.Skill{founder.Perception},
			Scores: founder.Scores{Strength: 8, Dexterity: 16, Constitution: 12, Intelligence: 12, Wisdom: 14, Charisma: 10},
			Gear:   founder.Kits(founder.Thief)[0]})
	}
	for _, fixture := range []struct {
		entrance Approach
		ranks    []Point
	}{
		{ApproachLoading, []Point{{3, 7}, {3, 8}, {2, 7}, {2, 8}, {3, 9}, {2, 9}}},
		{ApproachGallery, []Point{{11, 3}, {12, 3}, {11, 2}, {12, 2}, {13, 2}, {14, 2}}},
	} {
		state, err := NewWithCompany(fixture.entrance, heroes, 4)
		if err != nil {
			t.Fatal(err)
		}
		for i, hero := range heroes {
			got := state.Actors[i]
			if got.ID != hero.ID || got.At != fixture.ranks[i] || got.Perception != 14 ||
				!TileAt(state, got.At).Passable {
				t.Errorf("%s rank %d = %+v, expected %s at %v", fixture.entrance, i+1, got, hero.ID, fixture.ranks[i])
			}
		}
		if len(state.InitiativeRolls) != len(state.Initiative) ||
			!slices.IsSortedFunc(state.InitiativeRolls, compareInitiative) || state.Initiative[state.Turn] != state.Active {
			t.Fatalf("initial initiative for %s = %+v", fixture.entrance, state)
		}
	}
}

func TestFounderThiefMovesStrikesAndMovesOnOneBudget(t *testing.T) {
	hero := founder.Hero{ID: "thief", Name: "Ilen", Class: founder.Thief, Level: 1, HP: 10, MaxHP: 10,
		Scores: founder.Scores{Strength: 8, Dexterity: 16, Constitution: 12, Intelligence: 12, Wisdom: 14, Charisma: 10},
		Gear:   founder.Kits(founder.Thief)[0]}
	actors, err := companyActors([]founder.Hero{hero})
	if err != nil {
		t.Fatal(err)
	}
	actors[0].At, actors[0].AP = Point{3, 8}, 8
	actors = append(actors, Actor{ID: "slinger", Team: Foes, Kind: "slinger", At: Point{7, 9}, HP: 30, Defense: 1})
	s := State{Actors: actors, Active: hero.ID, Initiative: []string{hero.ID, "slinger"}, Round: 1, Seed: 8}
	diagonal, err := PreviewMove(s, Point{4, 9})
	if err != nil || diagonal.Cost != 1 {
		t.Fatalf("one diagonal costs %d AP: %v", diagonal.Cost, err)
	}
	s, _ = playInitiativeAction(t, s, Command{Kind: Move, At: Point{6, 9}})
	if s.Actors[0].AP != 5 || s.Actors[0].At != (Point{6, 9}) || s.Active != hero.ID {
		t.Fatalf("after the three-square approach: %+v", s)
	}
	s, struck := playInitiativeAction(t, s, Command{Kind: Attack, Target: "slinger"})
	if s.Actors[0].AP != 2 || s.Actors[1].HP >= 30 || len(struck) != 1 || struck[0].Kind != "hit" {
		t.Fatalf("after the three-AP strike: %+v, events %+v", s, struck)
	}
	s, _ = playInitiativeAction(t, s, Command{Kind: Move, At: Point{4, 7}})
	if s.Actors[0].AP != 0 || s.Actors[0].At != (Point{4, 7}) || s.Active != hero.ID || s.Round != 1 {
		t.Fatalf("after the two diagonal retreat steps: %+v", s)
	}
	if result, _, err := Apply(s, Command{Kind: Move, At: Point{3, 7}}); err == nil || !reflect.DeepEqual(result, s) {
		t.Fatalf("extra movement exceeded the budget: %+v, %v", result, err)
	}
}

func patrolTestState() State {
	return State{
		Actors: []Actor{
			{ID: "leader", Name: "Leader", Team: Party, Kind: "fighter", At: Point{4, 8}, HP: 100, MaxHP: 100, Defense: 1, AP: 8, MaxAP: 8},
			{ID: "lookout", Name: "Lookout", Team: Party, Kind: "fighter", At: Point{4, 9}, HP: 100, MaxHP: 100, Defense: 1, MaxAP: 8},
		},
		Active: "leader", Initiative: []string{"leader", "lookout"}, Turn: 0, Round: 1, Seed: 2,
		InitiativeRolls: []InitiativeRoll{{Actor: "leader", Total: 25, Dexterity: 5, Tie: 10}, {Actor: "lookout", Total: 1, Tie: 2}},
	}
}

func patrolStruck(events []Event) bool {
	return slices.ContainsFunc(events, func(e Event) bool {
		return strings.HasPrefix(e.Actor, "camp-patrol-") && (e.Kind == "hit" || e.Kind == "miss")
	})
}

func playInitiativeAction(t *testing.T, state State, order Command) (State, []Event) {
	t.Helper()
	next, events, err := Apply(state, order)
	if err != nil {
		t.Fatal(err)
	}
	return next, events
}

func TestDelayedSpellWaitsForPatrolAfterOpeningActivation(t *testing.T) {
	start := patrolTestState()
	start.Actors[0].Kind, start.Actors[0].Defense = "wizard", 99
	start.Actors[0].Spells = []SpellUse{{Spell: Fireball, Remaining: 1}}
	result, _, err := CampAmbush(start, 12, "A patrol interrupts the rest.")
	if err != nil {
		t.Fatal(err)
	}
	casting, _ := playInitiativeAction(t, result, Command{Kind: StartSpell, Spell: Fireball})
	caster, _ := casting.Actor(start.Active)
	if casting.Active != "lookout" || caster.Casting == nil ||
		!slices.Equal(caster.Casting.Waiting, []string{"camp-patrol-12"}) {
		t.Fatalf("the skipped patrol slot counted as an opportunity: %+v", casting)
	}
	next, events := playInitiativeAction(t, casting, Command{Kind: EndTurn})
	if next.Round != 2 || next.Active != "lookout" || !patrolStruck(events) ||
		!slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "spell_maintained" }) ||
		slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "spell_ready" }) {
		t.Fatalf("ordinary initiative released the spell too soon: %+v, events %+v", next, events)
	}
}

func TestExistingCompanyCanUseSavedPerceptionOnItsNextAmbush(t *testing.T) {
	start := patrolTestState()
	start.Actors[1].Founder = &FounderLoadout{}
	saved := founder.Hero{ID: "lookout", Level: 1, Skills: []founder.Skill{founder.Perception},
		Scores: founder.Scores{Wisdom: 14}}
	ready := WithCompanyPerception(start, []founder.Hero{saved})
	if ready.Actors[1].Perception != 14 || start.Actors[1].Perception != 0 {
		t.Fatalf("restored perception replaced the original actor: %+v, original %+v", ready.Actors[1], start.Actors[1])
	}
	_, events, err := CampAmbush(ready, 12, "A patrol interrupts the rest.")
	if err != nil || len(events) != 2 || events[1].Kind != "ambush_detected" || events[1].Actor != saved.ID {
		t.Fatalf("saved lookout missed the patrol: %+v, %v", events, err)
	}
}

func TestDelayPreservesPartialActivationUntilEndOfRoundAfterReload(t *testing.T) {
	start := patrolTestState()
	start.Actors[0].AP = 3
	waiting, _ := playInitiativeAction(t, start, Command{Kind: Delay})
	if waiting.Active != "lookout" || waiting.Round != start.Round || !slices.Equal(waiting.DeferredTurns, []string{"leader"}) {
		t.Fatalf("delay did not pass the turn to the lookout: %+v", waiting)
	}
	waiting = roundTrip(t, waiting)
	resumed, _ := playInitiativeAction(t, waiting, Command{Kind: EndTurn})
	leader, _ := resumed.Actor("leader")
	if resumed.Active != "leader" || resumed.Round != start.Round || leader.AP != 3 {
		t.Fatalf("resumed activation was changed: active %q, round %d, AP %d", resumed.Active, resumed.Round, leader.AP)
	}
	if slices.ContainsFunc(Actions(resumed), func(c Command) bool { return c.Kind == Delay }) {
		t.Fatal("an already deferred activation can be delayed again")
	}
	next, _ := playInitiativeAction(t, resumed, Command{Kind: EndTurn})
	if next.Round != start.Round+1 {
		t.Fatalf("finishing a deferred activation did not begin the next round: %d", next.Round)
	}
}
