// Package mapguide draws a layout guide from an authored region map: flat
// terrain colors, rivers, the March road, towns and named places. The guide
// is a reference for painting the map and for checking an edit. It is not
// game art.
package mapguide

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var palette = map[string]color.NRGBA{
	"plains":   {170, 182, 118, 255},
	"farmland": {214, 196, 120, 255},
	"hills":    {168, 140, 104, 255},
	"mountain": {120, 112, 108, 255},
	"woods":    {84, 120, 76, 255},
	"wetland":  {110, 140, 120, 255},
	"water":    {92, 140, 170, 255},
}

var (
	ink      = color.NRGBA{40, 32, 24, 255}
	riverInk = color.NRGBA{46, 96, 140, 255}
	roadInk  = color.NRGBA{130, 70, 30, 255}
	gridInk  = color.NRGBA{0, 0, 0, 26}
)

// Options size the guide. Radius is the hex corner radius in pixels. A
// nonzero Size fits the map inside an image of exactly that size instead,
// centred, so a painting made at that size lines up with the guide.
type Options struct {
	Radius float64
	Size   image.Point
	Grid   bool
	// Bare leaves out every name, for a seed image handed to an image model.
	Bare bool
}

// Transform places a hex centre on the guide, and on any painting made
// over it: x = Radius*1.5*q + X, y = Radius*sqrt(3)*(r + q/2) + Y.
type Transform struct {
	Radius float64 `json:"hex_radius"`
	X      float64 `json:"origin_x"`
	Y      float64 `json:"origin_y"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
}

// Point is the pixel centre of a hex.
func (t Transform) Point(at travel.Hex) (float64, float64) {
	x, y := centre(at, t.Radius)
	return x + t.X, y + t.Y
}

// Fit places the map's hexes on an image. With a zero size the image is
// as big as the map at the given hex radius plus a margin; otherwise the map
// is scaled to fit inside size and centred.
func Fit(m *frontier.RegionMap, radius float64, size image.Point) Transform {
	if radius <= 0 {
		radius = 14
	}
	hexes := m.Hexes()
	bounds := func(radius float64) (minX, minY, maxX, maxY float64) {
		minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, at := range hexes {
			x, y := centre(at, radius)
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
		return
	}
	minX, minY, maxX, maxY := bounds(radius)
	margin := radius * 2
	natural := image.Pt(int(maxX-minX+2*margin), int(maxY-minY+2*margin))
	if size.X > 0 && size.Y > 0 {
		radius *= min(float64(size.X)/float64(natural.X), float64(size.Y)/float64(natural.Y))
		minX, minY, maxX, maxY = bounds(radius)
	} else {
		size = natural
	}
	return Transform{Radius: radius, Width: size.X, Height: size.Y,
		X: (float64(size.X)-(maxX-minX))/2 - minX, Y: (float64(size.Y)-(maxY-minY))/2 - minY}
}

// Render draws the whole map. Hexes outside the map are left out.
func Render(m *frontier.RegionMap, opts Options) (*image.NRGBA, Transform) {
	transform := Fit(m, opts.Radius, opts.Size)
	opts.Radius = transform.Radius
	hexes := m.Hexes()
	size := image.Pt(transform.Width, transform.Height)
	img := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(img, img.Bounds(), &image.Uniform{color.NRGBA{236, 226, 200, 255}}, image.Point{}, draw.Src)
	at := transform.Point

	for _, h := range hexes {
		x, y := at(h)
		fillHex(img, x, y, opts.Radius, palette[m.TerrainAt(h)], opts.Grid)
	}
	region := frontier.Region{}
	// The March road and its spurs.
	for _, h := range hexes {
		if !region.At(h).Road {
			continue
		}
		x, y := at(h)
		for _, next := range frontier.Neighborhood(h) {
			if m.Contains(next) && region.At(next).Road {
				nx, ny := at(next)
				line(img, x, y, (x+nx)/2, (y+ny)/2, opts.Radius/5, roadInk)
			}
		}
	}
	for _, river := range m.Rivers {
		for i := 1; i < len(river.Course); i++ {
			ax, ay := at(travel.Hex{Q: river.Course[i-1][0], R: river.Course[i-1][1]})
			bx, by := at(travel.Hex{Q: river.Course[i][0], R: river.Course[i][1]})
			line(img, ax, ay, bx, by, opts.Radius/4, riverInk)
		}
	}

	if opts.Bare {
		for _, h := range hexes {
			if tile := region.At(h); tile.Service != "" || tile.Landmark != "" && !m.Contains(h) || h == frontier.Westgate || h == frontier.Stoneford {
				x, y := at(h)
				square(img, x, y, opts.Radius/1.6, ink)
			}
		}
		return img, transform
	}
	regular := face(goregular.TTF, opts.Radius*0.9)
	bold := face(gobold.TTF, opts.Radius*0.95)
	italic := face(goitalic.TTF, opts.Radius*1.5)
	// Area names at the middle of their hexes.
	for _, area := range m.AreaNames() {
		var sx, sy float64
		cells := m.AreaHexes(area)
		for _, h := range cells {
			x, y := at(h)
			sx, sy = sx+x, sy+y
		}
		if len(cells) > 0 {
			label(img, italic, sx/float64(len(cells)), sy/float64(len(cells)), area, color.NRGBA{60, 44, 30, 200}, false)
		}
	}
	// Towns, markets and temples, then the authored places.
	for _, h := range hexes {
		tile := region.At(h)
		if tile.Landmark == "" {
			continue
		}
		if _, place := m.Place(h); place {
			continue
		}
		// The small named hexes around Westgate would crowd the guide.
		if near, ok := travel.At(h); ok && near.Name == tile.Landmark {
			continue
		}
		x, y := at(h)
		square(img, x, y, opts.Radius/2.2, ink)
		label(img, bold, x, y+opts.Radius*1.3, tile.Landmark, ink, true)
	}
	for _, place := range m.Places {
		x, y := at(travel.Hex{Q: place.At[0], R: place.At[1]})
		dot(img, x, y, opts.Radius/3, ink)
		label(img, regular, x, y+opts.Radius*1.2, place.Name, ink, true)
	}
	return img, transform
}

func centre(at travel.Hex, radius float64) (float64, float64) {
	return 1.5 * radius * float64(at.Q), math.Sqrt(3) * radius * (float64(at.R) + float64(at.Q)/2)
}

func fillHex(img *image.NRGBA, cx, cy, radius float64, c color.NRGBA, grid bool) {
	h := math.Sqrt(3) / 2 * radius
	for y := int(cy - h); y <= int(cy+h)+1; y++ {
		for x := int(cx - radius); x <= int(cx+radius)+1; x++ {
			dx, dy := math.Abs(float64(x)+0.5-cx), math.Abs(float64(y)+0.5-cy)
			// Flat-top hexagon: inside both the horizontal band and the slanted sides.
			if dy > h || dx > radius-dy/math.Sqrt(3) {
				continue
			}
			fill := c
			if grid && (h-dy < 1 || radius-dy/math.Sqrt(3)-dx < 1) {
				fill = blend(c, gridInk)
			}
			img.SetNRGBA(x, y, fill)
		}
	}
}

func blend(base, over color.NRGBA) color.NRGBA {
	a := float64(over.A) / 255
	mix := func(b, o uint8) uint8 { return uint8(float64(b)*(1-a) + float64(o)*a) }
	return color.NRGBA{mix(base.R, over.R), mix(base.G, over.G), mix(base.B, over.B), 255}
}

func line(img *image.NRGBA, ax, ay, bx, by, width float64, c color.NRGBA) {
	steps := int(math.Hypot(bx-ax, by-ay)) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		dot(img, ax+(bx-ax)*t, ay+(by-ay)*t, width/2, c)
	}
}

func dot(img *image.NRGBA, cx, cy, radius float64, c color.NRGBA) {
	for y := int(cy - radius - 1); y <= int(cy+radius+1); y++ {
		for x := int(cx - radius - 1); x <= int(cx+radius+1); x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= radius {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

func square(img *image.NRGBA, cx, cy, half float64, c color.NRGBA) {
	draw.Draw(img, image.Rect(int(cx-half), int(cy-half), int(cx+half), int(cy+half)), &image.Uniform{c}, image.Point{}, draw.Src)
}

func face(ttf []byte, size float64) font.Face {
	parsed, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	return f
}

// label centres text on x with its top at y. A halo keeps it readable over
// any terrain color.
func label(img *image.NRGBA, f font.Face, x, y float64, text string, c color.NRGBA, halo bool) {
	width := font.MeasureString(f, text).Ceil()
	ascent := f.Metrics().Ascent.Ceil()
	base := fixed.P(int(x)-width/2, int(y)+ascent)
	if halo {
		for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
			drawer := font.Drawer{Dst: img, Src: &image.Uniform{color.NRGBA{246, 238, 216, 255}}, Face: f,
				Dot: base.Add(fixed.P(d[0], d[1]))}
			drawer.DrawString(text)
		}
	}
	drawer := font.Drawer{Dst: img, Src: &image.Uniform{c}, Face: f, Dot: base}
	drawer.DrawString(text)
}
