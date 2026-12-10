package expedition

import "slices"

// VisibleInitiative preserves the engine order while omitting unrevealed figures.
func (s State) VisibleInitiative() []string {
	var visible []string
	for _, id := range s.visibleTurnOrder() {
		if actor, ok := s.Actor(id); ok && !actor.Concealed && !actor.Escaped &&
			!actor.Destroyed && actor.Condition() == Conscious && actor.Team != Crew &&
			(s.Signature == nil || actor.Team == Party || s.signatureSight(actor.At)) {
			visible = append(visible, id)
		}
	}
	return visible
}

// VisibleActorsFor applies the viewer's shared-battle sight and retains all
// participating adventurers. Solo encounters keep their usual visibility.
func (s State) VisibleActorsFor(rulerID string) []Actor {
	if len(s.Participants) == 0 {
		return s.VisibleActors()
	}
	if !s.hasParticipant(rulerID) {
		return nil
	}
	var visible []Actor
	for _, a := range s.VisibleActors() {
		if a.Team == Party || a.Control != nil && a.Control.RulerID == rulerID || s.canObserve(rulerID, a.At) {
			visible = append(visible, a)
		}
	}
	return visible
}

func (s State) VisibleInitiativeFor(rulerID string) []string {
	visible := s.VisibleActorsFor(rulerID)
	var order []string
	for _, id := range s.VisibleInitiative() {
		for _, a := range visible {
			if a.ID == id {
				order = append(order, id)
				break
			}
		}
	}
	return order
}

func (s State) VisibleEventsFor(rulerID string, events []Event) []Event {
	if len(s.Participants) == 0 {
		return events
	}
	if !s.hasParticipant(rulerID) {
		return nil
	}
	visible := make(map[string]bool)
	for _, actor := range s.VisibleActorsFor(rulerID) {
		visible[actor.ID] = true
	}
	var observed []Event
	for _, event := range events {
		if actor, found := s.Actor(event.Actor); found && !visible[actor.ID] {
			continue
		}
		if target, found := s.Actor(event.Target); found && !visible[target.ID] {
			continue
		}
		observed = append(observed, event)
	}
	return observed
}

func (s State) hasParticipant(rulerID string) bool {
	for _, party := range s.Participants {
		if party.RulerID == rulerID {
			return true
		}
	}
	return false
}

func (s State) canObserve(rulerID string, at Point) bool {
	const visibilityRange = 8
	for _, a := range s.Actors {
		if a.Escaped || a.Concealed || a.Condition() != Conscious || distance(a.At, at) > visibilityRange {
			continue
		}
		owner, _ := a.playerController()
		if owner != rulerID {
			continue
		}
		if clear, _ := sightline(s, a.At, at); clear {
			return true
		}
	}
	return false
}

func (s State) VisibleAreasFor(rulerID string) []SpellArea {
	if len(s.Participants) == 0 {
		return s.VisibleAreas()
	}
	if !s.hasParticipant(rulerID) {
		return nil
	}
	var observed []SpellArea
	for _, area := range s.VisibleAreas() {
		area.Cells = slices.DeleteFunc(area.Cells, func(p Point) bool { return !s.canObserve(rulerID, p) })
		if len(area.Cells) == 0 {
			continue
		}
		if !s.canObserve(rulerID, area.Center) {
			area.Center = Point{}
		}
		observed = append(observed, area)
	}
	return observed
}

func (s State) VisibleThreatFor(rulerID string) *Threat {
	if s.Threat == nil || len(s.Participants) == 0 {
		return s.Threat
	}
	if s.hasParticipant(rulerID) && s.canObserve(rulerID, s.Threat.At) {
		return s.Threat
	}
	return nil
}

func (s State) visibleTurnOrder() []string {
	if len(s.DeferredTurns) == 0 && s.Turn < len(s.Initiative) {
		return s.Initiative
	}
	order := make([]string, 0, len(s.Initiative))
	for _, id := range s.Initiative {
		if !slices.Contains(s.DeferredTurns, id) && !(s.Turn >= len(s.Initiative) && id == s.Active) {
			order = append(order, id)
		}
	}
	if s.Turn >= len(s.Initiative) && s.Active != "" {
		order = append(order, s.Active)
	}
	return append(order, s.DeferredTurns...)
}
