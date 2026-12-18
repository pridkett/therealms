// Package expedition resolves the Westgate pump-house encounter without a host,
// database, or clock. State and emitted events can be committed by an adapter.
package expedition

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/founder"
)

const (
	Width  = 16
	Height = 12
)

type Approach string

const (
	ApproachLoading Approach = "loading"
	ApproachGallery Approach = "gallery"
	ApproachToll    Approach = "toll"
)

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Action string

const (
	Move        Action = "move"
	Attack      Action = "attack"
	FlamingShot Action = "flaming_shot"
	Guard       Action = "guard"
	Defend      Action = "defend"
	EndTurn     Action = "end_turn"
	Delay       Action = "delay"
	WedgeChain  Action = "wedge_chain"
	FreePin     Action = "free_pin"
	TurnWinch   Action = "turn_winch"
	TestLever   Action = "test_inspection_lever"
	Escort      Action = "escort"
	OpenLocker  Action = "open_locker"
	Cure        Action = "cure"
	Bind        Action = "bind"
	Bandage     Action = "bandage"
	Retreat     Action = "retreat"
	Leave       Action = "leave"
)

const (
	ChainID  = "chain"
	PinID    = "locking-pin"
	WinchID  = "winch"
	LockerID = "tool-locker"
)

type Command struct {
	// Cost and Range are quotes. Apply checks both against the current state.
	Range  int    `json:"range,omitempty"`
	Cost   *int   `json:"cost,omitempty"`
	Kind   Action `json:"kind"`
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	At     Point  `json:"at,omitempty"`
	Spell  Spell  `json:"spell,omitempty"`
}

type Event struct {
	Kind   string `json:"kind"`
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	At     Point  `json:"at"`
	Amount int    `json:"amount,omitempty"`
	Text   string `json:"text"`
	// Title marks a moment the player should stop and read.
	Title string      `json:"title,omitempty"`
	Cue   string      `json:"cue,omitempty"`
	Check *SkillCheck `json:"check,omitempty"`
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

type Condition = founder.Condition

const (
	Conscious   = founder.Conscious
	Unconscious = founder.Unconscious
	Dying       = founder.Dying
	Dead        = founder.Dead
	Gone        = founder.Gone
)

type Actor struct {
	Definition string       `json:"definition,omitempty"`
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Kind       string       `json:"kind"`
	Motive     string       `json:"motive,omitempty"`
	Morale     string       `json:"morale,omitempty"`
	Appearance int          `json:"appearance,omitempty"`
	Carried    *CarriedItem `json:"carried_item,omitempty"`
	Team       Team         `json:"team"`
	At         Point        `json:"at"`
	HP         int          `json:"hp"`
	MaxHP      int          `json:"max_hp"`
	Defense    int          `json:"defense"`
	AP         int          `json:"ap"`
	MaxAP      int          `json:"max_ap"`
	Perception int          `json:"passive_perception,omitempty"`
	GuardAP    int          `json:"guard_ap,omitempty"`
	Defending  bool         `json:"defending,omitempty"`
	Bound      bool         `json:"bound,omitempty"`
	Still      bool         `json:"still,omitempty"`
	Cures      int          `json:"cures,omitempty"`
	Binds      int          `json:"binds,omitempty"`
	Concealed  bool         `json:"concealed,omitempty"`
	Escaped    bool         `json:"escaped,omitempty"`
	Destroyed  bool         `json:"destroyed,omitempty"`
	Stabilized bool         `json:"stabilized,omitempty"`
	Crew       CrewStatus   `json:"crew,omitempty"`

	Founder *FounderLoadout `json:"founder,omitempty"`
	// Figure draws a person who is not a founder from the founders' parts.
	Figure     *content.Figure `json:"figure,omitempty"`
	Ammunition int             `json:"ammunition,omitempty"`
	Kindled    bool            `json:"kindled,omitempty"`
	DuelSide   Team            `json:"duel_side,omitempty"`
	RulerID    string          `json:"ruler_id,omitempty"`
	HeroID     string          `json:"hero_id,omitempty"`

	Spells       []SpellUse     `json:"spells,omitempty"`
	Casting      *Casting       `json:"casting,omitempty"`
	Control      *ControlEffect `json:"control,omitempty"`
	SpellPenalty int            `json:"spell_penalty,omitempty"`
}

func (a Actor) Condition() Condition {
	if a.Team != Party && a.HP <= 0 && !a.Destroyed {
		return Dead
	}
	return founder.Injury(a.HP, a.Stabilized, a.Destroyed)
}

type Threat struct {
	Kind  string  `json:"kind,omitempty"`
	Cells []Point `json:"cells,omitempty"`
	Actor string  `json:"actor"`
	At    Point   `json:"at"`
}

type Outcome string

const (
	Departed Outcome = "departed"
	Withdrew Outcome = "withdrew"
	Defeated Outcome = "defeated"
)

type Award struct {
	Actor        string              `json:"actor"`
	CombatXP     int                 `json:"combat_xp"`
	MissionXP    int                 `json:"mission_xp"`
	CombatShare  *founder.Experience `json:"exact_combat_xp,omitempty"`
	MissionShare *founder.Experience `json:"exact_mission_xp,omitempty"`
}

type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Holder   string `json:"holder"`
	Instance string `json:"instance,omitempty"`
	Seed     int64  `json:"appearance_seed,omitempty"`
}

type Result struct {
	Outcome   Outcome     `json:"outcome"`
	Duel      *DuelResult `json:"duel,omitempty"`
	CrewSaved int         `json:"crew_saved"`
	CrewLost  int         `json:"crew_lost"`
	// Rescued and Lost name the people a rescue saved or failed to save.
	Rescued   []string `json:"rescued,omitempty"`
	Lost      []string `json:"lost,omitempty"`
	FoesSlain bool     `json:"foes_slain,omitempty"`
	// Headline and Story tell a signature encounter's ending in the words
	// of the pack it was started from.
	Headline      string   `json:"headline,omitempty"`
	Story         []string `json:"story,omitempty"`
	CrossingOpen  bool     `json:"crossing_open"`
	DrakeDefeated bool     `json:"drake_defeated"`
	FreightReady  bool     `json:"freight_ready"`
	HarvestReady  bool     `json:"harvest_ready,omitempty"`
	Reprieved     string   `json:"reprieved,omitempty"`
	Awards        []Award  `json:"awards"`
	Items         []Item   `json:"items"`
}

type State struct {
	Duel          bool `json:"duel,omitempty"`
	content       *content.Pack
	ParleyClosed  bool            `json:"parley_closed,omitempty"`
	PackNamespace string          `json:"pack_namespace,omitempty"`
	PackVersion   string          `json:"pack_version,omitempty"`
	ArtRevision   string          `json:"art_revision,omitempty"`
	Approach      Approach        `json:"approach"`
	Actors        []Actor         `json:"actors"`
	Initiative    []string        `json:"initiative"`
	Active        string          `json:"active,omitempty"`
	Round         int             `json:"round"`
	PinFreed      bool            `json:"pin_freed"`
	ChainWedged   bool            `json:"chain_wedged"`
	CrossingOpen  bool            `json:"crossing_open"`
	LockerOpened  bool            `json:"locker_opened"`
	Threat        *Threat         `json:"threat,omitempty"`
	Result        *Result         `json:"result,omitempty"`
	Areas         []SpellArea     `json:"areas,omitempty"`
	Participants  []Participant   `json:"participants,omitempty"`
	ReliefCrew    bool            `json:"relief_crew,omitempty"`
	LeverTested   bool            `json:"lever_tested,omitempty"`
	Exploration   *Exploration    `json:"exploration,omitempty"`
	Inspection    *InspectionRoom `json:"inspection_room,omitempty"`
	Signature     *SignatureState `json:"signature,omitempty"`
	Orchard       *OrchardState   `json:"orchard,omitempty"`

	InitiativeRolls []InitiativeRoll `json:"initiative_rolls,omitempty"`
	// EarlyTurns records actors who already took their activation for this round.
	EarlyTurns    []string `json:"early_turns,omitempty"`
	DeferredTurns []string `json:"deferred_turns,omitempty"`

	Seed          uint64 `json:"seed"`
	Turn          int    `json:"turn"`
	CombatXP      int    `json:"combat_xp"`
	LockerHolder  string `json:"locker_holder,omitempty"`
	BorneRewards  []Item `json:"pending_carried_rewards,omitempty"`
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
		if s.Signature != nil && actor.Team == Crew && actor.Escaped {
			continue // Evacuated crew have no position on the map.
		}
		if !actor.Concealed && (s.Exploration == nil || actor.Team == Party || s.explorationSight(actor.At)) &&
			(s.Signature == nil || actor.Team == Party || s.signatureSight(actor.At)) {
			if actor.Control != nil {
				effect := *actor.Control
				actor.Control = &effect
			}
			if actor.Casting != nil {
				visible := *actor.Casting
				visible.Waiting = nil
				actor.Casting = &visible
			}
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
	err    error
}

func (b *battle) applied(before State) (State, []Event, error) {
	if b.err != nil {
		return before, nil, b.err
	}
	b.rememberSignatureTerrain()
	return b.state, b.events, nil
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
	b.events = append(b.events, Event{Kind: kind, Actor: actor, Target: target, At: at, Amount: amount, Text: text, Cue: cue})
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

func New(approach Approach, partySize int, seed uint64, override ...content.Pack) (State, error) {
	return newSample(approach, partySize, seed, false, override...)
}

func Explore(approach Approach, partySize int, seed uint64, override ...content.Pack) (State, error) {
	return newSample(approach, partySize, seed, true, override...)
}

func newSample(approach Approach, partySize int, seed uint64, exploring bool, override ...content.Pack) (State, error) {
	heroes := sampleCompany()
	if partySize < 1 || partySize > len(heroes) {
		return State{}, illegal("the starting expedition accepts one to four novices")
	}
	return newEncounterMode(approach, heroes[:partySize], seed, exploring, override...)
}

func sampleCompany() []Actor {
	return []Actor{
		{ID: "fighter", Name: "Ida", Kind: "fighter", Team: Party, HP: 12, MaxHP: 12, Defense: 16, MaxAP: 8},
		{ID: "thief", Name: "Ilen", Kind: "thief", Team: Party, HP: 8, MaxHP: 8, Defense: 13, MaxAP: 8, Perception: 13},
		{ID: "cleric", Name: "Mara", Kind: "cleric", Team: Party, HP: 10, MaxHP: 10, Defense: 15, MaxAP: 8, Cures: 2},
		{ID: "wizard", Name: "Tovin", Kind: "wizard", Team: Party, HP: 7, MaxHP: 7, Defense: 11, MaxAP: 8, Binds: 1,
			Spells: []SpellUse{{Fireball, 1}, {StinkingCloud, 1}, {GatheringFlame, 2}}},
	}
}

func newEncounter(approach Approach, heroes []Actor, seed uint64, override ...content.Pack) (State, error) {
	return newEncounterMode(approach, heroes, seed, false, override...)
}

func newEncounterMode(approach Approach, heroes []Actor, seed uint64, exploring bool, override ...content.Pack) (State, error) {
	if approach != ApproachLoading && approach != ApproachGallery && approach != ApproachToll {
		return State{}, illegal("choose the loading doors, gallery stairs or toll approach")
	}
	positions := approachPositions(approach)
	if len(heroes) < 1 || len(heroes) > len(positions) {
		return State{}, illegal("the encounter accepts one to six adventurers")
	}
	deployed := make([]Actor, 0, len(heroes))
	for i, hero := range heroes {
		hero.At = positions[i]
		deployed = append(deployed, hero)
	}
	return deployedEncounter(approach, deployed, nil, seed, exploring, override...)
}

func deployedEncounter(approach Approach, heroes []Actor, participants []Participant, seed uint64, exploring bool, override ...content.Pack) (State, error) {
	var pack content.Pack
	switch len(override) {
	case 0:
		var err error
		pack, err = pumpHouse()
		if err != nil {
			return State{}, err
		}
	case 1:
		pack = override[0]
	default:
		return State{}, fmt.Errorf("expected one content pack per encounter")
	}
	s := State{
		Approach: approach, Seed: seed, Turn: -1, Round: 1, DrakeCanShove: true,
		PackNamespace: pack.Namespace, PackVersion: pack.Version,
	}
	if !IsBuiltinContent(pack.Namespace, pack.Version) {
		s.content = &pack
	}
	s.Actors = append(s.Actors, heroes...)
	s.Participants = participants
	conscious, support := westgateOpposition(heroes)
	drake := wildActor(pack, "mooring-drake", "mooring-drake", "", "drake", Foes, Point{8, 7})
	drake.Concealed = approach == ApproachGallery && conscious <= 2
	slinger := wildActor(pack, "reed-slinger", "reed-slinger", "", "slinger", Foes, Point{7, 3})
	slinger.Appearance = int(seed & 1)
	rilla := wildActor(pack, "engineer", "engineer-1", "Rilla", "engineer", Crew, Point{12, 8})
	bram := wildActor(pack, "engineer", "engineer-2", "Bram", "engineer", Crew, Point{13, 8})
	rilla.Crew, bram.Crew = Waiting, Waiting
	if approach == ApproachToll {
		collectorAt := Point{X: 10, Y: 3}
		collector := wildActor(pack, "toll-collector", "toll-collector", "", "collector", Foes, collectorAt)
		return tollEncounter(s, collector, rilla, bram)
	}
	s.Actors = append(s.Actors, drake, slinger)
	if support > 0 {
		second := wildActor(pack, "reed-slinger", "reed-slinger-2", "", "slinger", Foes, Point{14, 3})
		second.Appearance = slinger.Appearance ^ 1
		second.Carried = &CarriedItem{ID: founder.LamplightersBow, Name: "Lamplighter's bow"}
		s.Actors = append(s.Actors, second)
	}
	if support == 3 {
		west := wildActor(pack, "silt-runner", "silt-runner-west", "", "runner", Foes, Point{6, 10})
		north := wildActor(pack, "silt-runner", "silt-runner-north", "", "runner", Foes, Point{9, 2})
		s.Actors = append(s.Actors, west, north)
	}
	s.Actors = append(s.Actors, rilla, bram)
	distinguishNames(s.Actors)

	b := battle{state: s}
	if exploring {
		b.beginExploration()
		return b.state, nil
	}
	b.rollInitiative()
	b.advance()
	if b.err != nil {
		return State{}, b.err
	}
	return b.state, nil
}

// DistinguishNames resolves namesakes after the worker installs a local cast.
func (s *State) DistinguishNames() { distinguishNames(s.Actors) }

// Actors are deployed in marching order before local characters. Keep
// the first name and qualify namesakes without changing saved hero sheets.
func distinguishNames(actors []Actor) {
	used := make(map[string]bool)
	for i := range actors {
		a := &actors[i]
		if a.Team != Party && used[strings.ToLower(a.Name)] {
			a.Name = "NPC " + a.Name
		}
		name := a.Name
		for n := 2; used[strings.ToLower(a.Name)]; n++ {
			a.Name = fmt.Sprintf("%s (%d)", name, n)
		}
		used[strings.ToLower(a.Name)] = true
	}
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
