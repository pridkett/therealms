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
	// The atlas is painted large. Hold it at no more than paintedMaxWidth
	// pixels across, which is still sharper than any overview shows it.
	size := img.Bounds().Size()
	if size.X > paintedMaxWidth {
		size = image.Pt(paintedMaxWidth, size.Y*paintedMaxWidth/size.X)
		small := image.NewNRGBA(image.Rectangle{Max: size})
		imagescale.CatmullRom.Scale(small, small.Rect, img, img.Bounds(), draw.Src, nil)
		img = small
	}
	return &paintedMap{image: img, transform: mapguide.Fit(frontier.March, 0, size)}
})

const (
	paintedMaxWidth = 3072
	// paintedOverviewSpan is how many hex columns the overview shows across
	// the chart. The atlas is wider, so the overview pans.
	paintedOverviewSpan = 150
)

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

// frame places the painting in the panel: zoomed so that the panel shows
// about paintedOverviewSpan hex columns, centred on center but never past the
// painting's edges. It returns the projection that puts a hex centre on the
// screen, with the painting's whole screen box (which may reach past the
// panel).
func (pm *paintedMap) frame(panel image.Rectangle, origin, center travel.Hex) (overlandProjection, image.Rectangle) {
	w, h := float64(pm.image.Bounds().Dx()), float64(pm.image.Bounds().Dy())
	q0, v0 := pm.hexUnits(0, 0)
	q1, v1 := pm.hexUnits(w, h)
	spanX, spanY := (q1-q0)*overlandStrideX, (v1-v0)*overlandStrideY
	whole := min(float64(panel.Dx())/spanX, float64(panel.Dy())/spanY)
	ratio := max(whole, float64(panel.Dx())/(paintedOverviewSpan*overlandStrideX))
	size := image.Pt(int(math.Round(spanX*ratio)), int(math.Round(spanY*ratio)))
	// Put the centre hex in the middle of the panel, then slide the painting
	// back so that it covers the panel wherever it is big enough to.
	cq, cv := float64(center.Q), float64(center.R)+float64(center.Q)/2
	mid := panel.Min.Add(panel.Size().Div(2))
	minX := float64(mid.X) - (cq-q0)*overlandStrideX*ratio
	minY := float64(mid.Y) - (cv-v0)*overlandStrideY*ratio
	place := func(lo float64, extent, panelLo, panelHi int) int {
		at := int(math.Round(lo))
		if extent <= panelHi-panelLo {
			return panelLo + (panelHi-panelLo-extent)/2
		}
		return min(panelLo, max(at, panelHi-extent))
	}
	box := image.Rectangle{Max: size}.Add(image.Pt(place(minX, size.X, panel.Min.X, panel.Max.X), place(minY, size.Y, panel.Min.Y, panel.Max.Y)))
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
