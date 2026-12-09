package expedition

import "slices"

// LeaveCampCompany moves company members through a nearby exit before camp
// starts. The rest of the expedition retains its actors and initiative.
func LeaveCampCompany(s State, rulerID string) (State, []Event, error) {
	exits := make(map[string]Point)
	for _, actor := range s.Actors {
		if actor.RulerID != rulerID || actor.Team != Party || actor.Escaped || actor.Condition() != Conscious {
			continue
		}
		exit, found := reachableExit(s, actor)
		if !found || actor.Casting != nil || actor.Bound || actor.Still {
			return s, nil, illegal("gather your company beside a pump-house exit before skipping camp")
		}
		exits[actor.ID] = exit
	}
	if len(exits) == 0 {
		return s, nil, illegal("a conscious company member must lead the departure")
	}
	b := battle{state: s}
	b.state.Actors = slices.Clone(s.Actors)
	b.cloneSpellState()
	for i := range b.state.Actors {
		actor := &b.state.Actors[i]
		if exit, found := exits[actor.ID]; found {
			actor.AP, actor.GuardAP, actor.Escaped = 0, 0, true
			b.emit("adventurer_escaped", actor.ID, "", exit, 0, actor.Name+" leaves the campsite through the exit.", "")
		}
	}
	b.carryCasualties()
	if _, activeLeft := exits[b.state.Active]; activeLeft {
		b.advance()
	}
	return b.state, b.events, nil
}
