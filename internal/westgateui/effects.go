package westgateui

import (
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// A receipt's attacks and spells play on the sprite board as short effects
// between the moves: a shot crosses the board, a strike flashes on its
// target, a spell blooms over the squares it touches.

const (
	effectArrow     = "arrow"
	effectFireArrow = "fire-arrow"
	effectStone     = "stone"
	effectBolt      = "bolt" // a wizard's spark
	effectStar      = "star" // a blow that lands
	effectWhiff     = "whiff"
	effectBurst     = "burst" // a spell's area
	effectEmber     = "ember" // breath and other threats
	effectMend      = "mend"
	effectBind      = "bind"
)

// effect is one slot of a playback that shows art rather than moving a
// figure.
type effect struct {
	kind     string
	from, to expedition.Point
	cells    []expedition.Point // squares a burst covers; to alone if none
	amount   int
	start    time.Duration
	length   time.Duration
}

func (p *movePlayback) effect(e effect, length time.Duration) {
	e.start, e.length = p.length, length
	p.effects = append(p.effects, e)
	p.length += length
}

// showing is the effect under way at now, and how far through it is.
func (p *movePlayback) showing(now time.Time) (effect, float64, bool) {
	elapsed := now.Sub(p.started)
	for _, e := range p.effects {
		if elapsed >= e.start && elapsed < e.start+e.length {
			return e, float64(elapsed-e.start) / float64(e.length), true
		}
	}
	return effect{}, 0, false
}

// projectile names what a weapon strike sends across the board, from the
// weapon its report names ("hits Ida with sling for 3."), or "" for a blow
// struck in reach.
func projectile(text string) string {
	_, weapon, ok := strings.Cut(text, " with ")
	if !ok {
		return ""
	}
	weapon = strings.ToLower(weapon)
	switch {
	case strings.Contains(weapon, "bow"):
		return effectArrow
	case strings.Contains(weapon, "sling"):
		return effectStone
	case strings.Contains(weapon, "spark"):
		return effectBolt
	}
	return ""
}

// reach is the distance between two squares in king's moves.
func reach(a, b expedition.Point) int {
	return max(abs(a.X-b.X), abs(a.Y-b.Y))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// areaCells finds the squares a released spell or a breath covers: the
// lingering area the receipt records, else the squares around its centre.
func areaCells(after world.WestgateScene, event expedition.Event) []expedition.Point {
	for _, area := range after.Areas {
		if area.Caster == event.Actor && area.Center == event.At {
			return slices.Clone(area.Cells)
		}
	}
	if t := after.Threat; t != nil && t.Actor == event.Actor && len(t.Cells) > 0 {
		return slices.Clone(t.Cells)
	}
	var cells []expedition.Point
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			p := expedition.Point{X: event.At.X + x, Y: event.At.Y + y}
			if sceneTile(after, p).Passable {
				cells = append(cells, p)
			}
		}
	}
	if len(cells) == 0 {
		cells = []expedition.Point{event.At}
	}
	return cells
}

// effectFrames is how many drawings each effect steps through.
func effectFrames(kind string) int {
	switch kind {
	case effectBurst, effectEmber, effectStar, effectWhiff, effectMend, effectBind:
		return 3
	}
	return 1
}

// heading quantizes the direction of a shot to one of 16, so a sheet holds
// at most 16 drawings of each projectile.
func heading(from, to expedition.Point) int {
	a := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
	return (int(math.Round(a/(math.Pi/8))) + 16) % 16
}

// effectArt draws one frame of an effect on a square of size pixels.
// direction is a heading for shots and ignored otherwise.
func effectArt(kind string, frame, direction, amount, size int) *image.RGBA {
	if painted, ok := paintedEffect(kind, frame, direction, size); ok {
		return painted
	}
	return drawnEffect(kind, frame, direction, amount, size)
}

// drawnEffect draws an effect in code, for when its painted master is
// missing.
func drawnEffect(kind string, frame, direction, amount, size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	u := float64(size) / 32 // drawn on a 32-unit square
	c := 16.0
	switch kind {
	case effectArrow, effectFireArrow:
		a := float64(direction) * math.Pi / 8
		dx, dy := math.Cos(a), math.Sin(a)
		tail, tip := pt(c-11*dx, c-11*dy), pt(c+9*dx, c+9*dy)
		shaft := rgba(146, 104, 58)
		head := rgba(206, 214, 222)
		if kind == effectFireArrow {
			glow(img, u, tip, 7, rgba(255, 150, 50), .55)
			head = rgba(255, 214, 110)
		}
		line(img, u, tail, tip, 1.1, shaft)
		nx, ny := -dy, dx
		for _, side := range []float64{1, -1} {
			line(img, u, tail, pt(tail.x-3*dx+3*side*nx, tail.y-3*dy+3*side*ny), .9, rgba(236, 228, 210))
			line(img, u, tip, pt(tip.x-4*dx+2.5*side*nx, tip.y-4*dy+2.5*side*ny), 1.2, head)
		}
	case effectStone:
		glow(img, u, pt(c, c), 6, rgba(60, 56, 50), .35) // a shadow so it reads on grass
		glow(img, u, pt(c, c), 3.6, rgba(150, 146, 136), 1)
		glow(img, u, pt(c-1, c-1), 1.4, rgba(232, 228, 216), .9)
	case effectBolt:
		glow(img, u, pt(c, c), 7, rgba(120, 200, 255), .5)
		glow(img, u, pt(c, c), 3, rgba(236, 248, 255), 1)
	case effectStar:
		r := 5 + 3*float64(frame) + math.Min(float64(amount), 8)/2
		star(img, u, pt(c, c), r, r*.38, rgba(255, 112, 64), .9)
		star(img, u, pt(c, c), r*.62, r*.24, rgba(255, 230, 140), 1)
	case effectWhiff:
		gray := rgba(214, 220, 228)
		off := 1.5 * float64(frame)
		arc(img, u, pt(c+3+off, c), 9, -1, 1, 1, gray, .8)
		arc(img, u, pt(c+3+off, c), 5.5, -.8, .8, .9, gray, .6)
	case effectBurst, effectEmber:
		tint := rgba(120, 232, 150)
		if kind == effectEmber {
			tint = rgba(255, 128, 52)
		}
		// The last ring stays inside the square: a burst tiles its area.
		r := 5 + 4*float64(frame)
		glow(img, u, pt(c, c), r+3, tint, .42-.1*float64(frame))
		arc(img, u, pt(c, c), r, -math.Pi, math.Pi, 1.6, tint, .9-.2*float64(frame))
	case effectMend, effectBind:
		tint := rgba(250, 226, 120)
		if kind == effectBind {
			tint = rgba(176, 140, 255)
		}
		glow(img, u, pt(c, c+2-3*float64(frame)), 9, tint, .45)
		for i := range 3 {
			x := c - 6 + 6*float64(i)
			line(img, u, pt(x, c+6-2*float64(frame)), pt(x, c+1-2*float64(frame)), .8, tint)
		}
	}
	return img
}

type fpoint struct{ x, y float64 }

func pt(x, y float64) fpoint { return fpoint{x, y} }

type fcolor struct{ r, g, b float64 }

func rgba(r, g, b uint8) fcolor { return fcolor{float64(r), float64(g), float64(b)} }

// cover paints every pixel of img with the coverage shape returns for its
// centre, sampled four times, in units of u pixels.
func cover(img *image.RGBA, u float64, col fcolor, opacity float64, shape func(x, y float64) float64) {
	b := img.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			a := 0.0
			for _, s := range [4][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}} {
				a += shape((float64(px)+s[0])/u, (float64(py)+s[1])/u)
			}
			a = a / 4 * opacity
			if a <= 0 {
				continue
			}
			i := img.PixOffset(px, py)
			d := img.Pix[i : i+4 : i+4]
			// Premultiplied source over destination.
			keep := 1 - a
			d[0] = uint8(col.r*a + float64(d[0])*keep + .5)
			d[1] = uint8(col.g*a + float64(d[1])*keep + .5)
			d[2] = uint8(col.b*a + float64(d[2])*keep + .5)
			d[3] = uint8(255*a + float64(d[3])*keep + .5)
		}
	}
}

func line(img *image.RGBA, u float64, a, b fpoint, width float64, col fcolor) {
	cover(img, u, col, 1, func(x, y float64) float64 {
		return inside(segment(pt(x, y), a, b) <= width/2)
	})
}

func glow(img *image.RGBA, u float64, at fpoint, r float64, col fcolor, opacity float64) {
	cover(img, u, col, opacity, func(x, y float64) float64 {
		d := math.Hypot(x-at.x, y-at.y) / r
		return math.Max(0, 1-d*d)
	})
}

func arc(img *image.RGBA, u float64, at fpoint, r, from, to, width float64, col fcolor, opacity float64) {
	cover(img, u, col, opacity, func(x, y float64) float64 {
		a := math.Atan2(y-at.y, x-at.x)
		return inside(a >= from && a <= to && math.Abs(math.Hypot(x-at.x, y-at.y)-r) <= width/2)
	})
}

func star(img *image.RGBA, u float64, at fpoint, outer, inner float64, col fcolor, opacity float64) {
	cover(img, u, col, opacity, func(x, y float64) float64 {
		a := math.Atan2(y-at.y, x-at.x)
		// Eight points: the edge swings between the inner and outer radius.
		t := math.Abs(math.Mod(a*8/(2*math.Pi)+8.5, 1)*2 - 1)
		return inside(math.Hypot(x-at.x, y-at.y) <= inner+(outer-inner)*t)
	})
}

func inside(in bool) float64 {
	if in {
		return 1
	}
	return 0
}

// segment is the distance from p to the segment a–b.
func segment(p, a, b fpoint) float64 {
	vx, vy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*vx + (p.y-a.y)*vy) / (vx*vx + vy*vy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.x-a.x-t*vx, p.y-a.y-t*vy)
}
