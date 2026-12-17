package expedition

// WestgateMissionXP is the reward pool for each qualifying company's rescue.
const WestgateMissionXP = 120

// GrantWestgateMissionXP divides the reward within one qualifying company.
func GrantWestgateMissionXP(awards []Award) {
	for i := range awards {
		awards[i].MissionXP = share(WestgateMissionXP, len(awards), i)
		awards[i].MissionShare = exactShare(WestgateMissionXP, len(awards))
	}
}

// AssignWestgateRelief pins the follow-up objective for a newly arriving party.
func (s *State) AssignWestgateRelief() {
	s.ReliefCrew = true
	for i := range s.Actors {
		switch s.Actors[i].ID {
		case "engineer-1":
			s.Actors[i].Name = "Tess"
		case "engineer-2":
			s.Actors[i].Name = "Oren"
		}
	}
	distinguishNames(s.Actors)
}

func (s State) westgateRescueComplete() bool {
	return s.CrossingOpen && s.savedCrew() == 2 && (!s.ReliefCrew || s.LeverTested)
}
