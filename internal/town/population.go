package town

type Cohort struct {
	Origin  string `json:"origin"`
	Pending int    `json:"noncitizen_households"`
	Credit  int    `json:"naturalization_tenths"`
}

func (s *State) Occupy(former string) {
	s.Citizens = 0
	s.Cohorts = []Cohort{{Origin: former, Pending: s.Households}}
	s.Revision++
}

func (s *State) Welcomes(origin string, households int) {
	if households <= 0 {
		return
	}
	s.Households += households
	s.Cohorts = append(s.Cohorts, Cohort{Origin: origin, Pending: households})
	s.Revision++
}

func (s *State) Depart(households int) int {
	left := min(s.Households, max(0, households))
	remaining := left
	for i := range s.Cohorts {
		c := &s.Cohorts[i]
		lost := min(c.Pending, remaining)
		c.Pending -= lost
		remaining -= lost
	}
	s.Citizens = max(0, s.Citizens-remaining)
	s.Households -= left
	s.Revision++
	return left
}

// Naturalize preserves fractional progress for each cohort between rollovers.
func (s *State) Naturalize() bool {
	if s.Ruins {
		return false
	}
	changed := false
	for i := range s.Cohorts {
		c := &s.Cohorts[i]
		if c.Pending == 0 {
			continue
		}
		c.Credit += c.Pending
		assigned := min(c.Pending, c.Credit/10)
		c.Pending -= assigned
		c.Credit %= 10
		s.Citizens += assigned
		changed = true
	}
	if changed {
		s.Revision++
	}
	return changed
}

func (s State) workUnits() int {
	units := s.Households + s.Citizens
	if s.WorkshopsDamaged {
		units = units * 2 / 3
	}
	return units
}
