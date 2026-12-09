package expedition

import (
	"fmt"
	"maps"
	"slices"
)

const explorationSightRange = 3

type Exploration struct {
	Seen map[int]Tile `json:"seen"`
}

func tileIndex(p Point) int { return (p.Y-1)*Width + p.X - 1 }

func validSquare(p Point) bool { return p.X >= 1 && p.X <= Width && p.Y >= 1 && p.Y <= Height }

func (s State) ObservedTile(p Point) Tile {
	if !validSquare(p) {
		return Tile{}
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
		if clear, _ := traceSight(s, scout.At, p, true); clear {
			return true
		}
	}
	return false
}

func (b *battle) beginExploration() {
	b.state.Exploration = &Exploration{Seen: make(map[int]Tile)}
	b.state.Inspection = &InspectionRoom{}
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
		return MovePreview{Steps: []Point{at}, Cost: cost}, nil
	}
	return MovePreview{}, illegal("the company cannot cross that square")
}

func explorationActions(s State) []Command {
	lead, ok := s.Actor(s.Active)
	if s.Result != nil || !ok {
		return nil
	}
	var actions []Command
	for _, delta := range steps {
		p := add(lead.At, delta)
		if _, err := previewExploration(s, p); err == nil {
			actions = append(actions, Command{Kind: Move, Actor: lead.ID, At: p})
		}
	}
	if at, err := s.checkDoor(lead, InspectionDoorID); err == nil {
		actions = append(actions, Command{Kind: OpenDoor, Actor: lead.ID, Target: InspectionDoorID, At: at})
	}
	if exit, ok := reachableExit(s, lead); ok {
		actions = append(actions, Command{Kind: Retreat, Actor: lead.ID, At: exit})
	}
	return actions
}

func applyExploration(s State, command Command) (State, []Event, error) {
	lead, ok := s.Actor(s.Active)
	if !ok || command.Actor != "" && command.Actor != lead.ID {
		return s, nil, illegal("only the lead adventurer can direct the company")
	}
	b := battle{state: s}
	b.state.Actors = slices.Clone(s.Actors)
	switch command.Kind {
	case OpenDoor:
		if _, err := s.checkDoor(lead, command.Target); err != nil {
			return s, nil, err
		}
		b.openInspectionDoor(lead.ID)
		b.state.Exploration = &Exploration{Seen: maps.Clone(s.Exploration.Seen)}
		b.observeExploration()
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
		b.state.Exploration = &Exploration{Seen: maps.Clone(s.Exploration.Seen)}
		b.observeExploration()
		for _, foe := range b.state.Actors {
			if foe.Team == Foes && !foe.Concealed && b.state.explorationSight(foe.At) {
				b.state.Exploration = nil
				b.state.Round = 1
				b.emit("first_contact", lead.ID, foe.ID, foe.At, 0, "Contact in the pump house. Roll initiative.", "notification")
				b.rollInitiative()
				b.advance()
				break
			}
		}
	default:
		return s, nil, illegal("choose a square to explore or withdraw at an entrance")
	}
	return b.applied(s)
}
