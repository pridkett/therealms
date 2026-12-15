package mapguide

import (
	"image"
	"math"
	"slices"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
)

// Change is one hex whose terrain the painting redrew.
type Change struct {
	At   [2]int `json:"at"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Derived is the result of reading terrain back from a painting.
type Derived struct {
	Terrain []string `json:"-"`
	Changes []Change `json:"changes"`
	Kept    int      `json:"kept"`
}

// Derive reads each hex's ground back from a painting made over the
// painting guide. It learns what every terrain looks like in this painting
// from the hexes the map already agrees on, deep inside a feature, then
// gives each hex the terrain its paint is closest to, among the grounds
// already within two hexes of it. A hex changes only
// when the painting clearly shows another ground, so washes and shadows
// do not flip it. Rivers stay off mountains and open water, and the fixed
// towns keep their ground.
func Derive(m *frontier.RegionMap, painting image.Image, t Transform) Derived {
	sx := float64(painting.Bounds().Dx()) / float64(t.Width)
	sy := float64(painting.Bounds().Dy()) / float64(t.Height)
	sample := func(at travel.Hex) [3]float64 {
		cx, cy := t.Point(at)
		cx, cy = cx*sx, cy*sy
		radius := t.Radius * 0.6 * sx
		// The median ignores thin roads, rivers and town marks drawn over
		// the ground.
		var channels [3][]float64
		for y := int(cy - radius); y <= int(cy+radius); y++ {
			for x := int(cx - radius); x <= int(cx+radius); x++ {
				if math.Hypot(float64(x)-cx, float64(y)-cy) > radius {
					continue
				}
				pt := image.Pt(x, y).Add(painting.Bounds().Min)
				if !pt.In(painting.Bounds()) {
					continue
				}
				lab := toLab(painting.At(pt.X, pt.Y).RGBA())
				for i := range channels {
					channels[i] = append(channels[i], lab[i])
				}
			}
		}
		var out [3]float64
		for i, values := range channels {
			if len(values) == 0 {
				continue
			}
			slices.Sort(values)
			out[i] = values[len(values)/2]
		}
		return out
	}

	hexes := m.Hexes()
	colors := make(map[travel.Hex][3]float64, len(hexes))
	for _, at := range hexes {
		colors[at] = sample(at)
	}
	// Learn each terrain from hexes whose whole neighborhood shares it.
	sums := map[string][4]float64{}
	for _, at := range hexes {
		terrain := m.TerrainAt(at)
		interior := m.River(at) == 0 && !m.Road(at)
		for _, near := range frontier.Neighborhood(at) {
			if m.TerrainAt(near) != terrain {
				interior = false
			}
		}
		if !interior {
			continue
		}
		s := sums[terrain]
		c := colors[at]
		sums[terrain] = [4]float64{s[0] + c[0], s[1] + c[1], s[2] + c[2], s[3] + 1}
	}
	centroids := map[string][3]float64{}
	for terrain, s := range sums {
		centroids[terrain] = [3]float64{s[0] / s[3], s[1] / s[3], s[2] / s[3]}
	}
	names := slices.Sorted(func(yield func(string) bool) {
		for k := range centroids {
			if !yield(k) {
				return
			}
		}
	})
	fixed := map[travel.Hex]bool{frontier.Westgate: true, frontier.Market: true, frontier.Temple: true,
		frontier.Stoneford: true, travel.PumpHouse: true}

	// The painting's ragged edge and paper margin say nothing about the
	// ground, so the outer two rings of the map keep their terrain.
	rows, columns := len(m.Terrain), len(m.Terrain[0])
	for row := range rows {
		for column := range columns {
			if row < 2 || column < 2 || row >= rows-2 || column >= columns-2 {
				fixed[hexAt(m, column, row)] = true
			}
		}
	}

	// A river's mouth stays water, so every river still ends in a lake or
	// the sea.
	for _, river := range m.Rivers {
		if n := len(river.Course); n > 0 {
			fixed[travel.Hex{Q: river.Course[n-1][0], R: river.Course[n-1][1]}] = true
		}
	}

	var out Derived
	next := map[travel.Hex]string{}
	for _, at := range hexes {
		was := m.TerrainAt(at)
		next[at] = was
		own, ok := centroids[was]
		if !ok || fixed[at] || (frontier.Region{}).At(at).Service != "" {
			continue
		}
		c := colors[at]
		best, bestDistance := was, distance(c, own)
		// The painting moves boundaries; it does not start new features. A
		// hex can only become a ground the map already has within two hexes.
		nearby := map[string]bool{}
		for _, near := range frontier.Neighborhood(at) {
			nearby[m.TerrainAt(near)] = true
			for _, far := range frontier.Neighborhood(near) {
				nearby[m.TerrainAt(far)] = true
			}
		}
		for _, name := range names {
			if !nearby[name] {
				continue
			}
			if d := distance(c, centroids[name]); d < bestDistance*0.7 {
				best, bestDistance = name, d
			}
		}
		next[at] = best
	}
	// A lone hex of shadow or a stray tree is not a new feature: a hex
	// follows its neighbors when most of them agree and none share its own
	// reading.
	for range 2 {
		smoothed := make(map[travel.Hex]string, len(next))
		for _, at := range hexes {
			smoothed[at] = next[at]
			if fixed[at] {
				continue
			}
			counts := map[string]int{}
			for _, near := range frontier.Neighborhood(at) {
				if terrain, ok := next[near]; ok {
					counts[terrain]++
				}
			}
			if counts[next[at]] > 0 {
				continue
			}
			for terrain, n := range counts {
				if n >= 3 {
					smoothed[at] = terrain
				}
			}
		}
		next = smoothed
	}
	for _, at := range hexes {
		was, best := m.TerrainAt(at), next[at]
		if (m.River(at) != 0 || m.Road(at)) && (best == "mountain" || best == "water") {
			best, next[at] = was, was
		}
		if best == was {
			out.Kept++
			continue
		}
		out.Changes = append(out.Changes, Change{At: [2]int{at.Q, at.R}, From: was, To: best})
	}
	// Write the rows back in the map's own characters.
	code := map[string]byte{}
	for key, terrain := range m.TerrainKey {
		code[terrain] = key[0]
	}
	for row, line := range m.Terrain {
		b := []byte(line)
		for column := range b {
			at := hexAt(m, column, row)
			b[column] = code[next[at]]
		}
		out.Terrain = append(out.Terrain, string(b))
	}
	return out
}

func hexAt(m *frontier.RegionMap, column, row int) travel.Hex {
	q := m.Origin.Q + column
	half := q / 2
	if q < 0 && q%2 != 0 {
		half--
	}
	return travel.Hex{Q: q, R: m.Origin.Row + row - half}
}

func distance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// toLab converts 16-bit RGBA to CIE L*a*b* (D65), where distances follow
// how different two paints look.
func toLab(r, g, b, _ uint32) [3]float64 {
	lin := func(v uint32) float64 {
		c := float64(v) / 65535
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	R, G, B := lin(r), lin(g), lin(b)
	x := (0.4124*R + 0.3576*G + 0.1805*B) / 0.95047
	y := 0.2126*R + 0.7152*G + 0.0722*B
	z := (0.0193*R + 0.1192*G + 0.9505*B) / 1.08883
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}
