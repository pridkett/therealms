package expedition

// VisibleInitiative preserves the engine order while omitting unrevealed figures.
func (s State) VisibleInitiative() []string {
	var visible []string
	for _, id := range s.Initiative {
		if actor, ok := s.Actor(id); ok && !actor.Concealed && !actor.Escaped &&
			!actor.Destroyed && actor.Condition() == Conscious && actor.Team != Crew {
			visible = append(visible, id)
		}
	}
	return visible
}
