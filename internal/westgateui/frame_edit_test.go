package westgateui

import (
	"bytes"
	"context"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/bbs-common/doorctx"
	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/kittytest"
)

// An unmeasured terminal cannot map board pixels onto cells, so without
// in-place edits every change resends the whole board.
func TestBoardEditsFramesInPlaceWhenHostVerified(t *testing.T) {
	for _, edit := range []bool{false, true} {
		var out bytes.Buffer
		session, err := door.Open(door.Context{KittyGraphics: true, KittyFrames: kitty.FrameCapabilities{Edit: edit},
			Terminal: doorctx.Terminal{Cols: 100, Rows: 40}}, strings.NewReader(""), &out, door.Options{})
		if err != nil {
			t.Fatal(err)
		}
		g := session.Geometry()
		if g.Measured {
			t.Fatal("test terminal should have an unmeasured cell size")
		}
		b := &board{ctx: context.Background(), port: session}
		b.useHostFrames()
		b.layout = viewport{geometry: g}
		b.layout.panel.Col, b.layout.panel.Row, b.layout.panel.Cols, b.layout.panel.Rows = 1, 1, g.Cells.X, g.Cells.Y
		art := image.NewRGBA(image.Rectangle{Max: g.Pixels})
		if err := b.drawMap(nil, art); err != nil {
			t.Fatal(err)
		}
		full := out.Len()
		out.Reset()
		art.Pix[(40*art.Stride)+40*4] = 255 // one pixel changes on one square
		if err := b.drawMap(nil, art); err != nil {
			t.Fatal(err)
		}
		update := out.String()
		session.Close()
		if !kittytest.Uploaded(update) {
			t.Fatalf("edit=%v: the changed square was not sent", edit)
		}
		inPlace := strings.Contains(update, "a=f")
		if inPlace != edit {
			t.Fatalf("edit=%v: in-place edit sent = %v", edit, inPlace)
		}
		if edit && len(update)*4 > full {
			t.Fatalf("in-place update sent %d bytes, close to the full board's %d", len(update), full)
		}
	}
}
