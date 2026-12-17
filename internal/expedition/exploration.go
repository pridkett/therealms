package expedition

import (
	"fmt"
	"maps"
	"slices"
)

const explorationSightRange = 3

type Exploration struct {
	Seen      map[int]Tile `json:"seen"`
	Searching bool         `json:"searching,omitempty"`
	Elapsed   int          `json:"elapsed,omitempty"`
}

func tileIndex(p Point) int { return (p.Y-1)*Width + p.X - 1 }

func validSquare(p Point) bool { return p.X >= 1 && p.X <= Width && p.Y >= 1 && p.Y <= Height }

func (s State) ObservedTile(p Point) Tile {
	if !validSquare(p) {
		return Tile{}
	}
	if s.Signature != nil {
		return s.signatureObservedTile(p)
	}
	if s.Exploration == nil {
		if s.Inspection != nil && p == inspectionRack {
			if !s.Inspection.Observed && !s.explorationSight(p) {
				return Tile{}
			}
			tile := TileAt(s, p)
			tile.Remembered = !s.explorationSight(p)
			return tile
		}
		return TileAt(s, p)
	}
	if s.explorationSight(p) {
		return TileAt(s, p)
	}
	tile := s.Exploration.Seen[tileIndex(p)]
	tile.Remembered = tile.Kind != ""
	return tile
}

func (s State) explorationSight(p Point) bool {
	for _, scout := range s.Actors {
		if scout.Team != Party || scout.Escaped || scout.Condition() != Conscious || distance(scout.At, p) > explorationSightRange {
			continue
		}
		if glimpse(s, scout.At, p) {
			return true
		}
	}
	return false
}

func (b *battle) beginExploration() {
	b.state.Exploration = &Exploration{Seen: make(map[int]Tile)}
	b.state.Inspection = &InspectionRoom{Trap: &TrapState{Physical: NewInspectionTrap()}}
	b.state.Round = 0
	for _, hero := range b.state.Actors {
		if hero.Team == Party && hero.Condition() == Conscious {
			b.state.Active = hero.ID
			break
		}
	}
	b.observeExploration()
}

func (b *battle) observeExploration() {
	b.checkForInspectionTrap()
	for y := 1; y <= Height; y++ {
		for x := 1; x <= Width; x++ {
			p := Point{x, y}
			if b.state.explorationSight(p) {
				b.state.Exploration.Seen[tileIndex(p)] = TileAt(b.state, p)
			}
		}
	}
	b.observeInspectionRack()
}

func (b *battle) observeInspectionRack() {
	if b.state.Inspection != nil && !b.state.Inspection.Observed && b.state.explorationSight(inspectionRack) {
		observed := *b.state.Inspection
		observed.Observed = true
		b.state.Inspection = &observed
	}
}

func previewExploration(s State, at Point) (MovePreview, error) {
	lead, _ := s.Actor(s.Active)
	if !validSquare(at) || distance(lead.At, at) != 1 {
		return MovePreview{}, illegal("explore one adjacent square at a time")
	}
	if cost := stepCost(s, lead.At, at); cost > 0 {
		if s.Exploration.Searching {
			cost *= 2
		}
		return MovePreview{Steps: []Point{at}, Cost: cost}, nil
	}
	return MovePreview{}, illegal("the company cannot cross that square")
}

func explorationActions(s State) []Command {
	lead, ok := s.Actor(s.Active)
	if s.Result != nil || !ok {
		return nil
	}
	actions := []Command{{Kind: SearchMode, Actor: lead.ID, Cost: new(0)}}
	for _, delta := range steps {
		p := add(lead.At, delta)
		if step, err := previewExploration(s, p); err == nil {
			actions = append(actions, Command{Kind: Move, Cost: new(step.Cost), Actor: lead.ID, At: p})
		}
	}
	if at, err := s.checkDoor(lead, InspectionDoorID); err == nil {
		actions = append(actions, Command{Kind: OpenDoor, Cost: new(1), Actor: lead.ID, Target: InspectionDoorID, At: at})
	}
	for _, member := range s.Actors {
		if s.canDisarmInspection(lead, member, InspectionRackID) {
			actions = append(actions, Command{Kind: DisarmTrap, Cost: new(1), Actor: member.ID, Target: InspectionRackID, At: inspectionRack})
		}
	}
	if exit, ok := reachableExit(s, lead); ok {
		actions = append(actions, Command{Kind: Retreat, Cost: new(0), Actor: lead.ID, At: exit})
	}
	return actions
}

func applyExploration(s State, command Command) (State, []Event, error) {
	lead, ok := s.Actor(s.Active)
	if !ok || command.Kind != DisarmTrap && command.Actor != "" && command.Actor != lead.ID {
		return s, nil, illegal("only the lead adventurer can direct the company")
	}
	b := battle{state: s}
	b.state.Actors = slices.Clone(s.Actors)
	distinguishNames(b.state.Actors)
	exploration := *s.Exploration
	exploration.Seen = maps.Clone(exploration.Seen)
	b.state.Exploration = &exploration
	switch command.Kind {
	case SearchMode:
		exploration.Searching = !exploration.Searching
		message := "Search mode is off."
		if exploration.Searching {
			message = "Search mode is on. Each step costs 2 movement."
		}
		b.emit("search_mode", lead.ID, "", lead.At, 0, message, "")
	case DisarmTrap:
		actor := b.actor(command.Actor)
		if actor == nil || !s.canDisarmInspection(lead, *actor, command.Target) {
			return s, nil, illegal("choose a conscious company member and a known trap beside the company")
		}
		b.disarmInspectionTrap(actor)
		b.advanceExploration(1)
	case OpenDoor:
		if _, err := s.checkDoor(lead, command.Target); err != nil {
			return s, nil, err
		}
		b.openInspectionDoor(lead.ID)
		b.advanceExploration(1)
	case Retreat:
		exit, ok := reachableExit(s, lead)
		if !ok {
			return s, nil, illegal("return to the loading doors or gallery stairs to withdraw")
		}
		for i := range b.state.Actors {
			if b.state.Actors[i].Team == Party {
				b.state.Actors[i].Escaped = true
			}
		}
		b.emit("retreat", lead.ID, "", exit, 0, "The company returns outside the pump house.", "")
		b.finish(Withdrew)
	case Move:
		path, err := previewExploration(s, command.At)
		if err != nil {
			return s, nil, err
		}
		// The march keeps each follower on the actual square just vacated by
		// the previous adventurer so the tactical grid inherits their places.
		b.actor(lead.ID).At = command.At
		next := lead.At
		for i, member := range s.Actors {
			if member.Team == Party && member.ID != lead.ID {
				b.state.Actors[i].At = next
				next = member.At
			}
		}
		b.emit("explore_step", lead.ID, "", command.At, path.Cost, fmt.Sprintf("%s leads the company forward.", lead.Name), "")
		b.stepOnInspectionTrap(b.actor(lead.ID), command.At)
		b.advanceExploration(path.Cost)
	default:
		return s, nil, illegal("choose a square to explore or withdraw at an entrance")
	}
	return b.applied(s)
}

func (b *battle) advanceExploration(cost int) {
	exploration := b.state.Exploration
	const galleryPatrolInterval = 3
	before := exploration.Elapsed
	exploration.Elapsed += cost
	if before/galleryPatrolInterval != exploration.Elapsed/galleryPatrolInterval {
		b.stepGalleryPatrol()
	}
	b.replaceFallenScout()
	if b.state.Result != nil {
		return
	}
	b.observeExploration()
	for _, foe := range b.state.Actors {
		if foe.Team != Foes || foe.Concealed || !b.state.explorationSight(foe.At) {
			continue
		}
		b.state.Exploration = nil
		b.state.Round = 1
		b.emit("first_contact", b.state.Active, foe.ID, foe.At, 0, "Contact in the pump house. Roll initiative.", "notification")
		b.rollInitiative()
		b.advance()
		return
	}
}

func (b *battle) stepGalleryPatrol() {
	guard := b.actor("reed-slinger")
	if guard == nil || guard.Concealed || guard.Condition() != Conscious {
		return
	}
	west, east := Point{X: 7, Y: 3}, Point{X: 8, Y: 3}
	to := west
	if guard.At == west {
		to = east
	}
	if stepCost(b.state, guard.At, to) > 0 {
		guard.At = to
	}
}
