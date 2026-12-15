package frontier

import (
	"math"

	"github.com/pridkett/therealms/internal/travel"
)

// wilds grows the land past the edge of the authored map. Two smooth noise
// fields, height and wetness, sampled at each hex's true position give ranges,
// valleys, woods and fens wider than one hex. The seed makes each world's
// wilds its own; the same seed always grows the same land.
func (r Region) wilds(at travel.Hex) Tile {
	x, y := hexCentre(at)
	height := r.fractal(x, y, 1)
	wet := r.fractal(x, y, 2)
	// Near the authored map the land carries on from its edge: the fells keep
	// rising, the sea stays deep, and the woods thin out over a few hexes.
	if edge, distance, ok := March.edge(at); ok && distance < wildsBlend {
		t := float64(distance) / wildsBlend
		edgeHeight, edgeWet := terrainClimate(edge)
		height = edgeHeight + (height-edgeHeight)*t
		wet = edgeWet + (wet-edgeWet)*t
	}
	tile := Tile{At: at, Passable: true}
	switch {
	case height > 0.70:
		tile.Terrain, tile.Passable = "mountain", false
	case height < 0.24:
		tile.Terrain, tile.Passable, tile.Water = "water", false, true
	case height > 0.58:
		tile.Terrain, tile.Resource = "hills", "stone"
	case wet > 0.62 && height < 0.36:
		tile.Terrain = "wetland"
	case wet > 0.56:
		tile.Terrain, tile.Resource = "woods", "timber"
	case wet < 0.46:
		tile.Terrain, tile.Resource = "farmland", "grain"
		// Springs and wells: about a third of open fields have water.
		tile.Water = r.value(at)%3 == 0
	default:
		tile.Terrain = "plains"
	}
	return tile
}

// wildsBlend is how many hexes the authored edge reaches into the wilds.
const wildsBlend = 16

// terrainClimate is the height and wetness that grow a kind of ground.
func terrainClimate(terrain string) (height, wet float64) {
	switch terrain {
	case "mountain":
		return 0.82, 0.5
	case "hills":
		return 0.63, 0.5
	case "water":
		return 0.1, 0.5
	case "woods":
		return 0.45, 0.6
	case "wetland":
		return 0.3, 0.7
	case "farmland":
		return 0.45, 0.4
	default:
		return 0.45, 0.5
	}
}

// hexCentre places a flat-top hex in units of one row height.
func hexCentre(at travel.Hex) (x, y float64) {
	return float64(at.Q) * 36 / 42, float64(at.R) + float64(at.Q)/2
}

// fractal is value noise in [0,1] with three octaves. Features span roughly
// six to twelve hexes.
func (r Region) fractal(x, y float64, layer uint64) float64 {
	total, weight, scale := 0.0, 0.0, 18.0
	for octave := range uint64(3) {
		amplitude := 1 / float64(int(1)<<octave)
		total += amplitude * r.smooth(x/scale, y/scale, layer*16+octave)
		weight += amplitude
		scale /= 2
	}
	return total / weight
}

func (r Region) smooth(x, y float64, layer uint64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	corner := func(dx, dy int) float64 {
		at := travel.Hex{Q: int(x0) + dx, R: int(y0) + dy}
		value := r.value(at) ^ (layer * 0xa0761d6478bd642f)
		value = (value ^ (value >> 29)) * 0xbf58476d1ce4e5b9
		return float64(value>>11) / float64(1<<53)
	}
	top := corner(0, 0) + (corner(1, 0)-corner(0, 0))*fx
	bottom := corner(0, 1) + (corner(1, 1)-corner(0, 1))*fx
	return top + (bottom-top)*fy
}
