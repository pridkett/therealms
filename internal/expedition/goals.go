package expedition

// Goal is one thing a site asks of the party, and how far along it is, so
// the board can show what is left to do.
type Goal struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
	// Count of Of, for a goal made of several: two pruners, three crew.
	Count  int    `json:"count,omitempty"`
	Of     int    `json:"of,omitempty"`
	Target string `json:"target,omitempty"`
	At     *Point `json:"at,omitempty"`
	Action Action `json:"action,omitempty"`
	// Direct distance, without tracing a path through unseen terrain.
	SquaresToExit map[string]int `json:"squares_to_nearest_exit,omitempty"`
}

// Goals lists what this site asks, in order, ending with the way out once
// the rest is done.
func (s State) Goals() []Goal {
	var goals []Goal
	exit := "Leave by the western exits"
	switch {
	case s.Signature != nil:
		layout := s.Signature.layout()
		if n := len(layout.Crew); n > 0 {
			goal := Goal{Text: "Escort the crew to an exit or defeat all foes to evacuate survivors automatically.", Count: min(n, s.savedCrew()), Of: n, Done: s.savedCrew() == n}
			for _, actor := range s.VisibleActors() {
				if actor.Team != Crew || actor.Condition() != Conscious {
					continue
				}
				if goal.SquaresToExit == nil {
					goal.SquaresToExit = make(map[string]int)
				}
				goal.SquaresToExit[actor.ID] = min(distance(actor.At, layout.Exits[0]), distance(actor.At, layout.Exits[1]))
			}
			goals = append(goals, goal)
		}
		if layout.Ledger != nil {
			goals = append(goals, Goal{Text: "Recover the tide ledger from an adjacent square (3 AP).", Target: "tide-ledger", At: new(*layout.Ledger), Action: RecoverLedger, Done: s.Signature.Ledger})
		}
		if len(goals) == 0 {
			goals = append(goals, Goal{Text: layout.objective(), Done: s.rescueComplete()})
		}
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
