// Package expedition resolves the Westgate pump-house encounter without a host,
// database, or clock. State and emitted events can be committed by an adapter.
package expedition

import (
	"errors"
	"fmt"
	"slices"
)

const (
	Width  = 16
	Height = 12
)

type Approach string

const (
	ApproachLoading Approach = "loading"
	ApproachGallery Approach = "gallery"
)

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Action string

const (
	Move       Action = "move"
	Attack     Action = "attack"
	Guard      Action = "guard"
	Defend     Action = "defend"
	EndTurn    Action = "end_turn"
	WedgeChain Action = "wedge_chain"
	FreePin    Action = "free_pin"
	TurnWinch  Action = "turn_winch"
	Escort     Action = "escort"
	OpenLocker Action = "open_locker"
	Cure       Action = "cure"
	Bind       Action = "bind"
	Bandage    Action = "bandage"
	Retreat    Action = "retreat"
	Leave      Action = "leave"
)

const (
	ChainID  = "chain"
	PinID    = "locking-pin"
	WinchID  = "winch"
	LockerID = "tool-locker"
)

type Command struct {
	Kind   Action `json:"kind"`
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	At     Point  `json:"at"`
}

type Event struct {
	Kind   string `json:"kind"`
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	At     Point  `json:"at"`
	Amount int    `json:"amount,omitempty"`
	Text   string `json:"text"`
	Cue    string `json:"cue,omitempty"`
}

type Team string

const (
	Party Team = "party"
	Crew  Team = "crew"
	Foes  Team = "foes"
)

type CrewStatus string

const (
	Waiting   CrewStatus = "waiting"
	Escorting CrewStatus = "escorting"
	Safe      CrewStatus = "safe"
	Lost      CrewStatus = "lost"
)

type Condition string

const (
	Conscious   Condition = "conscious"
	Unconscious Condition = "unconscious"
	Dying       Condition = "dying"
	Dead        Condition = "dead"
	Gone        Condition = "gone"
)

type Actor struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	Appearance int        `json:"appearance,omitempty"`
	Team       Team       `json:"team"`
	At         Point      `json:"at"`
	HP         int        `json:"hp"`
	MaxHP      int        `json:"max_hp"`
	Defense    int        `json:"defense"`
	AP         int        `json:"ap"`
	MaxAP      int        `json:"max_ap"`
	GuardAP    int        `json:"guard_ap,omitempty"`
	Defending  bool       `json:"defending,omitempty"`
	Bound      bool       `json:"bound,omitempty"`
	Still      bool       `json:"still,omitempty"`
	Cures      int        `json:"cures,omitempty"`
	Binds      int        `json:"binds,omitempty"`
	Concealed  bool       `json:"concealed,omitempty"`
	Escaped    bool       `json:"escaped,omitempty"`
	Destroyed  bool       `json:"destroyed,omitempty"`
	Stabilized bool       `json:"stabilized,omitempty"`
	Crew       CrewStatus `json:"crew,omitempty"`
}

func (a Actor) Condition() Condition {
	switch {
	case a.Destroyed:
		return Gone
	case a.HP > 0:
		return Conscious
	case a.Team != Party || a.HP <= -10:
		return Dead
	case a.HP == 0 || a.Stabilized:
		return Unconscious
	default:
		return Dying
	}
}

type Threat struct {
	Actor string `json:"actor"`
	At    Point  `json:"at"`
}

type Outcome string

const (
	Departed Outcome = "departed"
	Withdrew Outcome = "withdrew"
	Defeated Outcome = "defeated"
)

type Award struct {
	Actor     string `json:"actor"`
	CombatXP  int    `json:"combat_xp"`
	MissionXP int    `json:"mission_xp"`
}

type Item struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Holder string `json:"holder"`
}

type Result struct {
	Outcome       Outcome `json:"outcome"`
	CrewSaved     int     `json:"crew_saved"`
	CrewLost      int     `json:"crew_lost"`
	CrossingOpen  bool    `json:"crossing_open"`
	DrakeDefeated bool    `json:"drake_defeated"`
	FreightReady  bool    `json:"freight_ready"`
	Reprieved     string  `json:"reprieved,omitempty"`
	Awards        []Award `json:"awards"`
	Items         []Item  `json:"items"`
}

type State struct {
	Approach     Approach `json:"approach"`
	Actors       []Actor  `json:"actors"`
	Initiative   []string `json:"initiative"`
	Active       string   `json:"active,omitempty"`
	Round        int      `json:"round"`
	PinFreed     bool     `json:"pin_freed"`
	ChainWedged  bool     `json:"chain_wedged"`
	CrossingOpen bool     `json:"crossing_open"`
	LockerOpened bool     `json:"locker_opened"`
	Threat       *Threat  `json:"threat,omitempty"`
	Result       *Result  `json:"result,omitempty"`

	Seed          uint64 `json:"seed"`
	Turn          int    `json:"turn"`
	CombatXP      int    `json:"combat_xp"`
	LockerHolder  string `json:"locker_holder,omitempty"`
	SlingHolder   string `json:"sling_holder,omitempty"`
	DrakeCanShove bool   `json:"drake_can_shove"`
}

func (s State) Actor(id string) (Actor, bool) {
	for _, actor := range s.Actors {
		if actor.ID == id {
			return actor, true
		}
	}
	return Actor{}, false
}

// VisibleActors omits the submerged drake until it surfaces. A state snapshot
// is for storage. Adapters should use visible actors for terminal and MCP views.
func (s State) VisibleActors() []Actor {
	result := make([]Actor, 0, len(s.Actors))
	for _, actor := range s.Actors {
		if !actor.Concealed {
			result = append(result, actor)
		}
	}
	return result
}

var ErrIllegal = errors.New("illegal expedition action")

func illegal(because string) error { return fmt.Errorf("%w: %s", ErrIllegal, because) }

type battle struct {
	state  State
	events []Event
}

func (b *battle) actor(id string) *Actor {
	for i := range b.state.Actors {
		if b.state.Actors[i].ID == id {
			return &b.state.Actors[i]
		}
	}
	return nil
}

func (b *battle) emit(kind string, actor, target string, at Point, amount int, text, cue string) {
	b.events = append(b.events, Event{kind, actor, target, at, amount, text, cue})
}

// roll uses SplitMix64. Its one-word state is persisted with combat, so replay
// on the same committed snapshot reproduces the same rolls and consequences.
func (b *battle) roll(sides int) int {
	b.state.Seed += 0x9e3779b97f4a7c15
	value := b.state.Seed
	value = (value ^ (value >> 30)) * 0xbf58476d1ce4e5b9
	value = (value ^ (value >> 27)) * 0x94d049bb133111eb
	value ^= value >> 31
	return int(value%uint64(sides)) + 1
}

type initiativeRoll struct {
	actor    string
	total    int
	dex      int
	tiebreak int
}

func New(approach Approach, partySize int, seed uint64) (State, error) {
	if approach != ApproachLoading && approach != ApproachGallery {
		return State{}, illegal("choose the loading doors or gallery stairs")
	}
	if partySize < 1 || partySize > 4 {
		return State{}, illegal("the starting expedition accepts one to four novices")
	}

	s := State{Approach: approach, Seed: seed, Turn: -1, Round: 1, DrakeCanShove: true}
	heroes := []Actor{
		{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, MaxHP: 12, Defense: 16, MaxAP: 8},
		{ID: "thief", Name: "Ilen", Kind: "thief", Team: Party, HP: 8, MaxHP: 8, Defense: 13, MaxAP: 8},
		{ID: "cleric", Name: "Mara", Kind: "cleric", Team: Party, HP: 10, MaxHP: 10, Defense: 15, MaxAP: 8, Cures: 2},
		{ID: "wizard", Name: "Tovin", Kind: "wizard", Team: Party, HP: 7, MaxHP: 7, Defense: 11, MaxAP: 8, Binds: 1},
	}
	positions := []Point{{3, 7}, {3, 8}, {2, 7}, {2, 8}}
	if approach == ApproachGallery {
		positions = []Point{{11, 3}, {12, 3}, {11, 2}, {12, 2}}
	}
	for i := range partySize {
		heroes[i].At = positions[i]
		s.Actors = append(s.Actors, heroes[i])
	}
	s.Actors = append(s.Actors,
		Actor{ID: "mooring-drake", Name: "Mooring drake", Kind: "drake", Team: Foes,
			At: Point{8, 7}, HP: 18, MaxHP: 18, Defense: 12, MaxAP: 6,
			Concealed: approach == ApproachGallery && partySize <= 2},
		Actor{ID: "reed-slinger", Name: "Reed slinger", Kind: "slinger", Appearance: int(seed & 1), Team: Foes,
			At: Point{7, 3}, HP: 5, MaxHP: 5, Defense: 11, MaxAP: 6},
		Actor{ID: "engineer-1", Name: "Rilla", Kind: "engineer", Team: Crew,
			At: Point{12, 8}, HP: 6, MaxHP: 6, Defense: 10, MaxAP: 3, Crew: Waiting},
		Actor{ID: "engineer-2", Name: "Bram", Kind: "engineer", Team: Crew,
			At: Point{13, 8}, HP: 6, MaxHP: 6, Defense: 10, MaxAP: 3, Crew: Waiting},
	)

	b := battle{state: s}
	order := make([]initiativeRoll, 0, len(s.Actors))
	for _, a := range s.Actors {
		dex := dexterity(a.Kind)
		order = append(order, initiativeRoll{a.ID, b.roll(20) + dex, dex, b.roll(20)})
	}
	slices.SortStableFunc(order, func(a, b initiativeRoll) int {
		if a.total != b.total {
			return b.total - a.total
		}
		if a.dex != b.dex {
			return b.dex - a.dex
		}
		return b.tiebreak - a.tiebreak
	})
	for _, entry := range order {
		b.state.Initiative = append(b.state.Initiative, entry.actor)
	}
	b.advance()
	return b.state, nil
}

func dexterity(kind string) int {
	switch kind {
	case "thief", "slinger":
		return 3
	case "wizard":
		return 2
	case "fighter", "drake":
		return 1
	default:
		return 0
	}
}
