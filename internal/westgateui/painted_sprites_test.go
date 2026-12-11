package westgateui

import (
	"image"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
)

func TestPaintedMastersSupplyEveryEffectLoopAndBird(t *testing.T) {
	opaque := func(img *image.RGBA) int {
		n := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 64 {
				n++
			}
		}
		return n
	}
	for _, kind := range []string{effectArrow, effectFireArrow, effectStone, effectBolt, effectStar, effectWhiff, effectBurst, effectEmber, effectMend, effectBind} {
		for frame := range effectFrames(kind) {
			art, ok := paintedEffect(kind, frame, 3, 41)
			if !ok || opaque(art) == 0 {
				t.Fatalf("%s frame %d is missing from the effects master", kind, frame)
			}
		}
	}
	for _, c := range []struct{ kind, site string }{{ambientWater, ""}, {ambientBanner, expedition.CastleSite}, {ambientBanner, expedition.FerrySite},
		{ambientLight, expedition.TannerySite}, {ambientLight, expedition.LibrarySite}} {
		for frame := range loopFrames {
			if art, ok := paintedLoop(c.kind, c.site, frame, 41); !ok || opaque(art) == 0 {
				t.Fatalf("%s at %s frame %d is missing from the loops master", c.kind, c.site, frame)
			}
		}
	}
	east, _ := paintedBird("crow", 0, false, 64)
	west, _ := paintedBird("crow", 0, true, 64)
	if east == nil || west == nil || artKey(east) == artKey(west) {
		t.Fatal("a bird flying west should be mirrored")
	}
	// A cell the masters lack falls back to the drawing in code.
	if _, ok := (masterSheet{}).cell(0, 0, 0, false, 32); ok {
		t.Fatal("an empty sheet supplied a cell")
	}
	if drawnEffect(effectArrow, 0, 0, 0, 32) == nil {
		t.Fatal("no drawn fallback")
	}
}
