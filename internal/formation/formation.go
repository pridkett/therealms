// Package formation tracks persistent army units, routes and campaign upkeep.
package formation

import (
	"errors"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

var (
	ErrBarracks = errors.New("muster troops at an owned settlement with a completed barracks")
	ErrPasture  = errors.New("mounted scouts require a town with pasture")
	ErrUnit     = errors.New("choose one to six distinct available formations at the same hex")
	ErrOrders   = errors.New("that formation cannot follow the requested order")
	ErrSupplies = errors.New("the army needs campaign grain and current pay before marching")
	ErrRoute    = errors.New("the army needs a connected route from its current hex")
)

type Kind string

const (
	Spears Kind = "spears"
	Bows   Kind = "bows"
	Scouts Kind = "scouts"
)

type Definition struct {
	Kind      Kind       `json:"kind"`
	Name      string     `json:"name"`
	Figures   int        `json:"figures"`
	FigureHP  int        `json:"figure_hp"`
	Movement  int        `json:"tactical_movement"`
	Range     int        `json:"range"`
	Defense   int        `json:"defense"`
	RoadSpeed int        `json:"road_hexes_per_day"`
	Muster    town.Goods `json:"muster_cost"`
	Days      int        `json:"muster_days"`
}

var units = [...]Definition{
	{Spears, "Spearmen", 6, 4, 3, 1, 12, 2, town.Goods{Gold: 20, Grain: 2}, 1},
	{Bows, "Archers", 4, 3, 3, 6, 11, 2, town.Goods{Gold: 30, Timber: 2, Grain: 2}, 2},
	{Scouts, "Mounted scouts", 3, 5, 5, 1, 11, 3, town.Goods{Gold: 35, Grain: 3}, 2},
}

func Catalog() []Definition { return slices.Clone(units[:]) }

func Rules(kind Kind) (Definition, bool) {
	for _, unit := range units {
		if unit.Kind == kind {
			return unit, true
		}
	}
	return Definition{}, false
}

func (d Definition) MaxHP() int { return d.Figures * d.FigureHP }

type Unit struct {
	ID         string        `json:"id"`
	Kind       Kind          `json:"kind"`
	Name       string        `json:"name"`
	At         travel.Hex    `json:"at"`
	Group      string        `json:"group_id,omitempty"`
	HP         int           `json:"hp"`
	Marks      int           `json:"participation_marks"`
	PayOwed    int           `json:"pay_owed"`
	NextPay    time.Time     `json:"next_pay,omitempty"`
	Recovery   int           `json:"recovery_quarters,omitempty"`
	QuietSince time.Time     `json:"quiet_since,omitempty"`
	QuietTime  time.Duration `json:"partial_quiet_day,omitempty"`
	Ready      bool          `json:"mustered"`
	Lost       bool          `json:"lost"`
}

func (u Unit) Grade() string {
	switch {
	case u.Marks >= 8:
		return "veteran"
	case u.Marks >= 3:
		return "seasoned"
	default:
		return "fresh"
	}
}

// EffectiveHits applies the published two-step veteran advantage.
func (u Unit) EffectiveHits(hits int) int {
	switch u.Grade() {
	case "veteran":
		return hits * 2
	case "seasoned":
		return hits * 3 / 2
	default:
		return hits
	}
}

func (u Unit) Figures() int {
	rule, ok := Rules(u.Kind)
	if !ok {
		return 0
	}
	return (u.HP + rule.FigureHP - 1) / rule.FigureHP
}

func (u Unit) AttackMultiplier() float64 {
	switch u.Grade() {
	case "veteran":
		return 2
	case "seasoned":
		return 1.5
	default:
		return 1
	}
}

// Quiet keeps healing time when the army starts or stops campaigning.
func (u *Unit) Quiet(resting bool, at time.Time) {
	if !u.QuietSince.IsZero() {
		u.QuietTime += max(0, at.Sub(u.QuietSince))
		for u.QuietTime >= town.Day {
			u.Recover()
			u.QuietTime -= town.Day
		}
		u.QuietSince = time.Time{}
	}
	if resting {
		u.QuietSince = at
	}
}

// Recover adds one fourth of the nominal full strength per quiet day.
func (u *Unit) Recover() {
	def, _ := Rules(u.Kind)
	u.Recovery += def.MaxHP()
	u.HP = min(def.MaxHP(), u.HP+u.Recovery/4)
	u.Recovery %= 4
	if u.HP == def.MaxHP() {
		u.Recovery = 0
	}
}

type Task string

const (
	Garrison Task = "garrison"
	March    Task = "march"
	Escort   Task = "escort"
	Withdraw Task = "withdraw"
	Besiege  Task = "besiege"
)

type Group struct {
	Engagement     string        `json:"engagement,omitempty"`
	CompanyDefense bool          `json:"company_defense,omitempty"`
	ID             string        `json:"id"`
	Units          []string      `json:"units"`
	At             travel.Hex    `json:"at"`
	Task           Task          `json:"standing_order"`
	Wagon          string        `json:"escort_wagon_id,omitempty"`
	Grain          int           `json:"grain_train"`
	Short          bool          `json:"out_of_supply"`
	Route          []travel.Hex  `json:"route,omitempty"`
	Step           int           `json:"route_step"`
	NextMove       time.Time     `json:"next_crossing,omitempty"`
	NextRation     time.Time     `json:"next_ration,omitempty"`
	RationCredit   time.Duration `json:"partial_ration_day,omitempty"`
	FeedingSince   time.Time     `json:"campaign_started_at,omitempty"`
}

type State struct {
	Revision int64            `json:"revision"`
	Sequence int64            `json:"sequence"`
	Units    map[string]Unit  `json:"units"`
	Groups   map[string]Group `json:"groups"`
	Battles  map[string]bool  `json:"settled_battles"`
}

func Empty() State {
	return State{Units: map[string]Unit{}, Groups: map[string]Group{}, Battles: map[string]bool{}}
}

func (s State) Next() time.Time {
	var at time.Time
	for _, group := range s.Groups {
		at = earlier(at, group.NextMove)
		at = earlier(at, group.NextRation)
	}
	for _, unit := range s.Units {
		at = earlier(at, unit.NextPay)
	}
	return at
}

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

func (s *State) Company(id string, choices []string) (Group, error) {
	if len(choices) < 1 || len(choices) > 6 {
		return Group{}, ErrUnit
	}
	group := Group{ID: id, Task: Garrison, Units: slices.Clone(choices)}
	seen := make(map[string]bool)
	for i, id := range choices {
		u, exists := s.Units[id]
		if !exists || !u.Ready || u.Lost || u.Group != "" || seen[id] || i > 0 && u.At != group.At {
			return Group{}, ErrUnit
		}
		group.At, seen[id] = u.At, true
	}
	for _, id := range choices {
		u := s.Units[id]
		u.Group = group.ID
		s.Units[id] = u
	}
	s.Groups[group.ID] = group
	return group, nil
}

func (s State) CanMarch(group Group) bool {
	if group.Short || group.Grain < len(group.Units) {
		return false
	}
	for _, id := range group.Units {
		if s.Units[id].PayOwed > 0 {
			return false
		}
	}
	return true
}

func (s State) RoadSpeed(group Group) int {
	speed := 3
	for _, id := range group.Units {
		rule, _ := Rules(s.Units[id].Kind)
		speed = min(speed, rule.RoadSpeed)
	}
	return max(1, speed)
}

func (s *State) OrderMarch(group *Group, task Task, path []travel.Hex, now time.Time, region frontier.Region) error {
	if !group.NextMove.IsZero() && task != Withdraw || group.Task == Escort || group.Task == Besiege {
		return ErrOrders
	}
	if task != Withdraw && !s.CanMarch(*group) {
		return ErrSupplies
	}
	if len(path) < 2 || len(path) > 33 || path[0] != group.At {
		return ErrRoute
	}
	for i := 1; i < len(path); i++ {
		if !region.Adjacent(path[i-1], path[i]) {
			return ErrRoute
		}
	}
	group.Task, group.Route, group.Step = task, slices.Clone(path), 0
	group.NextMove = now.Add(s.travelTime(*group, region, path[0], path[1]))
	group.startFeeding(now)
	return nil
}

func (s State) travelTime(g Group, region frontier.Region, at, to travel.Hex) time.Duration {
	speed := s.RoadSpeed(g)
	if !region.At(at).Road || !region.At(to).Road {
		speed = 1
	}
	return town.Day / time.Duration(speed)
}

func (g *Group) startFeeding(at time.Time) {
	if g.FeedingSince.IsZero() {
		g.FeedingSince = at
		g.NextRation = at.Add(town.Day - g.RationCredit)
	}
}

func (g *Group) Pause(at time.Time) {
	if !g.FeedingSince.IsZero() {
		g.RationCredit = (g.RationCredit + at.Sub(g.FeedingSince)) % town.Day
	}
	g.Task, g.Wagon = Garrison, ""
	g.NextMove, g.NextRation, g.FeedingSince = time.Time{}, time.Time{}, time.Time{}
	g.Route, g.Step = nil, 0
}

func (g *Group) StartEscort(wagon string, at time.Time) {
	g.Task, g.Wagon = Escort, wagon
	g.startFeeding(at)
}

// Ration charges one elapsed day once. A spent train can move home on an
// explicit withdrawal order.
func (g *Group) Ration(at time.Time) {
	if !g.NextRation.Equal(at) {
		return
	}
	g.Grain = max(0, g.Grain-len(g.Units))
	g.Short = g.Grain < len(g.Units)
	g.RationCredit, g.FeedingSince = 0, at
	g.NextRation = at.Add(town.Day)
}

func (s *State) ShiftGroup(g *Group, to travel.Hex) {
	g.At = to
	for _, id := range g.Units {
		u := s.Units[id]
		u.At = to
		s.Units[id] = u
	}
}

func (s *State) Cross(g *Group, region frontier.Region, at time.Time) {
	if !g.NextMove.Equal(at) {
		return
	}
	g.Step++
	s.ShiftGroup(g, g.Route[g.Step])
	if g.Step == len(g.Route)-1 {
		g.Pause(at)
		return
	}
	g.NextMove = at.Add(s.travelTime(*g, region, g.At, g.Route[g.Step+1]))
}

type BattleLoss struct {
	Unit    string
	HP      int
	Engaged bool
}

// SettleBattle retains a surviving formation and grants one mark only once.
func (s *State) SettleBattle(id string, losses []BattleLoss) {
	if id == "" || s.Battles[id] {
		return
	}
	for _, loss := range losses {
		unit, ok := s.Units[loss.Unit]
		if !ok || unit.Lost || !unit.Ready {
			continue
		}
		unit.HP = min(unit.HP, max(0, loss.HP))
		unit.Lost = unit.HP == 0
		if unit.Lost {
			unit.NextPay = time.Time{}
			if group, ok := s.Groups[unit.Group]; ok {
				group.Units = slices.DeleteFunc(group.Units, func(id string) bool { return id == unit.ID })
				if len(group.Units) > 0 {
					s.Groups[group.ID] = group
				} else {
					delete(s.Groups, group.ID)
				}
			}
		} else if loss.Engaged {
			unit.Marks++
		}
		s.Units[unit.ID] = unit
	}
	s.Battles[id] = true
	s.Revision++
}
