package westgateui

import (
	"image"
	"os"
	"testing"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/therealms/internal/kittytest"
)

func TestCompactBoardPlacesSpritesOnAPaddedMap(t *testing.T) {
	const cols, rows = 50, 20
	render := func(composite bool) (*image.RGBA, *board) {
		term := openSpriteTerminalWith(t, kitty.FrameCapabilities{}, cols, rows)
		b := spriteBoard(t, term, composite)
		b.port.Ctx.BaudRate = 9600 // no breathing: the figures hold still for the comparison
		if b.layout.decorated() || !b.layout.padded() {
			t.Fatalf("a %d×%d terminal should use the padded compact map: %+v", cols, rows, b.layout)
		}
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		if b.spriteMode == composite {
			t.Fatalf("composite=%v: sprite mode %v", composite, b.spriteMode)
		}
		screen := kittytest.New(cols, rows, image.Pt(10, 20))
		screen.Write(term.take())
		if screen.Errors() != 0 {
			t.Fatalf("composite=%v: terminal rejected %d Kitty commands", composite, screen.Errors())
		}
		return screen.Image(), b
	}
	painted, _ := render(true)
	placed, b := render(false)
	differing := 0
	for i := range placed.Pix {
		if d := int(placed.Pix[i]) - int(painted.Pix[i]); d > 3 || d < -3 {
			differing++
		}
	}
	if differing > 0 {
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			writePNG(t, dir+"/compact-painted.png", painted)
			writePNG(t, dir+"/compact-placed.png", placed)
		}
		t.Fatalf("%d channels differ between the placed and painted compact map", differing)
	}

	// A click on a figure's cell still finds the figure's square.
	actor := b.data.Actors[0]
	square := b.layout.mapPixels.Min.Add(image.Pt(actor.At.X, actor.At.Y).Sub(b.layout.camera.Min).Mul(b.layout.tilePixels))
	middle := square.Add(image.Pt(b.layout.tilePixels/2, b.layout.tilePixels/2))
	if got, ok := b.layout.hit(middle.X/10+1, middle.Y/20+1); !ok || got != actor.At {
		t.Fatalf("a click on %s at %v hit %v (%v)", actor.Name, actor.At, got, ok)
	}
}
