package lobby

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

var founderLandscape = sync.OnceValue(func() image.Image {
	picture, _ := png.Decode(art.LandingLandscape())
	return picture
})

var (
	founderBrass  = color.NRGBA{132, 106, 67, 255}
	founderBronze = color.NRGBA{83, 68, 49, 255}
)

// paintFounderBackdrop and paintFounderPanel share the same landscape and
// engraved brass treatment across the illustrated founder pages.
func paintFounderBackdrop(p *founderPainter) {
	bounds := p.Bounds()
	if view := founderLandscape(); view != nil {
		source := view.Bounds()
		if source.Dx()*bounds.Dy() > source.Dy()*bounds.Dx() {
			width := max(1, source.Dy()*bounds.Dx()/bounds.Dy())
			source.Min.X += (source.Dx() - width) / 2
			source.Max.X = source.Min.X + width
		} else {
			height := max(1, source.Dx()*bounds.Dy()/bounds.Dx())
			source.Min.Y += (source.Dy() - height) / 2
			source.Max.Y = source.Min.Y + height
		}
		imagescale.ApproxBiLinear.Scale(p.NRGBA, bounds, view, source, draw.Src, nil)
	}
	// Keep the illustrated sky and stonework visible in the margins.
	p.fill(bounds, color.NRGBA{12, 23, 32, 207})
	in := bounds.Inset(p.u(8))
	paintFounderEdge(p, in, founderBronze)
	for _, at := range []image.Point{
		in.Min, {X: in.Max.X - 1, Y: in.Min.Y},
		{X: in.Min.X, Y: in.Max.Y - 1}, in.Max.Sub(image.Pt(1, 1)),
	} {
		paintFounderDiamond(p, at, p.u(4), founderBrass)
	}
}

func paintFounderPanel(p *founderPainter, bounds image.Rectangle) {
	if bounds.Empty() {
		return
	}
	p.fill(bounds, color.NRGBA{19, 32, 42, 231})
	paintFounderEdge(p, bounds, founderBrass)
	paintFounderEdge(p, bounds.Inset(p.u(4)), founderBronze)
	for _, at := range []image.Point{
		bounds.Min.Add(image.Pt(p.u(4), p.u(4))),
		{X: bounds.Max.X - p.u(4) - 1, Y: bounds.Min.Y + p.u(4)},
		{X: bounds.Min.X + p.u(4), Y: bounds.Max.Y - p.u(4) - 1},
		bounds.Max.Sub(image.Pt(p.u(4)+1, p.u(4)+1)),
	} {
		paintFounderDiamond(p, at, p.u(3), founderGold)
	}
}

func paintFounderEdge(p *founderPainter, box image.Rectangle, ink color.Color) {
	if box.Dx() < 2 || box.Dy() < 2 {
		return
	}
	p.fill(image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+1), ink)
	p.fill(image.Rect(box.Min.X, box.Max.Y-1, box.Max.X, box.Max.Y), ink)
	p.fill(image.Rect(box.Min.X, box.Min.Y+1, box.Min.X+1, box.Max.Y-1), ink)
	p.fill(image.Rect(box.Max.X-1, box.Min.Y+1, box.Max.X, box.Max.Y-1), ink)
}

func paintFounderDiamond(p *founderPainter, center image.Point, radius int, ink color.Color) {
	for y := -radius; y <= radius; y++ {
		distance := max(y, -y)
		width := radius - distance
		p.fill(image.Rect(center.X-width, center.Y+y, center.X+width+1, center.Y+y+1), ink)
	}
}

// paintFounderRule renders the engraved divider below a major section.
func paintFounderRule(p *founderPainter, from, to, y int) {
	if from >= to {
		return
	}
	middle := (from + to) / 2
	gap := p.u(10)
	p.fill(image.Rect(from, y, max(from, middle-gap), y+1), founderBrass)
	p.fill(image.Rect(min(to, middle+gap), y, to, y+1), founderBrass)
	paintFounderDiamond(p, image.Pt(middle, y), p.u(4), founderGold)
}
