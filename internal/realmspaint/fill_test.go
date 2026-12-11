package realmspaint

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"testing"
)

func TestFillMatchesDrawOverOnNRGBA(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for trial := range 200 {
		base := image.NewNRGBA(image.Rect(-3, 2, 29, 21))
		for i := range base.Pix {
			base.Pix[i] = uint8(rng.UintN(256))
		}
		// Runs of repeated pixels exercise the memoized blend.
		copy(base.Pix[40:], bytes.Repeat(base.Pix[:4], 30))
		ink := color.NRGBA{uint8(rng.UintN(256)), uint8(rng.UintN(256)), uint8(rng.UintN(256)), uint8(rng.UintN(256))}
		if trial%5 == 0 {
			ink.A = 255
		}
		box := image.Rect(rng.IntN(40)-8, rng.IntN(30)-4, rng.IntN(40), rng.IntN(30))
		want := image.NewNRGBA(base.Rect)
		copy(want.Pix, base.Pix)
		draw.Draw(want, box, image.NewUniform(ink), image.Point{}, draw.Over)
		got := image.NewNRGBA(base.Rect)
		copy(got.Pix, base.Pix)
		Fill(got, box, ink)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("trial %d: Fill(%v, %v) differs from draw.Draw", trial, box, ink)
		}
	}
}

func TestCachedBackdropMatchesFreshPaint(t *testing.T) {
	units := func(n int) int { return n * 2 }
	for _, dst := range []draw.Image{image.NewNRGBA(image.Rect(0, 0, 300, 170)), image.NewRGBA(image.Rect(0, 0, 300, 170))} {
		Backdrop(dst, units)
		again := draw.Image(image.NewNRGBA(dst.Bounds()))
		fresh := draw.Image(image.NewNRGBA(dst.Bounds()))
		if _, ok := dst.(*image.RGBA); ok {
			again, fresh = image.NewRGBA(dst.Bounds()), image.NewRGBA(dst.Bounds())
		}
		Backdrop(again, units)
		paintBackdrop(fresh, units)
		pix := func(img draw.Image) []uint8 {
			if n, ok := img.(*image.NRGBA); ok {
				return n.Pix
			}
			return img.(*image.RGBA).Pix
		}
		if !bytes.Equal(pix(again), pix(fresh)) || !bytes.Equal(pix(dst), pix(fresh)) {
			t.Fatalf("cached %T backdrop differs from a fresh paint", dst)
		}
	}
}
