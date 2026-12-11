package expedition

import (
	"math"
	"slices"
)

type TileKind string

const (
	Floor    TileKind = "floor"
	Boards   TileKind = "boards"
	Wall     TileKind = "wall"
	Water    TileKind = "water"
	Bridge   TileKind = "bridge"
	Crossing TileKind = "crossing"
	Stair    TileKind = "stair"
	Door     TileKind = "door"
	Rail     TileKind = "rail"
	Bollard  TileKind = "bollard"
	Bin      TileKind = "bin"
	Fixture  TileKind = "fixture"
)

type Tile struct {
	Kind           TileKind      `json:"kind"`
	Cost           int           `json:"cost"`
	Passable       bool          `json:"passable"`
	Opaque         bool          `json:"opaque"`
	Cover          bool          `json:"cover"`
	Exit           bool          `json:"exit"`
	Object         string        `json:"object,omitempty"`
	Remembered     bool          `json:"remembered,omitempty"`
	Trap           TrapCondition `json:"trap,omitempty"`
	TrapDifficulty int           `json:"trap_difficulty,omitempty"`
}

var (
	pinCell      = point(interaction(PinID).At)
	winchCell    = point(interaction(WinchID).At)
	lockerCell   = point(interaction(LockerID).At)
	loadingExits = []Point{{1, 7}, {1, 8}}
	galleryExits = []Point{{11, 1}, {12, 1}}
)

func TileAt(s State, p Point) Tile {
	if s.Signature != nil {
		return s.signatureTile(p)
	}
	if s.Duel {
		return duelTile(p)
	}
	if s.Orchard != nil {
		return s.orchardTile(p)
	}
	if tile, ok := s.inspectionTile(p); ok {
		return tile
	}
	if slices.Contains(loadingExits, p) {
		return Tile{Kind: Door, Cost: 1, Passable: true, Exit: true}
	}
	if slices.Contains(galleryExits, p) {
		return Tile{Kind: Stair, Cost: 1, Passable: true, Exit: true}
	}
	if p.X <= 1 || p.X >= Width || p.Y <= 1 || p.Y >= Height {
		return Tile{Kind: Wall, Opaque: true}
	}
	if p.Y == 5 || p.Y == 6 {
		switch {
		case p.X == 5:
			return Tile{Kind: Bridge, Cost: 1, Passable: true}
		case s.CrossingOpen && p.X >= 10 && p.X <= 12:
			return Tile{Kind: Crossing, Cost: 1, Passable: true}
		default:
			return Tile{Kind: Water}
		}
	}
	switch p {
	case pinCell:
		return Tile{Kind: Fixture, Cover: true, Object: PinID}
	case winchCell:
		return Tile{Kind: Fixture, Cover: true, Object: WinchID}
	case lockerCell:
		return Tile{Kind: Fixture, Cover: true, Object: LockerID}
	case Point{6, 7}:
		return Tile{Kind: Bollard, Cover: true}
	case Point{12, 9}, Point{13, 9}:
		return Tile{Kind: Bin, Cover: true}
	}
	if p.Y == 4 && (p.X == 2 || p.X == 3 || p.X >= 6 && p.X <= 9 || p.X >= 13) {
		return Tile{Kind: Rail, Passable: true, Cost: 1, Cover: true}
	}
	if p.Y <= 4 {
		return Tile{Kind: Boards, Passable: true, Cost: 1}
	}
	return Tile{Kind: Floor, Passable: true, Cost: 1}
}

var steps = [...]Point{{0, -1}, {-1, 0}, {1, 0}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}

func add(a, b Point) Point { return Point{a.X + b.X, a.Y + b.Y} }

func distance(a, b Point) int { return max(abs(a.X-b.X), abs(a.Y-b.Y)) }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}

func occupies(a Actor) bool {
	if a.Concealed || a.Escaped || a.Destroyed {
		return false
	}
	return a.Team == Party || a.HP > 0
}

func occupant(s State, p Point) *Actor {
	for i := range s.Actors {
		if s.Actors[i].At == p && occupies(s.Actors[i]) {
			return &s.Actors[i]
		}
	}
	return nil
}

func closedCorner(s State, from, to Point, sight bool) bool {
	if from.X == to.X || from.Y == to.Y {
		return false
	}
	first, second := TileAt(s, Point{from.X, to.Y}), TileAt(s, Point{to.X, from.Y})
	if sight {
		return first.Opaque && second.Opaque
	}
	return !first.Passable && !second.Passable
}

func stepCost(s State, from, to Point) int {
	tile := TileAt(s, to)
	if !tile.Passable || occupant(s, to) != nil || closedCorner(s, from, to, false) {
		return 0
	}
	return tile.Cost
}

func touch(s State, from, to Point) bool {
	return distance(from, to) <= 1 && !closedCorner(s, from, to, false)
}

// sightline follows tile centers and reports one non-stacking cover bonus.
func sightline(s State, from, to Point) (clear, cover bool) {
	return traceSight(s, from, to, false)
}

func traceSight(s State, from, to Point, seeSurface bool) (clear, cover bool) {
	dx, dy := abs(to.X-from.X), -abs(to.Y-from.Y)
	sx, sy := sign(to.X-from.X), sign(to.Y-from.Y)
	err := dx + dy
	cover = TileAt(s, to).Cover
	for from != to {
		prev := from
		next := 2 * err
		if next >= dy {
			err += dy
			from.X += sx
		}
		if next <= dx {
			err += dx
			from.Y += sy
		}
		tile := TileAt(s, from)
		if (tile.Opaque && (!seeSurface || from != to)) || closedCorner(s, prev, from, true) {
			return false, false
		}
		cover = cover || tile.Cover
	}
	return true, cover
}

type MovePreview struct {
	Steps []Point `json:"steps"`
	Cost  int     `json:"cost"`
}

type paths struct {
	origin Point
	costs  map[Point]int
	before map[Point]Point
}

const roomCostLimit = Width * Height * 2

func findPaths(s State, from Point, budget int) paths {
	p := paths{origin: from, costs: map[Point]int{from: 0}, before: make(map[Point]Point)}
	levels := make([][]Point, budget+1)
	levels[0] = append(levels[0], from)
	for spent := range levels {
		for _, at := range levels[spent] {
			if p.costs[at] != spent {
				continue
			}
			for _, direction := range steps {
				next := add(at, direction)
				cost := stepCost(s, at, next)
				paid := spent + cost
				if cost == 0 || paid > budget {
					continue
				}
				if prior, known := p.costs[next]; known && prior <= paid {
					continue
				}
				p.costs[next], p.before[next] = paid, at
				levels[paid] = append(levels[paid], next)
			}
		}
	}
	return p
}

func (p paths) to(at Point) (MovePreview, bool) {
	cost, exists := p.costs[at]
	if !exists {
		return MovePreview{}, false
	}
	var route []Point
	for at != p.origin {
		route = append(route, at)
		at = p.before[at]
	}
	slices.Reverse(route)
	return MovePreview{Steps: route, Cost: cost}, true
}

func PreviewMove(s State, at Point) (MovePreview, error) {
	return PreviewMoveFor(s, "", at)
}

func PreviewMoveFor(s State, rulerID string, at Point) (MovePreview, error) {
	if !s.ControlsActive(rulerID) {
		return MovePreview{}, illegal("only the ruler controlling the active figure can preview movement")
	}
	return previewMove(s, at)
}

func previewMove(s State, at Point) (MovePreview, error) {
	if s.Exploration != nil {
		return previewExploration(s, at)
	}
	actor, ok := s.Actor(s.Active)
	if s.Result != nil || !ok || actor.Condition() != Conscious || actor.Still || actor.Casting != nil || actor.AP <= 0 || at == actor.At {
		return MovePreview{}, illegal("the active adventurer cannot move")
	}
	path, found := findPaths(s, actor.At, actor.AP).to(at)
	if !found || s.Signature != nil && !s.knownSignatureRoute(path) {
		return MovePreview{}, illegal("no legal route fits the remaining action points")
	}
	return path, nil
}

// glimpse reports whether a straight ray from the middle of from reaches any
// part of square to. The first-person view casts rays the same way, so the
// battle grid reveals the floor and wall faces that view shows. Attacks keep
// the stricter center-to-center sightline.
func glimpse(s State, from, to Point) bool {
	if from == to {
		return true
	}
	ox, oy := float64(from.X)+.5, float64(from.Y)+.5
	if rayReaches(s, from, ox, oy, float64(to.X)+.5, float64(to.Y)+.5, to) {
		return true
	}
	// Sample just inside each edge so a sliver past a corner still counts.
	const samples, inset = 6, 0.02
	for i := range samples {
		f := inset + (1-2*inset)*float64(i)/float64(samples-1)
		for _, pt := range [...][2]float64{{f, inset}, {f, 1 - inset}, {inset, f}, {1 - inset, f}} {
			if rayReaches(s, from, ox, oy, float64(to.X)+pt[0], float64(to.Y)+pt[1], to) {
				return true
			}
		}
	}
	return false
}

// rayReaches walks every square the segment crosses, as a grid DDA, and
// stops at the first opaque square before the target.
func rayReaches(s State, cell Point, ox, oy, tx, ty float64, target Point) bool {
	rx, ry := tx-ox, ty-oy
	xStep, yStep := 1, 1
	xEdge, yEdge := float64(cell.X+1)-ox, float64(cell.Y+1)-oy
	if rx < 0 {
		xStep, xEdge = -1, ox-float64(cell.X)
	}
	if ry < 0 {
		yStep, yEdge = -1, oy-float64(cell.Y)
	}
	dx, dy := math.Inf(1), math.Inf(1)
	if rx != 0 {
		dx = 1 / math.Abs(rx)
	}
	if ry != 0 {
		dy = 1 / math.Abs(ry)
	}
	xNext, yNext := xEdge*dx, yEdge*dy
	for cell != target {
		if min(xNext, yNext) > 1 {
			return false
		}
		switch {
		case xNext < yNext:
			cell.X += xStep
			xNext += dx
		case yNext < xNext:
			cell.Y += yStep
			yNext += dy
		default:
			// Exactly through a grid corner: two opaque shoulders close it.
			if TileAt(s, Point{cell.X + xStep, cell.Y}).Opaque && TileAt(s, Point{cell.X, cell.Y + yStep}).Opaque {
				return false
			}
			cell.X += xStep
			cell.Y += yStep
			xNext += dx
			yNext += dy
		}
		if cell != target && TileAt(s, cell).Opaque {
			return false
		}
	}
	return true
}
