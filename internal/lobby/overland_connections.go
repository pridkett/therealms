package lobby

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/bits"
	"sync"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
)

type terrainMix struct {
	ground, feature uint8
}

type connectionStyle struct {
	ground, feature int
	reach, mouth    float64
}

var connectionStyles = [...]connectionStyle{
	frontier.Meadow:    {ground: overlandTurfSwatch},
	frontier.Fields:    {overlandTurfSwatch, overlandCropsSwatch, 33, 14},
	frontier.Hills:     {overlandTurfSwatch, int(frontier.Hills)*overlandVariants + 1, 33, 15},
	frontier.Marsh:     {overlandTurfSwatch, int(frontier.Marsh)*overlandVariants + 1, 35, 13},
	frontier.Forest:    {overlandTurfSwatch, overlandCanopySwatch, 36, 15},
	frontier.Mountains: {overlandTurfSwatch, overlandRockSwatch, 38, 12},
	frontier.OpenWater: {ground: int(frontier.OpenWater)*overlandVariants + 1},
}

type terrainConnections struct {
	edgeBands [len(connectionStyles)][6][]terrainMix
	ground    sync.Map
	channel   sync.Map
}

type hexSide struct {
	from   image.Point
	dx, dy float64
	length float64
}

func (c *terrainConnections) init(a *regionalAtlas) {
	for i := range c.edgeBands {
		for edge := range c.edgeBands[i] {
			c.edgeBands[i][edge] = make([]terrainMix, a.size.X*a.size.Y)
		}
	}
	sides := [6]hexSide{}
	for i, from := range a.polygon {
		delta := a.polygon[(i+1)%len(a.polygon)].Sub(from)
		length := math.Hypot(float64(delta.X), float64(delta.Y))
		sides[i] = hexSide{from, float64(delta.X) / length, float64(delta.Y) / length, length}
	}
	for y := 0; y < a.size.Y; y++ {
		for x := 0; x < a.size.X; x++ {
			if a.mask.AlphaAt(x, y).A == 0 {
				continue
			}
			c.sampleBands(image.Pt(x, y), y*a.size.X+x, sides)
		}
	}
}

func (c *terrainConnections) sampleBands(point image.Point, index int, sides [6]hexSide) {
	var depth, along [6]float64
	for i, side := range sides {
		relative := point.Sub(side.from)
		x, y := float64(relative.X), float64(relative.Y)
		depth[i] = max(0, y*side.dx-x*side.dy)
		along[i] = x*side.dx + y*side.dy - side.length/2
	}
	for i, inward := range depth {
		// Blend the edge onto a shared ground texture. Keep the ridge or
		// canopy inside the other five sides, so only matching edges join.
		ground := landscapeOpacity(16, inward)
		clearance := 6.0
		for j, distance := range depth {
			if i != j {
				clearance = min(clearance, distance)
			}
		}
		for kind, style := range connectionStyles {
			feature := uint8(0)
			if style.reach > 0 && inward < style.reach {
				progress := inward / style.reach
				width := style.mouth + progress*10
				taper := float64(landscapeOpacity(style.reach, max(0, inward-10))) / 255
				crossSection := landscapeOpacity(width, max(0, math.Abs(along[i])-3))
				feature = uint8(math.Round(float64(crossSection) * taper * clearance / 6))
			}
			c.edgeBands[kind][i][index] = terrainMix{ground, feature}
		}
	}
}

// The smooth falloff prevents a ridge, canopy, or river bank from reading
// as a hard diagonal stripe when it tapers into the painted terrain.
func landscapeOpacity(width, distance float64) uint8 {
	t := max(0, 1-distance/width)
	return uint8(math.Round(255 * t * t * (3 - 2*t)))
}

type groundConnection struct {
	kind  frontier.Ground
	edges uint8
}

func (c *terrainConnections) groundMask(key groundConnection) []terrainMix {
	if found, ok := c.ground.Load(key); ok {
		return found.([]terrainMix)
	}
	edges := c.edgeBands[key.kind]
	combined := make([]terrainMix, len(edges[0]))
	for i, edge := range edges {
		if key.edges&(1<<i) == 0 {
			continue
		}
		for j, mix := range edge {
			combined[j].ground = max(combined[j].ground, mix.ground)
			combined[j].feature = max(combined[j].feature, mix.feature)
		}
	}
	c.ground.Store(key, combined)
	return combined
}

func (a *regionalAtlas) paintGround(dst *image.NRGBA, box image.Rectangle, tile frontier.Tile, artwork int, edges uint8) {
	base := a.terrain[artwork]
	if edges == 0 {
		draw.DrawMask(dst, box, base, image.Point{}, a.mask, image.Point{}, draw.Over)
		return
	}
	kind := tile.Ground()
	style := connectionStyles[kind]
	band := a.connections.groundMask(groundConnection{kind, edges})
	at := overlandTileOffset(tile.At)
	area := box.Intersect(dst.Bounds()).Sub(box.Min)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if a.mask.AlphaAt(x, y).A == 0 {
				continue
			}
			pos := at.Add(image.Pt(x, y))
			mix := band[y*a.size.X+x]
			ink := base.NRGBAAt(x, y)
			if mix.ground != 0 {
				ink = mixLandscape(ink, landscapeSample(a.terrain[style.ground], pos), mix.ground)
			}
			if mix.feature != 0 {
				// Civic skylines stay legible while nearby terrain meets their
				// tile at the same edge as any other known hex.
				if artwork >= overlandTownSwatch {
					mix.feature = uint8(uint16(mix.feature) * uint16(mix.ground) / 255)
				}
				ink = mixLandscape(ink, landscapeSample(a.terrain[style.feature], pos), mix.feature)
			}
			dst.SetNRGBA(box.Min.X+x, box.Min.Y+y, ink)
		}
	}
}

func overlandTileOffset(at travel.Hex) image.Point {
	return image.Pt(at.Q*overlandStrideX, (at.Q+2*at.R)*overlandStrideY/2)
}

func landscapeSample(texture *image.NRGBA, at image.Point) color.NRGBA {
	// Reflected copies meet without a jump at the texture boundary. Sampling
	// in world space gives opposite sides of every hex edge the same texel.
	wrap := func(v, size int) int {
		v = v % (size * 2)
		if v < 0 {
			v += size * 2
		}
		return min(v, 2*size-1-v)
	}
	return texture.NRGBAAt(wrap(at.X, texture.Rect.Dx()), wrap(at.Y, texture.Rect.Dy()))
}

func mixLandscape(a, b color.NRGBA, weight uint8) color.NRGBA {
	mix := func(x, y uint8) uint8 {
		return uint8((uint16(x)*uint16(255-weight) + uint16(y)*uint16(weight) + 127) / 255)
	}
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

type channelConnection struct {
	edges uint8
	bend  int
}

func (a *regionalAtlas) channelMask(key channelConnection) []terrainMix {
	if found, ok := a.connections.channel.Load(key); ok {
		return found.([]terrainMix)
	}
	bank := make([]terrainMix, a.size.X*a.size.Y)
	pool := 0.0
	if bits.OnesCount8(key.edges) == 1 {
		pool = 3
	}
	for _, edge := range a.Edges {
		if key.edges&(1<<edge.Index) == 0 {
			continue
		}
		direction := image.Pt(edge.Delta[0], edge.Delta[1]).Mul(overlandTileScale / 2)
		// Square the local bend's falloff so the curve approaches the
		// boundary in the same direction as its neighbor.
		for step := 0; step <= 36; step++ {
			t := float64(step) / 36
			bend := float64(key.bend-1) * (1 - t) * (1 - t)
			x := float64(a.anchor.X) + t*float64(direction.X) + bend*8
			y := float64(a.anchor.Y) + t*float64(direction.Y) - bend*7
			width := 7.0 + (1-t)*(3+pool)
			a.stampChannel(bank, x, y, width)
		}
	}
	a.connections.channel.Store(key, bank)
	return bank
}

func (a *regionalAtlas) stampChannel(bank []terrainMix, x, y, width float64) {
	radius := int(math.Ceil(width + 5))
	box := image.Rect(int(x)-radius, int(y)-radius, int(x)+radius+1, int(y)+radius+1).
		Intersect(a.mask.Bounds())
	for py := box.Min.Y; py < box.Max.Y; py++ {
		for px := box.Min.X; px < box.Max.X; px++ {
			if a.mask.AlphaAt(px, py).A == 0 {
				continue
			}
			dist := math.Hypot(float64(px)-x, float64(py)-y)
			mix := &bank[py*a.size.X+px]
			mix.ground = max(mix.ground, landscapeOpacity(5, max(0, dist-width+1)))
			mix.feature = max(mix.feature, landscapeOpacity(3, max(0, dist-width+2)))
		}
	}
}

func (a *regionalAtlas) paintChannel(dst *image.NRGBA, box image.Rectangle, at travel.Hex, edges uint8, bend int) {
	band := a.channelMask(channelConnection{edges, bend})
	water := a.terrain[int(frontier.OpenWater)*overlandVariants+2]
	soil := color.NRGBA{R: 51, G: 62, B: 39, A: 255}
	world := overlandTileOffset(at)
	area := box.Intersect(dst.Bounds()).Sub(box.Min)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			mix := band[y*a.size.X+x]
			if mix.ground == 0 {
				continue
			}
			ink := mixLandscape(dst.NRGBAAt(box.Min.X+x, box.Min.Y+y), soil, mix.ground)
			ink = mixLandscape(ink, landscapeSample(water, world.Add(image.Pt(x, y))), mix.feature)
			dst.SetNRGBA(box.Min.X+x, box.Min.Y+y, ink)
		}
	}
}
