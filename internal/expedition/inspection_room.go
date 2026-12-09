package expedition

const (
	OpenDoor         Action = "open_door"
	InspectionDoorID        = "inspection-door"
	InspectionRackID        = "inspection-rack"
)

var (
	inspectionDoor = Point{X: 3, Y: 10}
	inspectionRack = Point{X: 3, Y: 11}
)

type InspectionRoom struct {
	Open     bool       `json:"open"`
	Observed bool       `json:"observed"`
	Trap     *TrapState `json:"trap,omitempty"`
}

func (s State) inspectionTile(at Point) (Tile, bool) {
	if s.Inspection == nil {
		return Tile{}, false
	}
	switch at {
	case inspectionDoor:
		return Tile{Kind: Door, Object: InspectionDoorID, Passable: s.Inspection.Open,
			Opaque: !s.Inspection.Open, Cost: 1, Cover: !s.Inspection.Open}, true
	case inspectionRack:
		tile := Tile{Kind: Floor, Object: InspectionRackID, Passable: true, Cost: 1}
		if s.Inspection.Trap != nil && s.Inspection.Trap.Found {
			trap := s.Inspection.Trap.Physical
			tile.Trap, tile.TrapDifficulty = trap.Condition, trap.Difficulty
		}
		return tile, true
	case Point{X: 2, Y: 10}, Point{X: 4, Y: 10}, Point{X: 2, Y: 11}, Point{X: 4, Y: 11}:
		return Tile{Kind: Wall, Opaque: true}, true
	default:
		return Tile{}, false
	}
}

func (s State) checkDoor(actor Actor, target string) (Point, error) {
	if s.Inspection == nil || target != InspectionDoorID || s.Inspection.Open ||
		!touch(s, actor.At, inspectionDoor) || !s.explorationSight(inspectionDoor) {
		return Point{}, illegal("choose a visible closed door beside the company")
	}
	return inspectionDoor, nil
}

func (b *battle) openInspectionDoor(actor string) {
	opened := *b.state.Inspection
	opened.Open = true
	b.state.Inspection = &opened
	b.emit("door_opened", actor, InspectionDoorID, inspectionDoor, 0, "The inspection-room door swings inward.", "locking-pin")
}
