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

type TravelingHouseholds struct {
	Citizens int               `json:"citizen_households"`
	Cohorts  []TravelingCohort `json:"cohorts,omitempty"`
}

type TravelingCohort struct {
	Cohort
	Slot int `json:"home_cohort_slot"`
}

func (s *State) Depart(households int) int {
	count, _ := s.SendHouseholds(households)
	return count
}

func (s *State) SendHouseholds(households int) (int, TravelingHouseholds) {
	left := min(s.Households, max(0, households))
	remaining := left
	var travelers TravelingHouseholds
	for i := range s.Cohorts {
		c := &s.Cohorts[i]
		lost := min(c.Pending, remaining)
		if lost == 0 {
			continue
		}
		credit := c.Credit * lost / c.Pending
		travelers.Cohorts = append(travelers.Cohorts, TravelingCohort{
			Cohort: Cohort{Origin: c.Origin, Pending: lost, Credit: credit},
			Slot:   i,
		})
		c.Pending, c.Credit = c.Pending-lost, c.Credit-credit
		remaining -= lost
	}
	travelers.Citizens = min(s.Citizens, remaining)
	s.Citizens -= travelers.Citizens
	s.Households -= left
	s.Revision++
	return left, travelers
}

func (s *State) RestoreHouseholds(count int, travelers TravelingHouseholds) {
	if count <= 0 {
		return
	}
	s.Households += count
	s.Citizens += travelers.Citizens
	for _, traveler := range travelers.Cohorts {
		if traveler.Slot < 0 || traveler.Slot >= len(s.Cohorts) || s.Cohorts[traveler.Slot].Origin != traveler.Origin {
			s.Cohorts = append(s.Cohorts, traveler.Cohort)
			continue
		}
		home := &s.Cohorts[traveler.Slot]
		home.Pending += traveler.Pending
		home.Credit += traveler.Credit
	}
	s.Revision++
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
