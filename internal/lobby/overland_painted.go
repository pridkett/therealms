package lobby

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/mapguide"
	"github.com/pridkett/therealms/internal/travel"
	imagescale "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// paintedMap is the painted region map and where its hexes sit on it.
type paintedMap struct {
	image     image.Image
	transform mapguide.Transform
	scaled    sync.Map // image.Point -> *image.NRGBA
}

var loadPaintedMap = sync.OnceValue(func() *paintedMap {
	if len(art.PaintedMarch) == 0 {
		return nil
	}
	img, err := webp.Decode(bytes.NewReader(art.PaintedMarch))
	if err != nil {
		return nil
	}
	size := img.Bounds().Size()
	return &paintedMap{image: img, transform: mapguide.Fit(frontier.March, 0, size)}
})

// hexUnits converts a painting pixel into hex units: q across, and r + q/2
// down, the same units overlandTileOffset uses.
func (pm *paintedMap) hexUnits(x, y float64) (float64, float64) {
	t := pm.transform
	return (x - t.X) / (1.5 * t.Radius), (y - t.Y) / (math.Sqrt(3) * t.Radius)
}

func (pm *paintedMap) scaledTo(size image.Point) *image.NRGBA {
	if cached, ok := pm.scaled.Load(size); ok {
		return cached.(*image.NRGBA)
	}
	out := image.NewNRGBA(image.Rectangle{Max: size})
	imagescale.CatmullRom.Scale(out, out.Rect, pm.image, pm.image.Bounds(), draw.Src, nil)
	pm.scaled.Store(size, out)
	return out
}

// paintedFrame fits the whole painting in the panel and returns the
// projection that puts a hex centre on it, with the painting's screen box.
func (pm *paintedMap) frame(panel image.Rectangle, origin travel.Hex) (overlandProjection, image.Rectangle) {
	w, h := float64(pm.image.Bounds().Dx()), float64(pm.image.Bounds().Dy())
	q0, v0 := pm.hexUnits(0, 0)
	q1, v1 := pm.hexUnits(w, h)
	spanX, spanY := (q1-q0)*overlandStrideX, (v1-v0)*overlandStrideY
	ratio := min(float64(panel.Dx())/spanX, float64(panel.Dy())/spanY)
	box := image.Rect(0, 0, int(math.Round(spanX*ratio)), int(math.Round(spanY*ratio)))
	box = box.Add(panel.Min.Add(panel.Size().Sub(box.Size()).Div(2)))
	// Screen position of the origin hex.
	oq, ov := float64(origin.Q), float64(origin.R)+float64(origin.Q)/2
	x := float64(box.Min.X) + (oq-q0)*overlandStrideX*ratio
	y := float64(box.Min.Y) + (ov-v0)*overlandStrideY*ratio
	return overlandProjection{origin: image.Pt(int(math.Round(x)), int(math.Round(y))), hex: origin,
		stepX: ratio * overlandStrideX, stepY: ratio * overlandStrideY}, box
}

// paintPaintedGround draws the painting and veils the hexes the company
// has not yet seen. The wilds past the painting's edge show at the closer
// zooms.
func (m overlandMap) paintPaintedGround(p *founderPainter, pm *paintedMap, atlas *regionalAtlas, frame *overlandFrame, box image.Rectangle) {
	p.fill(frame.chart, color.NRGBA{33, 42, 45, 255})
	draw.Draw(p.NRGBA, box, pm.scaledTo(box.Size()), image.Point{}, draw.Src)
	// Veil every pixel whose hex is in the March and still unseen. Testing
	// pixels, not drawing hex outlines, leaves no seams between veiled hexes.
	veil := color.NRGBA{20, 26, 30, 150}
	a := uint32(veil.A)
	clip := box.Intersect(frame.chart)
	known := map[travel.Hex]bool{}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			at := frame.projection.at(image.Pt(x, y))
			seen, cached := known[at]
			if !cached {
				_, seen = m.terrain[at]
				seen = seen || !frontier.March.Contains(at)
				known[at] = seen
			}
			if seen {
				continue
			}
			i := p.NRGBA.PixOffset(x, y)
			px := p.NRGBA.Pix[i : i+3 : i+3]
			px[0] = uint8((uint32(px[0])*(255-a) + uint32(veil.R)*a) / 255)
			px[1] = uint8((uint32(px[1])*(255-a) + uint32(veil.G)*a) / 255)
			px[2] = uint8((uint32(px[2])*(255-a) + uint32(veil.B)*a) / 255)
		}
	}
}
