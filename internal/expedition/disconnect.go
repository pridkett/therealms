package expedition

import (
	"slices"
)

const Abandoned Outcome = "abandoned"

// Abandon releases an unfinished expedition with its committed wounds.
// It neither settles pending rewards nor invokes the temple reprieve.
func Abandon(s State, reason string) (State, []Event) {
	if s.Result != nil {
		return s, nil
	}
	b := battle{state: s}
	b.state.Actors = slices.Clone(s.Actors)
	b.cloneSpellState()
	for i := range b.state.Actors {
		a := &b.state.Actors[i]
		if a.Team == Party {
			a.Escaped, a.AP, a.GuardAP = true, 0, 0
		}
	}
	b.state.Active, b.state.LockerHolder, b.state.SlingHolder = "", "", ""
	b.state.Result = &Result{
		Outcome: Abandoned, CrossingOpen: s.CrossingOpen, CrewSaved: s.savedCrew(),
		DrakeDefeated: b.drakeDefeated(), FreightReady: s.westgateRescueComplete(),
		Awards: []Award{}, Items: []Item{},
	}
	for _, actor := range s.Actors {
		if actor.Crew == Lost {
			b.state.Result.CrewLost++
		}
	}
	b.emit("expedition_abandoned", "", "", Point{}, 0, reason, "notification")
	return b.state, b.events
}

// FightingRetreat resolves the absent ruler's current activation using the
// normal movement, guard reactions, and exits.
func FightingRetreat(s State, rulerID string) (State, []Event, error) {
	active, ok := s.Actor(s.Active)
	if !ok || !s.ControlsActive(rulerID) {
		return s, nil, illegal("the absent ruler does not control this turn")
	}
	var result = s
	var events []Event
	for result.Result == nil && result.Active == active.ID {
		actor, _ := result.Actor(active.ID)
		var command Command
		switch {
		case actor.Casting != nil && actor.Casting.Ready:
			command.Kind = DismissSpell
		case actor.Team == Party && actor.RulerID == rulerID && actor.AP > 0 && !actor.Still:
			command = fightingRetreatOrder(result, actor)
		default:
			command.Kind = EndTurn
		}
		next, caused, err := ApplyFor(result, rulerID, command)
		if err != nil {
			return s, nil, err
		}
		events = append(events, caused...)
		result = next
		if command.Kind == EndTurn || command.Kind == Retreat {
			break
		}
	}
	if companyRetreated(result, rulerID) {
		forfeitCompanyItems(&result, rulerID)
	}
	return result, append([]Event{{
		Kind: "fallback_retreat", Actor: active.ID, At: active.At,
		Text: active.Name + " attempts a fighting retreat while the controller is away.",
	}}, events...), nil
}

func fightingRetreatOrder(s State, actor Actor) Command {
	if _, found := reachableExit(s, actor); found {
		return Command{Kind: Retreat}
	}
	path, found := bestExitPath(s, actor, append(slices.Clone(loadingExits), galleryExits...))
	if found {
		from := actor.At
		cost := 0
		for _, step := range path.Steps {
			cost += TileAt(s, step).Cost
			if cost > actor.AP {
				break
			}
			from = step
		}
		if from != actor.At {
			return Command{Kind: Move, At: from}
		}
	}
	for _, order := range ActionsFor(s, actor.RulerID) {
		if order.Kind == Attack {
			return order
		}
	}
	return Command{Kind: EndTurn}
}

func companyRetreated(s State, rulerID string) bool {
	escaped := false
	for _, a := range s.Actors {
		if a.Team != Party || a.RulerID != rulerID {
			continue
		}
		if a.Condition() == Conscious && !a.Escaped {
			return false
		}
		escaped = escaped || a.Escaped
	}
	return escaped
}

func forfeitCompanyItems(s *State, rulerID string) {
	belongs := func(id string) bool {
		a, found := s.Actor(id)
		return found && a.RulerID == rulerID
	}
	if belongs(s.LockerHolder) {
		s.LockerHolder = ""
	}
	if belongs(s.SlingHolder) {
		s.SlingHolder = ""
	}
	if s.Result != nil {
		result := *s.Result
		result.Items = slices.DeleteFunc(slices.Clone(result.Items), func(i Item) bool { return belongs(i.Holder) })
		s.Result = &result
	}
}
