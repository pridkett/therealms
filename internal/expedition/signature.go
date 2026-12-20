package expedition

import (
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

const (
	MoveBookcase    Action = "move_bookcase"
	RecoverLedger   Action = "recover_ledger"
	LowerPortcullis Action = "lower_portcullis"
)

// SignatureState holds server-side room details. A collapsed troll does not
// advertise its revival in an observed actor, action, or receipt.
type SignatureState struct {
	Site         string `json:"site"`
	Changed      bool   `json:"changed,omitempty"`
	Ledger       bool   `json:"ledger,omitempty"`
	RevivalRound int    `json:"revival_round,omitempty"`
	Revived      bool   `json:"revived,omitempty"`
	Seen         []Tile `json:"known_tiles"`
	// Layout is the site as its pack described it when the company entered.
	Layout *SignatureLayout `json:"layout,omitempty"`
}

// NewSignature starts a site from the shipped pack.
func NewSignature(site string, approach Approach, company []founder.Hero, samples int, seed uint64) (State, error) {
	pack, err := BuiltinSignatures()
	if err != nil {
		return State{}, err
	}
	return NewSignatureFrom(pack, site, approach, company, samples, seed)
}

// NewSignatureFrom starts a site from an installed pack. The encounter keeps
// its own copy of the site.
func NewSignatureFrom(pack SignaturePack, site string, approach Approach, company []founder.Hero, samples int, seed uint64) (State, error) {
	layout, ok := pack.layout(site)
	if !ok || approach != SignatureNorth && approach != SignatureSouth {
		return State{}, illegal("choose a signature encounter and one of its two entrances")
	}
	var heroes []Actor
	if len(company) > 0 {
		var err error
		heroes, err = companyActors(company)
		if err != nil {
			return State{}, err
		}
	} else {
		if samples == 0 {
			samples = 1
		}
		defaults := sampleCompany()
		if samples < 1 || samples > len(defaults) {
			return State{}, illegal("choose one to four sample adventurers")
		}
		heroes = defaults[:samples]
	}
	positions := signaturePositions(approach)
	state := State{Signature: &SignatureState{Site: site, Seen: make([]Tile, Width*Height), Layout: &layout},
		Approach: approach, PackNamespace: SignatureNamespace, PackVersion: pack.Version,
		Seed: seed, Turn: -1, Round: 1}
	for i, hero := range heroes {
		hero.At = positions[i]
		state.Actors = append(state.Actors, hero)
	}
	crew, foes := layout.actors()
	state.Actors = append(state.Actors, foes...)
	state.Actors = append(state.Actors, crew...)
	spaceEntrance(state, len(heroes))
	distinguishNames(state.Actors)
	b := battle{state: state}
	b.rollInitiative()
	b.advance()
	b.rememberSignatureTerrain()
	if b.err != nil {
		return State{}, b.err
	}
	return b.state, nil
}

func signaturePositions(approach Approach) [founder.MaxHeroes]Point {
	if approach == SignatureNorth {
		return [...]Point{{3, 3}, {3, 2}, {2, 3}, {2, 2}, {3, 4}, {2, 4}}
	}
	return [...]Point{{3, 10}, {3, 11}, {2, 10}, {2, 11}, {3, 9}, {2, 9}}
}

func (s State) signatureTile(at Point) Tile {
	layout := s.Signature.layout()
	if at.X < 1 || at.X > Width || at.Y < 1 || at.Y > Height {
		return Tile{Kind: Wall, Opaque: true}
	}
	if slices.Contains(layout.Exits[:], at) {
		return Tile{Kind: Door, Cost: 1, Passable: true, Exit: true}
	}
	if f := layout.Fixture; f != nil && f.Feature == MoveBookcase {
		// The bookcase stands in the gap in the shelves. Rolled aside, it
		// rests on the square beside the gap, where it gives cover.
		switch {
		case at == f.Toggle && !s.Signature.Changed:
			return Tile{Kind: Wall, Object: f.Object, Opaque: true}
		case at == f.Toggle:
			return Tile{Kind: Floor, Passable: true, Cost: 1}
		case at == f.At && s.Signature.Changed:
			return Tile{Kind: Boards, Passable: true, Cost: 1, Cover: true, Object: f.Object + "-moved"}
		case at == f.At:
			return Tile{Kind: Boards, Passable: true, Cost: 1}
		}
	}
	if f := layout.Fixture; f != nil && at == f.At {
		return Tile{Kind: Boards, Passable: true, Cost: 1, Object: f.Object}
	}
	if f := layout.Fixture; f != nil && at == f.Toggle && s.Signature.Changed {
		if f.Feature == LowerPortcullis {
			return Tile{Kind: Wall, Object: "lowered-portcullis", Opaque: true}
		}
		return Tile{Kind: Floor, Passable: true, Cost: 1}
	}
	if layout.Ledger != nil && at == *layout.Ledger && !s.Signature.Ledger {
		return Tile{Kind: Floor, Passable: true, Cost: 1, Object: "tide-ledger"}
	}
	switch layout.Terrain[at.Y-1][at.X-1] {
	case '#':
		return Tile{Kind: Wall, Opaque: true}
	case ',':
		return Tile{Kind: Boards, Passable: true, Cost: 1, Cover: true}
	case 'r':
		return Tile{Kind: Rail, Passable: true, Cost: 1, Cover: true, Object: "window-recess"}
	default:
		return Tile{Kind: Floor, Passable: true, Cost: 1}
	}
}

func (s State) signatureSight(at Point) bool {
	for _, actor := range s.Actors {
		if actor.Team == Party && !actor.Escaped && actor.Condition() == Conscious && distance(at, actor.At) <= 8 {
			if glimpse(s, actor.At, at) {
				return true
			}
		}
	}
	return false
}

func (b *battle) rememberSignatureTerrain() {
	if b.state.Signature == nil {
		return
	}
	for y := 1; y <= Height; y++ {
		for x := 1; x <= Width; x++ {
			at := Point{x, y}
			if b.state.signatureSight(at) {
				b.state.Signature.Seen[tileIndex(at)] = TileAt(b.state, at)
			}
		}
	}
}

func (s State) signatureObservedTile(at Point) Tile {
	if s.signatureSight(at) {
		return TileAt(s, at)
	}
	known := s.Signature.Seen[tileIndex(at)]
	known.Remembered = known.Kind != ""
	return known
}

func (s State) knownSignatureRoute(path MovePreview) bool {
	for _, step := range path.Steps {
		if !s.signatureObservedTile(step).Passable {
			return false
		}
	}
	return true
}

func (s State) EncounterThreat() *Threat {
	if s.Signature == nil || s.Threat == nil {
		return s.Threat
	}
	visible := *s.Threat
	visible.Cells = nil
	for _, cell := range s.Threat.Cells {
		if s.signatureSight(cell) {
			visible.Cells = append(visible.Cells, cell)
		}
	}
	if len(visible.Cells) == 0 {
		return nil
	}
	if actor, found := s.Actor(visible.Actor); found && !s.signatureSight(actor.At) {
		visible.Actor = ""
	}
	return &visible
}

func SignatureEvents(before, after State, events []Event) []Event {
	var visible []Event
	for _, event := range events {
		actor, actorFound := after.Actor(event.Actor)
		target, targetFound := after.Actor(event.Target)
		if actorFound && actor.Team != Party && !before.signatureSight(event.At) && !after.signatureSight(event.At) {
			continue
		}
		if targetFound && target.Team != Party && !before.signatureSight(target.At) && !after.signatureSight(target.At) {
			continue
		}
		visible = append(visible, event)
	}
	return visible
}

func (b *battle) signatureIntent(actor *Actor, cmd Command) (intent, error) {
	if b.state.Signature == nil {
		return intent{}, illegal("this room has no such fixture")
	}
	s := b.state.Signature
	layout := s.layout()
	var at Point
	var target string
	if cmd.Kind == RecoverLedger {
		if layout.Ledger == nil || s.Ledger {
			return intent{}, illegal("the tide ledger is unavailable here")
		}
		at, target = *layout.Ledger, "tide-ledger"
	} else if cmd.Kind == LowerPortcullis && layout.Fixture != nil && layout.Fixture.Feature == cmd.Kind && s.Changed {
		return intent{}, illegal("the portcullis is already lowered and cannot be raised")
	} else if layout.Fixture == nil || cmd.Kind != layout.Fixture.Feature || s.Changed {
		return intent{}, illegal("the fixture is unavailable here")
	} else {
		at, target = layout.Fixture.At, layout.Fixture.Object
		if cmd.Kind == MoveBookcase {
			// Stand beside the bookcase itself, in its gap in the shelves.
			at = layout.Fixture.Toggle
		}
	}
	if cmd.Target != target || !touch(b.state, actor.At, at) {
		return intent{}, illegal("move closer and stand beside the fixture")
	}
	if actor.AP < 3 {
		return intent{}, illegal("the fixture requires three action points")
	}
	if cmd.Kind == LowerPortcullis && occupant(b.state, layout.Fixture.Toggle) != nil {
		return intent{}, illegal("the portcullis cannot close on a figure")
	}
	return intent{at: at, cost: 3}, nil
}

// PortcullisHint uses the same eligibility check as the order itself.
func (s State) PortcullisHint() string {
	if s.Signature == nil {
		return ""
	}
	f := s.Signature.layout().Fixture
	if f == nil || f.Feature != LowerPortcullis || s.signatureObservedTile(f.At).Object != f.Object {
		return ""
	}
	b := battle{state: s}
	actor := b.actor(s.Active)
	if actor == nil {
		return "There is no active hero."
	}
	if _, err := b.check(actor, Command{Kind: f.Feature, Target: f.Object}); err != nil {
		return err.Error()
	}
	return ""
}

func (b *battle) operateSignature(actor *Actor, action Action, at Point) {
	s := b.state.Signature
	layout := s.layout()
	switch action {
	case MoveBookcase:
		s.Changed = true
		b.emit("bookcase_moved", actor.ID, layout.Fixture.Object, at, 0, layout.say("fixture_used", actor.Name), "locking-pin")
	case RecoverLedger:
		s.Ledger = true
		b.emit("ledger_recovered", actor.ID, "tide-ledger", at, 0, layout.say("ledger_recovered", actor.Name), "notification")
	case LowerPortcullis:
		s.Changed = true
		b.emit("portcullis_lowered", actor.ID, layout.Fixture.Object, at, 0, layout.say("fixture_used", actor.Name), "locking-pin")
	}
}

func (b *battle) signatureFall(actor *Actor) {
	if b.state.Signature == nil || !b.state.Signature.layout().has(actor.ID, RisesOnce) {
		return
	}
	if !b.state.Signature.Revived {
		b.state.Signature.RevivalRound = b.state.Round + 1
	}
	b.emit("troll_fell", actor.ID, "", actor.At, 0, b.state.Signature.layout().say("rise_fell", actor.Name), "hit")
}

func (b *battle) signatureRise(actor *Actor) bool {
	s := b.state.Signature
	if s == nil || !s.layout().has(actor.ID, RisesOnce) || s.RevivalRound == 0 || b.state.Round < s.RevivalRound {
		return false
	}
	if occupant(b.state, actor.At) != nil {
		for _, delta := range steps {
			cell := add(actor.At, delta)
			if stepCost(b.state, actor.At, cell) != 0 {
				actor.At = cell
				break
			}
		}
		if occupant(b.state, actor.At) != nil {
			return false
		}
	}
	s.Revived, s.RevivalRound = true, 0
	actor.HP = actor.MaxHP
	layout := s.layout()
	actor.Name = layout.say("risen_name", actor.Name)
	b.emit("troll_rose", actor.ID, "", actor.At, 0, layout.say("rise", actor.Name), "chain-strain")
	b.events[len(b.events)-1].Title = layout.say("rise_title", actor.Name)
	if !b.state.signatureSight(actor.At) {
		// Out of sight, the company still hears it get up.
		b.emit("troll_stirs", "", "", Point{}, 0, layout.say("rise_heard", actor.Name), "chain-strain")
		b.events[len(b.events)-1].Title = layout.say("rise_heard_title", actor.Name)
	}
	return true
}

func (b *battle) dragonBreath(actor *Actor) {
	if b.state.Threat != nil && b.state.Threat.Actor == actor.ID {
		area := b.state.Threat
		b.state.Threat = nil
		hit := false
		for i := range b.state.Actors {
			target := &b.state.Actors[i]
			if target.Team != Foes && target.Condition() == Conscious && !target.Escaped && slices.Contains(area.Cells, target.At) {
				hit = true
				b.damage(actor.ID, target, 5, b.state.Signature.layout().say("breath_hit", target.Name))
			}
		}
		if !hit {
			b.emit("dragon_breath_missed", actor.ID, "", area.At, 0, b.state.Signature.layout().say("breath_missed", actor.Name), "gate-rush")
		}
		return
	}
	target := b.enemyTarget(actor)
	if target == nil {
		return
	}
	var cells []Point
	for y := max(2, target.At.Y-1); y <= min(Height-1, target.At.Y+1); y++ {
		for x := 2; x < actor.At.X; x++ {
			at := Point{x, y}
			tile := TileAt(b.state, at)
			if clear, _ := sightline(b.state, actor.At, at); clear && tile.Passable && tile.Object != "window-recess" {
				cells = append(cells, at)
			}
		}
	}
	if len(cells) > 0 {
		b.state.Threat = &Threat{Actor: actor.ID, At: target.At, Kind: "dragon-breath", Cells: cells}
		b.emit("dragon_breath_windup", actor.ID, target.ID, target.At, 0,
			b.state.Signature.layout().say("breath_windup", target.Name), "chain-strain")
	}
}
