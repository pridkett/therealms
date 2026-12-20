// Package town models funded construction and recurring campaign production.
// The worker supplies dates and commits the resulting ledger transactions.
package town

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/founder"
)

const Day = 24 * time.Hour
const WorkPerDay = 24

var (
	ErrStock     = errors.New("the town cannot fund this work without using reserved stores")
	ErrProject   = errors.New("choose an available project that is not already built or queued")
	ErrReserve   = errors.New("town reserves must be whole nonnegative unit counts")
	ErrRevision  = errors.New("the town ledger has changed; read it again before placing an order")
	ErrUnfounded = errors.New("confirm your company before placing town orders")
	ErrPriority  = errors.New("choose a funded project waiting behind the next job")
)

type Goods struct {
	Grain  int `json:"grain"`
	Timber int `json:"timber"`
	Stone  int `json:"stone"`
	Gold   int `json:"gold"`
}

func (g Goods) add(h Goods) Goods {
	return Goods{g.Grain + h.Grain, g.Timber + h.Timber, g.Stone + h.Stone, g.Gold + h.Gold}
}

func (g Goods) subtract(h Goods) Goods {
	return Goods{g.Grain - h.Grain, g.Timber - h.Timber, g.Stone - h.Stone, g.Gold - h.Gold}
}

func (g Goods) funds(cost, reserve Goods) bool {
	balance := g.subtract(cost)
	return (cost.Grain == 0 || balance.Grain >= reserve.Grain) &&
		(cost.Timber == 0 || balance.Timber >= reserve.Timber) &&
		(cost.Stone == 0 || balance.Stone >= reserve.Stone) &&
		(cost.Gold == 0 || balance.Gold >= reserve.Gold)
}

type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Cost     Goods  `json:"cost"`
	WorkDays int    `json:"work_days"`
	Service  string `json:"service"`
}

var projects = [...]Project{
	{"infirmary", "Temple infirmary", Goods{Timber: 8, Stone: 6, Gold: 80}, 2, "infirmary"},
	{"barracks", "Barracks", Goods{Timber: 8, Gold: 40}, 1, "barracks"},
	{"timber-landing", "Timber landing", Goods{Stone: 8, Gold: 40}, 1, "timber-landing"},
	{"guild-extension", "Guild extension", Goods{Timber: 12, Stone: 8, Gold: 120}, 3, "guild-extension"},
	{"guild-academy", "Guild academy", Goods{Timber: 16, Stone: 12, Gold: 180}, 4, "guild-academy"},
	{"guild-mastery", "Guild mastery", Goods{Timber: 20, Stone: 16, Gold: 240}, 5, "guild-mastery"},
	{"school-illusionist", "Illusion school", Goods{Timber: 8, Stone: 6, Gold: 80}, 2, "school-illusionist"},
	{"school-assassin", "Assassin school", Goods{Timber: 8, Stone: 6, Gold: 80}, 2, "school-assassin"},
	{"school-dark-cleric", "Dark cleric school", Goods{Timber: 8, Stone: 6, Gold: 80}, 2, "school-dark-cleric"},
	{"settler-stores", "Settler stores", Goods{Grain: 12, Timber: 12, Gold: 60}, 1, ""},
}

func Catalog() []Project { return slices.Clone(projects[:]) }

type FundedProject struct {
	Project   Project   `json:"project"`
	WorkLeft  int       `json:"work_left"`
	ReserveAt time.Time `json:"funded_at"`
}

func (p FundedProject) DaysAtFullLabor() int { return (p.WorkLeft + WorkPerDay - 1) / WorkPerDay }

type State struct {
	Ruins            bool            `json:"ruins,omitempty"`
	WorkshopsDamaged bool            `json:"workshops_damaged,omitempty"`
	DamagedServices  []string        `json:"damaged_services,omitempty"`
	Cohorts          []Cohort        `json:"citizenship_cohorts,omitempty"`
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Resource         string          `json:"resource"`
	Revision         int64           `json:"revision"`
	Stores           Goods           `json:"stores"`
	Reserves         Goods           `json:"reserves"`
	Standing         string          `json:"standing_project,omitempty"`
	Waiting          string          `json:"governor_status,omitempty"`
	Households       int             `json:"households"`
	Citizens         int             `json:"citizens"`
	Shortage         bool            `json:"grain_shortage"`
	Queue            []FundedProject `json:"construction_queue"`
	Completed        []string        `json:"completed_projects"`
	NextProduction   time.Time       `json:"next_production"`
	NextWork         time.Time       `json:"next_project_work,omitempty"`
	Fractions        Goods           `json:"fractions_24ths"`
}

type Event struct {
	Kind    string
	Project string
	At      time.Time
}

func New(settlement founder.Town, now time.Time) State {
	stores := Goods{Grain: 12, Timber: 12, Stone: 8, Gold: 120}
	for _, item := range settlement.Stores {
		switch item.Item {
		case "grain":
			stores.Grain = max(stores.Grain, item.Quantity)
		case "timber":
			stores.Timber = max(stores.Timber, item.Quantity)
		case "stone":
			stores.Stone = max(stores.Stone, item.Quantity)
		}
	}
	return State{
		ID: settlement.ID, Name: settlement.Name, Resource: settlement.Output, Revision: 1,
		Stores: stores, Reserves: Goods{Grain: 2}, Households: 12, Citizens: 12,
		Queue: []FundedProject{}, Completed: []string{}, NextProduction: now.Add(Day),
	}
}

func (s State) Next() time.Time {
	if s.Ruins {
		return time.Time{}
	}
	if s.NextWork.IsZero() || s.NextProduction.Before(s.NextWork) {
		return s.NextProduction
	}
	return s.NextWork
}

// A working landing supplies one timber per full workforce per day,
// in addition to any natural timber production.
func (s State) timberYield() int {
	rate := 0
	if s.Resource == "timber" {
		rate = 2
	}
	if slices.Contains(s.Completed, "timber-landing") && !slices.Contains(s.DamagedServices, "timber-landing") {
		rate++
	}
	return rate * s.workUnits()
}

func (s State) Estimates() Goods {
	if s.Ruins {
		return Goods{}
	}
	units := s.Households + s.Citizens
	out := Goods{Grain: (3*24 - 4*s.Households) / 24, Gold: (8 * units) / 24}
	out.Timber = s.timberYield() / 24
	if s.Resource == "stone" {
		out.Stone = 2 * s.workUnits() / 24
	}
	return out
}

func (s *State) project(id string) (Project, bool) {
	for _, project := range projects {
		if project.ID == id {
			return project, true
		}
	}
	return Project{}, false
}

func (s *State) Fund(id string, now time.Time) error {
	project, err := s.fundable(id)
	if err != nil {
		return err
	}
	return s.enqueue(project, now)
}

// FundAvailability reports why a catalog project cannot enter the paid queue.
func (s State) FundAvailability(id string) error {
	project, err := s.fundable(id)
	if err != nil {
		return err
	}
	if !s.canPayFor(project) {
		return ErrStock
	}
	return nil
}

func (s State) fundable(id string) (Project, error) {
	project, ok := s.project(id)
	if !ok || slices.Contains(s.Completed, id) || slices.ContainsFunc(s.Queue, func(p FundedProject) bool { return p.Project.ID == id }) {
		return Project{}, ErrProject
	}
	if err := s.checkGuildProject(id); err != nil {
		return Project{}, err
	}
	return project, nil
}

// FundWork puts one already-validated order on the civic labor queue.
func (s *State) FundWork(project Project, now time.Time) error {
	return s.enqueue(project, now)
}

func (s *State) enqueue(project Project, now time.Time) error {
	if !s.canPayFor(project) {
		return ErrStock
	}
	s.Stores = s.Stores.subtract(project.Cost)
	s.Queue = append(s.Queue, FundedProject{Project: project, WorkLeft: project.WorkDays * WorkPerDay, ReserveAt: now})
	if s.NextWork.IsZero() {
		s.NextWork = now.Add(Day)
	}
	s.Revision++
	return nil
}

func (s State) canPayFor(project Project) bool {
	return !s.Ruins && !s.Shortage && s.Stores.funds(project.Cost, s.Reserves)
}

// Prioritize puts one paid project immediately after the active job. It keeps
// work already performed, the next labor boundary, and all paid costs intact.
func (s *State) Prioritize(id string) error {
	index := slices.IndexFunc(s.Queue, func(job FundedProject) bool { return job.Project.ID == id })
	if s.Ruins || index < 2 {
		return ErrPriority
	}
	s.Queue = slices.Clone(s.Queue)
	job := s.Queue[index]
	copy(s.Queue[2:index+1], s.Queue[1:index])
	s.Queue[1] = job
	s.Revision++
	return nil
}

// ConstructionEstimates uses today's labor for the funded queue and an
// optional proposed project. A shortage leaves the completion dates unknown.
func (s State) ConstructionEstimates(now time.Time, proposal *Project) []time.Time {
	work := make([]int, 0, len(s.Queue)+1)
	for _, job := range s.Queue {
		work = append(work, job.WorkLeft)
	}
	if proposal != nil {
		work = append(work, proposal.WorkDays*WorkPerDay)
	}
	finish := make([]time.Time, len(work))
	labor := s.Households + s.Citizens
	if s.Shortage || labor <= 0 {
		return finish
	}
	firstWork := s.NextWork
	if firstWork.IsZero() {
		firstWork = now.Add(Day)
	}
	days := 0
	for i, remaining := range work {
		days += max(1, (remaining+labor-1)/labor)
		finish[i] = firstWork.Add(time.Duration(days-1) * Day)
	}
	return finish
}

func (s *State) Reserve(reserve Goods) error {
	for _, units := range []int{reserve.Grain, reserve.Timber, reserve.Stone, reserve.Gold} {
		if units < 0 || units > 1_000_000 {
			return ErrReserve
		}
	}
	s.Reserves, s.Revision = reserve, s.Revision+1
	return nil
}

func (s *State) StandingOrder(id string) error {
	if _, ok := s.project(id); id != "" && !ok {
		return ErrProject
	}
	s.Standing, s.Waiting, s.Revision = id, "", s.Revision+1
	return nil
}

// Step commits exactly one dated production or construction boundary. Food is
// checked first when production and construction are due at the same instant.
func (s *State) Step(at time.Time) []Event {
	var events []Event
	if s.NextProduction.Equal(at) {
		wasShort := s.Shortage
		s.harvest()
		s.NextProduction = at.Add(Day)
		if s.Shortage && !wasShort {
			events = append(events, Event{Kind: "grain-shortage", At: at})
		}
		s.govern(at)
	}
	if s.NextWork.Equal(at) {
		if s.Shortage {
			s.NextWork = at.Add(Day)
		} else if len(s.Queue) > 0 {
			job := &s.Queue[0]
			job.WorkLeft -= s.workUnits()
			if job.WorkLeft <= 0 {
				if job.Project.ID == "repair-damage" {
					s.WorkshopsDamaged = false
					s.DamagedServices = nil
				}
				if !strings.HasPrefix(job.Project.ID, "muster:") && job.Project.ID != "repair-damage" {
					s.Completed = append(s.Completed, job.Project.ID)
				}
				events = append(events, Event{Kind: "project-completed", Project: job.Project.ID, At: at})
				s.Queue = s.Queue[1:]
			}
			s.NextWork = time.Time{}
			if len(s.Queue) > 0 {
				s.NextWork = at.Add(Day)
			}
		}
	}
	s.Revision++
	return events
}

func (s *State) harvest() {
	units := s.Households + s.Citizens
	fractions := s.Fractions
	grain := 24*s.Stores.Grain + fractions.Grain + 3*24 - 4*s.Households
	fractions.Gold += 8 * units
	fractions.Timber += s.timberYield()
	if s.Resource == "stone" {
		fractions.Stone += 2 * s.workUnits()
	}
	s.Stores = s.Stores.add(Goods{Timber: fractions.Timber / 24, Stone: fractions.Stone / 24, Gold: fractions.Gold / 24})
	s.Shortage = grain < 0
	grain = max(0, grain)
	s.Stores.Grain = grain / 24
	s.Fractions = Goods{grain % 24, fractions.Timber % 24, fractions.Stone % 24, fractions.Gold % 24}
}

func (s *State) govern(at time.Time) {
	if s.Standing == "" {
		return
	}
	if s.Shortage {
		s.Waiting = "The governor is holding goods for subsistence during the grain shortage."
		return
	}
	if err := s.Fund(s.Standing, at); errors.Is(err, ErrStock) {
		s.Waiting = "The standing order is waiting for stock above the reserves."
	} else {
		s.Waiting = ""
	}
}

// Debit spends surplus civic goods while preserving the governor's reserves.
// Purchases and wagon dispatches share this ledger with construction.
func (s *State) Debit(cost Goods) error {
	if s.Ruins || (s.Shortage && (cost.Grain > 0 || cost.Timber > 0 || cost.Stone > 0)) || !s.Stores.funds(cost, s.Reserves) {
		return ErrStock
	}
	s.Stores = s.Stores.subtract(cost)
	s.Revision++
	return nil
}

func (s *State) Credit(delivery Goods) {
	s.Stores = s.Stores.add(delivery)
	s.Revision++
}
