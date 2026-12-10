package frontier

import "github.com/pridkett/therealms/internal/travel"

// Ground groups the visual terrain swatches without changing movement rules.
type Ground uint8

const (
	Meadow Ground = iota
	Fields
	Hills
	Marsh
	Forest
	Mountains
	OpenWater
)

// Landscape gives a surveyed hex its native edge connections. The six bits
// follow the flat-top atlas clockwise from north: N, NE, SE, S, SW, NW.
// A set bit can continue under fog; it does not survey the neighboring hex.
type Landscape struct {
	Join  uint8 `json:"join,omitempty"`
	River uint8 `json:"river,omitempty"`
}

// landscapeDirections uses the atlas order. Movement keeps its own facing order.
var landscapeDirections = [...]travel.Hex{{R: -1}, {Q: 1, R: -1}, {Q: 1}, {R: 1}, {Q: -1, R: 1}, {Q: -1}}

func (t Tile) Ground() Ground {
	if t.Landmark == "River bend" {
		return Marsh
	}
	switch t.Terrain {
	case "farmland":
		return Fields
	case "hills":
		return Hills
	case "wetland":
		return Marsh
	case "woods":
		return Forest
	case "mountain":
		return Mountains
	case "water", "ocean", "river":
		return OpenWater
	default:
		return Meadow
	}
}

func (r Region) Landscape(tile Tile) Landscape {
	view := Landscape{River: westgateChannel[tile.At]}
	ground := tile.Ground()
	for i, direction := range landscapeDirections {
		at := travel.Hex{Q: tile.At.Q + direction.Q, R: tile.At.R + direction.R}
		if r.At(at).Ground() == ground {
			view.Join |= 1 << i
		}
	}
	return view
}

// The channel runs from the northern springs through Reedbank and past the
// Westgate works to the lower marshes. It follows the campaign's existing
// crossings. These map features leave passability and movement prices intact.
var westgateChannel = channelEdges([]travel.Hex{
	{Q: 1, R: -5}, {Q: 1, R: -4}, {Q: 2, R: -4}, {Q: 3, R: -4}, {Q: 3, R: -3},
	{Q: 3, R: -2}, {Q: 2, R: -1}, {Q: 2}, {Q: 2, R: 1}, {Q: 3, R: 1}, {Q: 4, R: 1},
	{Q: 4, R: 2}, {Q: 5, R: 2}, {Q: 5, R: 3}, {Q: 6, R: 3}, {Q: 6, R: 4},
	{Q: 7, R: 4}, {Q: 7, R: 5}, {Q: 8, R: 5},
})

func channelEdges(course []travel.Hex) map[travel.Hex]uint8 {
	edges := make(map[travel.Hex]uint8, len(course))
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		delta := travel.Hex{Q: to.Q - from.Q, R: to.R - from.R}
		for edge, direction := range landscapeDirections {
			if direction == delta {
				edges[from] |= 1 << edge
				edges[to] |= 1 << ((edge + 3) % 6)
				break
			}
		}
	}
	return edges
}
