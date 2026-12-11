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
	if cached := backdrops.lookup(dst, units); cached != nil {
		copyPixels(dst, cached)
		return
	}
	paintBackdrop(dst, units)
	backdrops.store(dst, units)
}

func paintBackdrop(dst draw.Image, units func(int) int) {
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

// Fill composites ink over box. The standard library has no fast path for
// drawing onto *image.NRGBA, so that case blends here with the same integer
// arithmetic draw.Draw would use, giving identical pixels far faster.
func Fill(dst draw.Image, box image.Rectangle, ink color.Color) {
	nrgba, ok := dst.(*image.NRGBA)
	if !ok {
		draw.Draw(dst, box, image.NewUniform(ink), image.Point{}, draw.Over)
		return
	}
	box = box.Intersect(nrgba.Rect)
	if box.Empty() {
		return
	}
	sr, sg, sb, sa := ink.RGBA()
	const m = 0xffff
	if sa == m {
		solid := color.NRGBAModel.Convert(ink).(color.NRGBA)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			row := nrgba.Pix[nrgba.PixOffset(box.Min.X, y):nrgba.PixOffset(box.Max.X, y)]
			for i := 0; i < len(row); i += 4 {
				px := row[i : i+4 : i+4]
				px[0], px[1], px[2], px[3] = solid.R, solid.G, solid.B, solid.A
			}
		}
		return
	}
	a := m - sa
	// Fills land on long runs of one color, so remember the last blend.
	var last, out [4]uint8
	primed := false
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := nrgba.Pix[nrgba.PixOffset(box.Min.X, y):nrgba.PixOffset(box.Max.X, y)]
		for i := 0; i < len(row); i += 4 {
			px := row[i : i+4 : i+4]
			in := [4]uint8{px[0], px[1], px[2], px[3]}
			if !primed || in != last {
				da := uint32(in[3]) * 0x101
				dr := uint32(in[0]) * 0x101 * da / m
				dg := uint32(in[1]) * 0x101 * da / m
				db := uint32(in[2]) * 0x101 * da / m
				r := (dr*a)/m + sr
				g := (dg*a)/m + sg
				b := (db*a)/m + sb
				al := (da*a)/m + sa
				r, g, b, al = r&m, g&m, b&m, al&m
				if al != 0 && al != m {
					r, g, b = r*m/al, g*m/al, b*m/al
				}
				out = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(al >> 8)}
				last, primed = in, true
			}
			px[0], px[1], px[2], px[3] = out[0], out[1], out[2], out[3]
		}
	}
}
