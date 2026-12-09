package expedition

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestSharedWestgateDeploysTwelveFoundersAndGatesEveryTurn(t *testing.T) {
	for _, allyApproach := range []Approach{ApproachGallery, ApproachLoading} {
		t.Run(string(allyApproach), func(t *testing.T) {
			s, err := NewWithParties(sharedParties(allyApproach), 8)
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Participants) != 2 || s.Participants[1].Approach != allyApproach {
				t.Fatalf("the saved roster changed: %+v", s.Participants)
			}
			for _, id := range []string{"silt-runner-west", "silt-runner-north"} {
				runner, found := s.Actor(id)
				if !found || runner.Kind != "runner" || runner.MaxHP != 4 || runner.MaxAP != 7 {
					t.Fatalf("full parties did not receive the authored runner: %+v", runner)
				}
			}
			ids, occupied := map[string]bool{}, map[Point]bool{}
			for i, a := range s.Actors[:12] {
				owner := []string{"west", "east"}[i/6]
				if a.RulerID != owner || a.SavedHeroID() != fmt.Sprintf("hero-%d", i%6+1) ||
					a.Team != Party || a.Founder == nil || ids[a.ID] || occupied[a.At] || !TileAt(s, a.At).Passable {
					t.Fatalf("formation slot %d was not separate and legal: %+v", i, a)
				}
				ids[a.ID], occupied[a.At] = true, true
			}
			var order []string
			for _, id := range s.Initiative {
				if ids[id] {
					order = append(order, id)
				}
			}
			first := slices.Index(order, s.Active)
			var visited []string
			for _, id := range append(slices.Clone(order[first:]), order[:first]...) {
				active, _ := s.Actor(s.Active)
				controller, playable := s.ActiveController()
				if !playable || active.ID != id || active.RulerID != controller {
					t.Fatalf("initiative failed at %s: active=%+v, controller=%s", id, active, controller)
				}
				other := "west"
				if controller == other {
					other = "east"
				}
				if len(ActionsFor(s, controller)) == 0 || len(ActionsFor(s, other)) > 0 || len(Actions(s)) > 0 {
					t.Fatalf("action projection granted the wrong controller a turn for %s", id)
				}
				if persisted, _, err := ApplyFor(s, other, Command{Kind: EndTurn}); err == nil || !reflect.DeepEqual(s, persisted) {
					t.Fatalf("the inactive peer changed shared initiative for %s", id)
				}
				if _, err := PreviewMoveFor(s, other, Point{4, 6}); err == nil {
					t.Fatalf("the inactive peer previewed %s's actions", id)
				}
				if _, _, err := Apply(s, Command{Kind: EndTurn}); err == nil {
					t.Fatal("the unscoped solo path accepted a shared move")
				}
				visited = append(visited, id)
				s, _ = playSharedOrder(t, s, controller, Command{Kind: EndTurn})
			}
			if len(visited) != 12 {
				t.Fatalf("the ruler received only %d of the twelve ordinary decisions: %v", len(visited), visited)
			}
		})
	}
}

func TestSharedCharmLetsOtherRulerHealAndNPCFight(t *testing.T) {
	s, wizard, cleric, charmed, hostile := sharedSpellTrial(t, CharmPerson)
	actions := ActionsFor(s, "west")
	if !slices.ContainsFunc(actions, func(c Command) bool {
		return c.Kind == CastControl && c.Target == charmed && c.Spell == CharmPerson
	}) {
		t.Fatal("Charm does not appear as a legal targeted action")
	}
	s, events := playSharedOrder(t, s, "west", Command{Kind: CastControl, Target: charmed, Spell: CharmPerson})
	target, _ := s.Actor(charmed)
	caster, _ := s.Actor(wizard)
	if len(events) != 1 || events[0].Kind != "control_applied" || target.Team != Foes ||
		target.allegiance() != Party || target.Control.Caster != wizard || target.Control.TurnsLeft != 3 ||
		caster.AP != 4 || caster.Spells[0].Remaining != 0 {
		t.Fatalf("charm cast = %+v, caster = %+v, events = %+v", target, caster, events)
	}
	s, _ = playSharedOrder(t, s, "west", Command{Kind: EndTurn})
	if s.Active != cleric || !s.ControlsActive("east") {
		t.Fatalf("the allied cleric did not get the next activation: %+v", s)
	}
	oldHP := target.HP
	s, events = playSharedOrder(t, s, "east", Command{Kind: Cure, Target: charmed})
	target, _ = s.Actor(charmed)
	if target.HP <= oldHP || len(events) != 1 || events[0].Kind != "cure" {
		t.Fatalf("the opposing ruler's cleric could not heal the charmed slinger: %+v, events %+v", target, events)
	}
	s, events = playSharedOrder(t, s, "east", Command{Kind: EndTurn})
	target, _ = s.Actor(charmed)
	if s.Active == charmed || target.Control == nil || target.Control.TurnsLeft != 2 ||
		!slices.ContainsFunc(events, func(e Event) bool {
			return e.Actor == charmed && e.Target == hostile && (e.Kind == "hit" || e.Kind == "miss")
		}) {
		t.Fatalf("the charmed enemy did not use its ordinary NPC turn as an ally: %+v, events %+v", target, events)
	}
}

func TestSharedDominationHandsItsThreeTurnsToCasterAndThenExpires(t *testing.T) {
	s, wizard, cleric, dominated, hostile := sharedSpellTrial(t, DominatePerson)
	s, _ = playSharedOrder(t, s, "west", Command{Kind: CastControl, Target: dominated, Spell: DominatePerson})
	s, _ = playSharedOrder(t, s, "west", Command{Kind: EndTurn})
	if s.Active != cleric {
		t.Fatalf("cleric turn disappeared after domination: %s", s.Active)
	}
	s, _ = playSharedOrder(t, s, "east", Command{Kind: EndTurn})
	// The same battle remains resumable with the transferred controller.
	bytes, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := json.Unmarshal(bytes, &restored); err != nil {
		t.Fatal(err)
	}
	s = restored
	if owner, active := s.ActiveController(); !active || owner != "west" || s.Active != dominated {
		t.Fatalf("controller after reload = %s/%t, actor %s", owner, active, s.Active)
	}
	if _, _, err := ApplyFor(s, "east", Command{Kind: Attack, Target: hostile}); err == nil {
		t.Fatal("a second ruler issued an order to the dominated NPC")
	}
	if _, _, err := ApplyFor(s, "west", Command{Kind: OpenLocker}); err == nil {
		t.Fatal("domination gave a hostile custody of a quest item")
	}
	s, events := playSharedOrder(t, s, "west", Command{Kind: Attack, Target: hostile})
	if !slices.ContainsFunc(events, func(e Event) bool {
		return e.Actor == dominated && e.Target == hostile && (e.Kind == "hit" || e.Kind == "miss")
	}) {
		t.Fatalf("dominated actor did not obey the attack order: %+v", events)
	}
	for spent := 1; spent <= 3; spent++ {
		if s.Active != dominated {
			t.Fatalf("the actor lost a controlled activation at %d: %s", spent, s.Active)
		}
		s, events = playSharedOrder(t, s, "west", Command{Kind: EndTurn})
		target, _ := s.Actor(dominated)
		if spent == 3 {
			if target.Control != nil || target.allegiance() != Foes ||
				!slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "control_expired" && e.Actor == wizard }) {
				t.Fatalf("the NPC did not go free after three turns: %+v, events %+v", target, events)
			}
			break
		}
		if target.Control == nil || target.Control.TurnsLeft != 3-spent {
			t.Fatalf("expiration counted another actor's turn: %+v", target)
		}
		for steps := 0; s.Active != dominated && steps < len(s.Initiative); steps++ {
			owner, active := s.ActiveController()
			if !active {
				t.Fatalf("no active controller waiting for %s", dominated)
			}
			s, _ = playSharedOrder(t, s, owner, Command{Kind: EndTurn})
		}
	}
}

func TestSightFiltersSharedUpdatesByRuler(t *testing.T) {
	state, err := NewWithParties(sharedParties(ApproachGallery), 7)
	if err != nil {
		t.Fatal(err)
	}
	south, north := &state.Actors[0], &state.Actors[6]
	for i := range state.Actors {
		a := &state.Actors[i]
		if a.RulerID == "west" {
			a.At = Point{3, 10}
		} else if a.RulerID == "east" {
			a.At = Point{12, 2}
		}
	}
	actor := &state.Actors[slices.IndexFunc(state.Actors, func(a Actor) bool { return a.ID == "reed-slinger" })]
	actor.At, actor.Escaped = Point{15, 2}, false
	events := []Event{
		{Kind: "move", Actor: actor.ID, At: actor.At},
		{Kind: "cure", Actor: south.ID, Target: north.ID, At: north.At},
	}
	if visible := state.VisibleEventsFor("west", events); len(visible) != 1 || visible[0].Kind != "cure" {
		t.Fatalf("the southern party saw a concealed contact: %+v", visible)
	}
	if visible := state.VisibleEventsFor("east", events); !slices.Equal(events, visible) {
		t.Fatalf("the northern party missed a visible contact: %+v", visible)
	}
	if slices.Contains(state.VisibleInitiativeFor("west"), actor.ID) ||
		!slices.Contains(state.VisibleInitiativeFor("east"), actor.ID) || len(state.VisibleActorsFor("outsider")) != 0 {
		t.Fatal("initiative projected a different set of contacts from the permitted actor view")
	}
}

func TestSharedRetreatCarriesOnlyTheEscapingRulersCasualties(t *testing.T) {
	s := State{
		Participants: []Participant{{RulerID: "west", Approach: ApproachLoading}, {RulerID: "east", Approach: ApproachGallery}},
		Actors: []Actor{
			{ID: "west-fighter", RulerID: "west", Team: Party, At: Point{2, 7}, HP: 8, MaxHP: 8, AP: 4},
			{ID: "west-casualty", RulerID: "west", Team: Party, At: Point{3, 7}, HP: 0, MaxHP: 8},
			{ID: "east-casualty", RulerID: "east", Team: Party, At: Point{12, 2}, HP: 0, MaxHP: 8},
			{ID: "east-fighter", RulerID: "east", Team: Party, At: Point{12, 3}, HP: 8, MaxHP: 8, MaxAP: 8},
		},
		Active: "west-fighter", Initiative: []string{"west-fighter", "west-casualty", "east-casualty", "east-fighter"},
	}
	s, _ = playSharedOrder(t, s, "west", Command{Kind: Retreat})
	if !s.Actors[1].Escaped || s.Actors[2].Escaped || s.Active != "east-fighter" || s.Result != nil {
		t.Fatalf("the first departure settled the other party: %+v", s)
	}
}

func sharedParties(allyApproach Approach) []PartyInput {
	companies := []PartyInput{{RulerID: "west", Approach: ApproachLoading}, {RulerID: "east", Approach: allyApproach}}
	for p := range companies {
		for i, class := range []founder.Class{founder.Wizard, founder.Cleric, founder.Thief, founder.Ranger, founder.Fighter, founder.Fighter} {
			name := fmt.Sprintf("hero-%d", i+1)
			hero := founder.Hero{
				ID: name, Name: name, Class: class, Level: 1, HP: 100, MaxHP: 100,
				Scores: founder.Scores{Strength: 10, Dexterity: 16, Constitution: 12, Intelligence: 12, Wisdom: 14, Charisma: 8},
				Gear:   founder.Kits(class)[0],
			}
			companies[p].Heroes = append(companies[p].Heroes, hero)
		}
	}
	return companies
}

func sharedSpellTrial(t *testing.T, spell Spell) (State, string, string, string, string) {
	t.Helper()
	s, err := NewWithParties(sharedParties(ApproachGallery), 9)
	if err != nil {
		t.Fatal(err)
	}
	wizard, cleric := &s.Actors[0], &s.Actors[7]
	wizard.Spells = []SpellUse{{Spell: spell, Remaining: 1}}
	wizard.AP, wizard.At, wizard.Defense = 8, Point{5, 7}, 99
	cleric.Cures, cleric.At, cleric.Defense = 1, Point{6, 8}, 99
	target := &s.Actors[slices.IndexFunc(s.Actors, func(a Actor) bool { return a.ID == "reed-slinger" })]
	target.At, target.HP, target.MaxHP, target.Escaped = Point{7, 8}, 2, 12, false
	if spell == DominatePerson {
		target.HP, target.MaxHP = 100, 100
	}
	// Keep the original drake and crew out of the control-spell exchange.
	for i := range s.Actors {
		if s.Actors[i].Kind == "drake" || s.Actors[i].Kind == "runner" || s.Actors[i].ID == "reed-slinger-2" {
			s.Actors[i].Concealed = true
		}
	}
	hostile := Actor{ID: "spell-trial-sentry", Name: "Reed sentry", Kind: "slinger", Team: Foes,
		At: Point{9, 8}, HP: 50, MaxHP: 50, Defense: 1, MaxAP: 6}
	s.Active, s.Round, s.Turn, s.Seed = wizard.ID, 1, 0, 2
	s.Initiative = []string{wizard.ID, cleric.ID, target.ID, hostile.ID}
	for _, actor := range s.Actors {
		if actor.ID != wizard.ID && actor.ID != cleric.ID && actor.ID != target.ID {
			s.Initiative = append(s.Initiative, actor.ID)
		}
	}
	s.Actors = append(s.Actors, hostile)
	return s, wizard.ID, cleric.ID, target.ID, hostile.ID
}

func playSharedOrder(t *testing.T, state State, rulerID string, order Command) (State, []Event) {
	t.Helper()
	next, events, err := ApplyFor(state, rulerID, order)
	if err != nil {
		t.Fatalf("%s orders %+v: %v", rulerID, order, err)
	}
	return next, events
}

func TestSharedAreaSpellCanWoundBothRulersAndFiltersPreview(t *testing.T) {
	s, wizard, cleric, _, _ := sharedSpellTrial(t, Fireball)
	at := Point{6, 7}
	index := slices.IndexFunc(s.Actors, func(a Actor) bool { return a.ID == wizard })
	s.Actors[index].Casting = &Casting{Spell: Fireball, Ready: true}
	if _, err := PreviewSpellFor(s, "east", at); err == nil {
		t.Fatal("the ally previewed the active caster's spell without control")
	}
	preview, err := PreviewSpellFor(s, "west", at)
	if err != nil || !slices.Contains(preview.Actors, wizard) || !slices.Contains(preview.Actors, cleric) {
		t.Fatalf("cross-party spell preview = %+v, %v", preview, err)
	}
	result, events := playSharedOrder(t, s, "west", Command{Kind: ReleaseSpell, At: at})
	for _, id := range []string{wizard, cleric} {
		old, _ := s.Actor(id)
		wounded, _ := result.Actor(id)
		if wounded.HP >= old.HP || !slices.ContainsFunc(events, func(e Event) bool { return e.Kind == "hit" && e.Target == id }) {
			t.Fatalf("the shared release failed to resolve friendly fire for %s: old=%+v new=%+v", id, old, wounded)
		}
	}
}

func TestResistedControlConsumesUseAndAP(t *testing.T) {
	s, wizard, _, hostile, _ := sharedSpellTrial(t, DominatePerson)
	s.Seed = 0
	next, events := playSharedOrder(t, s, "west", Command{Kind: CastControl, Target: hostile, Spell: DominatePerson})
	then, _ := next.Actor(wizard)
	target, _ := next.Actor(hostile)
	if target.Control != nil || then.Spells[0].Remaining != 0 || then.AP != 3 ||
		len(events) != 1 || events[0].Kind != "control_resisted" || events[0].Amount != 16 {
		t.Fatalf("resisted spell lost or refunded the wrong effects: caster=%+v target=%+v events=%+v", then, target, events)
	}
}

func TestSharedCampAmbushRetainsBothCompaniesInInitiative(t *testing.T) {
	s, err := NewWithParties(sharedParties(ApproachGallery), 6)
	if err != nil {
		t.Fatal(err)
	}
	next, events, err := CampAmbush(s, 42, "An exposed campsite draws a patrol.")
	if err != nil || !slices.Equal(next.Participants, s.Participants) ||
		!slices.Contains(next.Initiative, "camp-patrol-42") || len(events) < 2 {
		t.Fatalf("joint ambush discarded part of the roster: %+v, events %+v, %v", next, events, err)
	}
	for _, actor := range s.Actors[:12] {
		if !slices.Contains(next.Initiative, actor.ID) {
			t.Fatalf("ambush did not retain %s in the authoritative fight", actor.ID)
		}
	}
}
