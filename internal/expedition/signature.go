package expedition

import (
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

const (
	MoveBookcase    Action = "move_bookcase"
	RecoverLedger   Action = "recover_ledger"
	LowerPortcullis Action = "lower_portcullis"
)

var tideLedger = Point{14, 7}

// SignatureState holds server-side room details. A collapsed troll does not
// advertise its revival in an observed actor, action, or receipt.
type SignatureState struct {
	Site         string `json:"site"`
	Changed      bool   `json:"changed,omitempty"`
	Ledger       bool   `json:"ledger,omitempty"`
	RevivalRound int    `json:"revival_round,omitempty"`
	Revived      bool   `json:"revived,omitempty"`
	Seen         []Tile `json:"known_tiles"`
}

func NewSignature(site string, approach Approach, company []founder.Hero, samples int, seed uint64) (State, error) {
	layout, ok := signatureLayoutFor(site)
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
	state := State{Signature: &SignatureState{Site: site, Seen: make([]Tile, Width*Height)},
		Approach: approach, PackNamespace: "signature-encounters", PackVersion: SignatureVersion,
		Seed: seed, Turn: -1, Round: 1}
	for i, hero := range heroes {
		hero.At = positions[i]
		state.Actors = append(state.Actors, hero)
	}
	state.Actors = append(state.Actors, layout.foes...)
	state.Actors = append(state.Actors, layout.crew...)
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
	layout, _ := signatureLayoutFor(s.Signature.Site)
	if at.X < 1 || at.X > Width || at.Y < 1 || at.Y > Height {
		return Tile{Kind: Wall, Opaque: true}
	}
	if slices.Contains(layout.exits[:], at) {
		return Tile{Kind: Door, Cost: 1, Passable: true, Exit: true}
	}
	if at == layout.fixture {
		return Tile{Kind: Boards, Passable: true, Cost: 1, Object: layout.object}
	}
	if at == layout.toggle && s.Signature.Changed {
		if layout.ID == FerrySite {
			return Tile{Kind: Wall, Object: "lowered-portcullis", Opaque: true}
		}
		return Tile{Kind: Floor, Passable: true, Cost: 1}
	}
	if layout.ID == LibrarySite && at == tideLedger && !s.Signature.Ledger {
		return Tile{Kind: Floor, Passable: true, Cost: 1, Object: "tide-ledger"}
	}
	switch layout.terrain[at.Y-1][at.X-1] {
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
	layout, _ := signatureLayoutFor(s.Site)
	at, target := layout.fixture, layout.object
	if cmd.Kind == RecoverLedger {
		if s.Site != LibrarySite || s.Ledger {
			return intent{}, illegal("the tide ledger is unavailable here")
		}
		at, target = tideLedger, "tide-ledger"
	} else if cmd.Kind != layout.feature || s.Changed {
		return intent{}, illegal("the fixture is unavailable here")
	}
	if cmd.Target != target || actor.AP < 3 || !touch(b.state, actor.At, at) {
		return intent{}, illegal("stand beside the fixture with three action points")
	}
	if cmd.Kind == LowerPortcullis && occupant(b.state, layout.toggle) != nil {
		return intent{}, illegal("the portcullis cannot close on a figure")
	}
	return intent{at: at, cost: 3}, nil
}

func (b *battle) operateSignature(actor *Actor, action Action, at Point) {
	s := b.state.Signature
	switch action {
	case MoveBookcase:
		s.Changed = true
		b.emit("bookcase_moved", actor.ID, "rolling-bookcase", at, 0,
			"The bookcase rolls aside. A clear sightline opens into the archive.", "locking-pin")
	case RecoverLedger:
		s.Ledger = true
		b.emit("ledger_recovered", actor.ID, "tide-ledger", at, 0, "The tide ledger is in your hands.", "notification")
	case LowerPortcullis:
		s.Changed = true
		b.emit("portcullis_lowered", actor.ID, "portcullis-lever", at, 0,
			"The portcullis drops. Anyone still east of the gate must use the lower passage.", "locking-pin")
	}
}

func (b *battle) signatureFall(actor *Actor) {
	if b.state.Signature == nil || actor.Kind != "vat-troll" {
		return
	}
	if !b.state.Signature.Revived {
		b.state.Signature.RevivalRound = b.state.Round + 1
	}
	b.emit("troll_fell", actor.ID, "", actor.At, 0, "The vat troll collapses.", "hit")
}

func (b *battle) signatureRise(actor *Actor) bool {
	s := b.state.Signature
	if s == nil || actor.Kind != "vat-troll" || s.RevivalRound == 0 || b.state.Round < s.RevivalRound {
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
	actor.Name = "Vat troll (risen)"
	b.emit("troll_rose", actor.ID, "", actor.At, 0,
		"The vat troll you cut down drags itself back up out of the sludge, its wounds knitting shut. "+
			"It is the same beast, and it is on its feet again.", "chain-strain")
	if !b.state.signatureSight(actor.At) {
		// Out of sight, the company still hears it get up.
		b.emit("troll_stirs", "", "", Point{}, 0,
			"Somewhere in the smoke, something heavy hauls itself out of a vat. The troll you felled is moving again.", "chain-strain")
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
				b.damage(actor.ID, target, 5, fmt.Sprintf("Dragon breath burns %s for 5.", target.Name))
			}
		}
		if !hit {
			b.emit("dragon_breath_missed", actor.ID, "", area.At, 0, "The fire rolls past the deep recesses.", "gate-rush")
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
			"The dragon draws a breath. Deep window recesses lie outside the threatened band.", "chain-strain")
	}
}
