package realmspaint

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

// Landscape supplies the shared title backdrop.
var Landscape = sync.OnceValue(func() image.Image {
	picture, _ := png.Decode(art.LandingLandscape())
	return picture
})

var (
	Brass  = color.NRGBA{132, 106, 67, 255}
	Bronze = color.NRGBA{83, 68, 49, 255}
	Gold   = color.NRGBA{R: 240, G: 193, B: 111, A: 255}
)

func Backdrop(dst draw.Image, units func(int) int) {
	bounds := dst.Bounds()
	if view := Landscape(); view != nil {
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
		imagescale.ApproxBiLinear.Scale(dst, bounds, view, source, draw.Src, nil)
	}
	// Keep the illustrated sky and stonework visible in the margins.
	Fill(dst, bounds, color.NRGBA{12, 23, 32, 207})
	in := bounds.Inset(units(8))
	Edge(dst, in, Bronze)
	for _, at := range []image.Point{
		in.Min, {X: in.Max.X - 1, Y: in.Min.Y},
		{X: in.Min.X, Y: in.Max.Y - 1}, in.Max.Sub(image.Pt(1, 1)),
	} {
		Diamond(dst, at, units(4), Brass)
	}
}

func Panel(dst draw.Image, bounds image.Rectangle, units func(int) int) {
	if bounds.Empty() {
		return
	}
	Fill(dst, bounds, color.NRGBA{19, 32, 42, 231})
	Edge(dst, bounds, Brass)
	Edge(dst, bounds.Inset(units(4)), Bronze)
	for _, at := range []image.Point{
		bounds.Min.Add(image.Pt(units(4), units(4))),
		{X: bounds.Max.X - units(4) - 1, Y: bounds.Min.Y + units(4)},
		{X: bounds.Min.X + units(4), Y: bounds.Max.Y - units(4) - 1},
		bounds.Max.Sub(image.Pt(units(4)+1, units(4)+1)),
	} {
		Diamond(dst, at, units(3), Gold)
	}
}

func Edge(dst draw.Image, box image.Rectangle, ink color.Color) {
	if box.Dx() < 2 || box.Dy() < 2 {
		return
	}
	Fill(dst, image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+1), ink)
	Fill(dst, image.Rect(box.Min.X, box.Max.Y-1, box.Max.X, box.Max.Y), ink)
	Fill(dst, image.Rect(box.Min.X, box.Min.Y+1, box.Min.X+1, box.Max.Y-1), ink)
	Fill(dst, image.Rect(box.Max.X-1, box.Min.Y+1, box.Max.X, box.Max.Y-1), ink)
}

func Diamond(dst draw.Image, center image.Point, radius int, ink color.Color) {
	for y := -radius; y <= radius; y++ {
		distance := max(y, -y)
		width := radius - distance
		Fill(dst, image.Rect(center.X-width, center.Y+y, center.X+width+1, center.Y+y+1), ink)
	}
}

// Rule renders the engraved divider below a major section.
func Rule(dst draw.Image, from, to, y int, units func(int) int) {
	if from >= to {
		return
	}
	middle := (from + to) / 2
	gap := units(10)
	Fill(dst, image.Rect(from, y, max(from, middle-gap), y+1), Brass)
	Fill(dst, image.Rect(min(to, middle+gap), y, to, y+1), Brass)
	Diamond(dst, image.Pt(middle, y), units(4), Gold)
}

func Fill(dst draw.Image, box image.Rectangle, ink color.Color) {
	draw.Draw(dst, box, image.NewUniform(ink), image.Point{}, draw.Over)
}
