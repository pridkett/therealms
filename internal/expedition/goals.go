package expedition

// Goal is one thing a site asks of the party, and how far along it is, so
// the board can show what is left to do.
type Goal struct {
	Text string `json:"text"`
	Done bool   `json:"done,omitempty"`
	// Count of Of, for a goal made of several: two pruners, three crew.
	Count int `json:"count,omitempty"`
	Of    int `json:"of,omitempty"`
}

// Goals lists what this site asks, in order, ending with the way out once
// the rest is done.
func (s State) Goals() []Goal {
	var goals []Goal
	exit := "Leave by the western exits"
	switch {
	case s.Signature != nil:
		layout := s.Signature.layout()
		goal := Goal{Text: layout.objective(), Done: s.rescueComplete()}
		if n := len(layout.Crew); n > 0 {
			goal.Count, goal.Of = min(n, s.savedCrew()), n
		}
		goals = append(goals, goal)
		if layout.ID == AmbushSite {
			return goals // the road is the way out; there is no exit to reach
		}
	default:
		crossing, crew := "Open the crossing", "Lead the mill crew to safety"
		exit = "Withdraw by the loading doors or gallery stairs"
		if s.Orchard != nil {
			crossing, crew = "Open the spillway", "Guide both pruners to the shelter"
			if text := s.Orchard.Pack.Manifest.Encounters[OrchardSite].Objectives; len(text) == 2 {
				crossing, crew = text[0], text[1]
			}
			exit = "Leave by the western orchard path"
		}
		goals = append(goals,
			Goal{Text: crossing, Done: s.CrossingOpen},
			Goal{Text: crew, Done: s.savedCrew() >= 2, Count: min(2, s.savedCrew()), Of: 2})
		if s.ReliefCrew {
			lever := "Test the inspection lever"
			if s.Orchard != nil {
				lever = "Inspect the spillway lining"
			}
			goals = append(goals, Goal{Text: lever, Done: s.LeverTested})
		}
	}
	if s.rescueComplete() {
		goals = append(goals, Goal{Text: exit, Done: s.Result != nil})
	}
	return goals
}
