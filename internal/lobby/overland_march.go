package lobby

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/realmspaint"
)

// The planned route on the overland chart carries small lanterns that walk
// from the party toward the chosen destination, so the direction of travel
// reads at a glance. The terminal plays the loop itself: it costs nothing on
// the line once sent, and it stops at the next repaint of the chart.

const (
	marchFrames = 8
	marchGap    = 130 * time.Millisecond
)

var marchLight = color.NRGBA{255, 238, 196, 255}

// marchRoute is the visible part of the planned route, in canvas pixels,
// starting where the party stands.
type marchRoute struct {
	points  []image.Point
	spacing int // pixels between lanterns
	radius  int // lantern size
	clip    image.Rectangle
}

// frames draws one lap of the lanterns: in each frame they have moved a
// further eighth of the gap between them. It returns nothing for a route too
// short to show.
func (t marchRoute) frames() []image.Image {
	length := 0.0
	for i := 1; i < len(t.points); i++ {
		length += pointDistance(t.points[i-1], t.points[i])
	}
	if len(t.points) < 2 || t.spacing < 1 || length < float64(t.spacing) {
		return nil
	}
	pad := t.radius + 2
	frames := make([]image.Image, 0, marchFrames)
	for k := range marchFrames {
		var lanterns []image.Point
		// Start half a gap out so the first lantern clears the party's pin.
		for d := float64(t.spacing) * (0.5 + float64(k)/marchFrames); d < length; d += float64(t.spacing) {
			lanterns = append(lanterns, t.along(d))
		}
		var bounds image.Rectangle
		for _, at := range lanterns {
			bounds = bounds.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}.Inset(-pad))
		}
		bounds = bounds.Intersect(t.clip)
		if bounds.Empty() {
			return nil
		}
		art := image.NewNRGBA(bounds)
		for _, at := range lanterns {
			realmspaint.Diamond(art, at, t.radius+1, founderWell)
			realmspaint.Diamond(art, at, t.radius, marchLight)
		}
		frames = append(frames, art)
	}
	return frames
}

// along is the point d pixels along the trail.
func (t marchRoute) along(d float64) image.Point {
	for i := 1; i < len(t.points); i++ {
		a, b := t.points[i-1], t.points[i]
		step := pointDistance(a, b)
		if d <= step && step > 0 {
			f := d / step
			return image.Pt(a.X+int(math.Round(f*float64(b.X-a.X))), a.Y+int(math.Round(f*float64(b.Y-a.Y))))
		}
		d -= step
	}
	return t.points[len(t.points)-1]
}

func pointDistance(a, b image.Point) float64 {
	return math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
}

// march plays the lanterns over the chart when the terminal animates frames
// itself. Elsewhere the static trail is the whole picture.
func (c *founderCanvas) march(viewport screen.CanvasViewport, trail marchRoute) error {
	if !c.CanAnimate() {
		return nil
	}
	frames := trail.frames()
	if len(frames) == 0 {
		return nil
	}
	return c.Animate(viewport, frames, marchGap)
}
