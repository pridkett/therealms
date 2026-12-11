package westgateui

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/pridkett/therealms/internal/expedition"
)

// A figure that has fallen lies on its side, drained of colour, so a glance
// at the board tells the living from the dead. Art with its own fallen pose
// (the roadside runners, the signature foes) keeps it.

// showsFallen reports whether actor should be drawn lying down: it is dead
// and its art has no fallen pose of its own.
func (a artwork) showsFallen(actor expedition.Actor, threat *expedition.Threat, frame string) bool {
	if actor.Condition() != expedition.Dead || ambushActorSprite(a.runners, actor) != nil || creatureSheetID(actor) != "" {
		return false
	}
	return actor.Figure != nil || !strings.HasSuffix(signatureActorFrame(actor, threat, frame), "-fallen")
}

// fallen turns a standing figure onto its side, head to the west, or a
// beast (a figure wider than tall that is not a person) onto its back, and greys it. The body lies along the bottom of the square where its feet
// stood, so it stays on its own square.
func fallen(src *image.RGBA, person bool) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	// Where the figure is, so it can be laid down in place.
	box := image.Rectangle{Min: image.Pt(w, h)}
	for y := range h {
		for x := range w {
			if src.RGBAAt(b.Min.X+x, b.Min.Y+y).A >= 32 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if box.Empty() {
		return out
	}
	if !person && box.Dx() > box.Dy() {
		// A beast on four legs rolls onto its back, legs in the air.
		for y := range box.Dy() {
			for x := range box.Dx() {
				c := src.RGBAAt(b.Min.X+box.Min.X+x, b.Min.Y+box.Min.Y+y)
				if c.A != 0 {
					out.SetRGBA(box.Min.X+x, box.Max.Y-1-y, greyed(c))
				}
			}
		}
		return out
	}
	// Turned a quarter anticlockwise: its height runs along the ground.
	// Lying it is as long as it stood tall, centred, its back on the line
	// its feet stood on.
	length, depth := box.Dy(), box.Dx()
	left := (w - length) / 2
	floor := box.Max.Y
	top := floor - depth
	for y := range box.Dy() {
		for x := range box.Dx() {
			c := src.RGBAAt(b.Min.X+box.Min.X+x, b.Min.Y+box.Min.Y+y)
			if c.A == 0 {
				continue
			}
			// (x, y) in the standing figure lands at (y, depth-1-x) lying,
			// so the head (small y) goes west.
			ox, oy := left+y, top+depth-1-x
			if ox < 0 || ox >= w || oy < 0 || oy >= h {
				continue
			}
			out.SetRGBA(ox, oy, greyed(c))
		}
	}
	return out
}

// greyed drains most of a colour and darkens it, keeping its alpha. The
// colour is premultiplied, and so is a darker grey of it.
func greyed(c color.RGBA) color.RGBA {
	grey := (int(c.R)*30 + int(c.G)*59 + int(c.B)*11) / 100
	mix := func(v uint8) uint8 { return uint8((int(v)*35 + grey*65) / 100 * 62 / 100) }
	return color.RGBA{R: mix(c.R), G: mix(c.G), B: mix(c.B), A: c.A}
}

// layDown draws a fallen figure: the standing art, laid on its side.
func layDown(dst draw.Image, at image.Point, size int, person bool, standing func(*image.RGBA)) {
	tile := image.NewRGBA(image.Rect(0, 0, size, size))
	standing(tile)
	lying := fallen(tile, person)
	draw.Draw(dst, lying.Bounds().Add(at), lying, image.Point{}, draw.Over)
}
