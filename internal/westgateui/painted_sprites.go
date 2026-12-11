package westgateui

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sync"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
)

// The painted masters under art/tiles/westgate-effects and
// art/tiles/westgate-ambient give effects, loops and birds their look; each
// is a grid of 128-pixel cells. The drawings in effects.go and ambient.go
// stand in for any master that is missing or unreadable.

const masterCell = 128

type masterSheet struct{ img *image.RGBA }

func loadMaster(name string) masterSheet {
	data, err := art.WestgateAssets.ReadFile(name)
	if err != nil {
		return masterSheet{}
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return masterSheet{}
	}
	img := image.NewRGBA(decoded.Bounds())
	draw.Draw(img, img.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return masterSheet{img}
}

var (
	effectMaster = sync.OnceValue(func() masterSheet { return loadMaster("tiles/westgate-effects/masters/effects.png") })
	loopMaster   = sync.OnceValue(func() masterSheet { return loadMaster("tiles/westgate-ambient/masters/loops.png") })
	birdMaster   = sync.OnceValue(func() masterSheet { return loadMaster("tiles/westgate-ambient/masters/birds.png") })
)

// cell cuts the cell at col, row, turned by angle radians clockwise and
// mirrored left to right if asked, and scales it to size pixels. It reports
// false when the sheet lacks that cell.
func (m masterSheet) cell(col, row int, angle float64, mirror bool, size int) (*image.RGBA, bool) {
	r := image.Rect(col*masterCell, row*masterCell, (col+1)*masterCell, (row+1)*masterCell)
	if m.img == nil || !r.In(m.img.Bounds()) {
		return nil, false
	}
	src := m.img.SubImage(r).(*image.RGBA)
	if angle != 0 || mirror {
		src = turn(src, angle, mirror)
	}
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	imagescale.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
	return out, true
}

// turn rotates a cell about its centre, sampling bilinearly, and mirrors it.
func turn(src *image.RGBA, angle float64, mirror bool) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	cx, cy := float64(b.Dx())/2, float64(b.Dy())/2
	sin, cos := math.Sincos(-angle)
	for y := range b.Dy() {
		for x := range b.Dx() {
			dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
			if mirror {
				dx = -dx
			}
			sx, sy := cx+dx*cos-dy*sin-.5, cy+dx*sin+dy*cos-.5
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)
			var acc [4]float64
			for _, s := range [4]struct {
				x, y int
				w    float64
			}{{x0, y0, (1 - fx) * (1 - fy)}, {x0 + 1, y0, fx * (1 - fy)}, {x0, y0 + 1, (1 - fx) * fy}, {x0 + 1, y0 + 1, fx * fy}} {
				if s.x < 0 || s.y < 0 || s.x >= b.Dx() || s.y >= b.Dy() || s.w == 0 {
					continue
				}
				i := src.PixOffset(b.Min.X+s.x, b.Min.Y+s.y)
				for c := range 4 {
					acc[c] += float64(src.Pix[i+c]) * s.w
				}
			}
			i := out.PixOffset(x, y)
			for c := range 4 {
				out.Pix[i+c] = uint8(math.Min(255, acc[c]+.5))
			}
		}
	}
	return out
}

// paintedEffect is an effect's frame from the effects master.
func paintedEffect(kind string, frame, direction, size int) (*image.RGBA, bool) {
	m := effectMaster()
	angle := float64(direction) * math.Pi / 8
	switch kind {
	case effectArrow:
		return m.cell(0, 0, angle, false, size)
	case effectFireArrow:
		return m.cell(1, 0, angle, false, size)
	case effectStone:
		return m.cell(2, 0, angle, false, size)
	case effectBolt:
		return m.cell(3, 0, angle, false, size)
	}
	at := map[string][2]int{effectStar: {0, 1}, effectWhiff: {3, 1}, effectBurst: {0, 2}, effectEmber: {3, 2},
		effectMend: {0, 3}, effectBind: {3, 3}}
	if p, ok := at[kind]; ok {
		return m.cell(p[0]+min(frame, 2), p[1], 0, false, size)
	}
	return nil, false
}

// paintedLoop is a frame of a loop from the loops master.
func paintedLoop(kind, site string, frame, size int) (*image.RGBA, bool) {
	row := -1
	switch kind {
	case ambientWater:
		row = 0
	case ambientBanner:
		row = 1
		if site == expedition.FerrySite {
			row = 2
		}
	case ambientLight:
		row = 3
		if site == expedition.LibrarySite {
			row = 4
		}
	}
	if row < 0 {
		return nil, false
	}
	return loopMaster().cell(frame%loopFrames, row, 0, false, size)
}

// paintedBird is a crow or gull from the birds master, flying west if asked.
func paintedBird(kind string, wing int, west bool, size int) (*image.RGBA, bool) {
	col := wing % 2
	if kind == "gull" {
		col += 2
	}
	return birdMaster().cell(col, 0, 0, west, size)
}
