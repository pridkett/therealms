package expedition

import (
	"slices"
	"strings"
)

const (
	EndRound   Action = "end_round"
	LeaveParty Action = "leave_party"
)

// Resolve ordinary orders under one revision. Never cross into another
// controller's turn or choose how to release a prepared spell.
func partyOrder(s State, ruler string, command Command) (State, []Event, error) {
	if s.Duel || s.Exploration != nil || (command.Actor != "" && command.Actor != s.Active) {
		return s, nil, illegal("use a party order during your expedition turn")
	}
	leaving := command.Kind == LeaveParty
	if leaving && !s.rescueComplete() {
		var left []string
		for _, goal := range s.Goals() {
			if !goal.Done {
				left = append(left, goal.Text)
			}
		}
		return s, nil, illegal("before leaving as a party, finish these objectives: " + strings.Join(left, " / "))
	}
	next := s
	var events []Event
	// A completed site has no more than one room to cross. Bound the
	// sequence even if a changing hazard repeatedly forces a detour.
	for turns := 0; turns < Width+Height && next.Result == nil && next.ControlsActive(ruler); {
		// Delayed figures keep their unspent AP for an explicit order.
		if !leaving && next.Turn >= len(next.Initiative) {
			if turns == 0 {
				return s, nil, illegal("finish the resumed turn with an action or end_turn")
			}
			break
		}
		actor, _ := next.Actor(next.Active)
		if actor.Casting != nil || actor.Team != Party || actor.RulerID != ruler {
			if len(events) == 0 && turns == 0 {
				return s, nil, illegal("resolve the active figure's special turn first")
			}
			break
		}
		order := Command{Kind: EndTurn, Actor: actor.ID}
		if leaving {
			var ok bool
			order, ok = nextDeparture(next, actor)
			if !ok {
				if turns == 0 && len(events) == 0 {
					return s, nil, illegal("clear the route to an exit before leaving as a party")
				}
				events = append(events, Event{Kind: "departure_blocked", Actor: actor.ID, At: actor.At, Text: actor.Name + " needs a clear path to an exit."})
				break
			}
		}
		after, batch, err := applyOrder(next, order)
		if err != nil {
			return s, nil, err
		}
		events = append(events, batch...)
		next = after
		if order.Kind != Move {
			turns++
		}
		if !leaving && next.Round != s.Round {
			break
		}
	}
	return next, events, nil
}

func nextDeparture(s State, a Actor) (Command, bool) {
	if a.AP <= 0 {
		return Command{Kind: EndTurn}, true
	}
	if _, ok := reachableExit(s, a); ok {
		return Command{Kind: Leave}, true
	}
	if a.Still {
		return Command{Kind: EndTurn}, true
	}
	exits := append(slices.Clone(loadingExits), galleryExits...)
	if s.Orchard != nil {
		exits = []Point{point(s.Orchard.Pack.Layout.Exit)}
	}
	if s.Signature != nil {
		layout := s.Signature.layout()
		exits = layout.Exits[:]
	}
	path, ok := bestExitPath(s, a, exits)
	if !ok {
		return Command{}, false
	}
	// Stop beside the door. The exit order itself costs one AP.
	for i := len(path.Steps) - 2; i >= 0; i-- {
		at := path.Steps[i]
		if _, err := previewMove(s, at); err == nil {
			return Command{Kind: Move, At: at}, true
		}
	}
	return Command{Kind: EndTurn}, true
}
