package westgateui

import (
	"context"
	"image"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/bbs-common/doorctx"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

// spriteTerminal is a measured 100×40 terminal of 10×20-pixel cells.
type spriteTerminal struct {
	session *door.Session
	mu      sync.Mutex
	out     strings.Builder
}

func openSpriteTerminal(t *testing.T) *spriteTerminal {
	t.Helper()
	t.Setenv("TERM", "xterm-kitty")
	master, slave, err := pty.Open()
	if err != nil {
		t.Skip("no pty:", err)
	}
	if err := pty.Setsize(master, &pty.Winsize{Cols: 100, Rows: 40, X: 1000, Y: 800}); err != nil {
		t.Fatal(err)
	}
	session, err := door.Open(door.Context{KittyGraphics: true, Terminal: doorctx.Terminal{Cols: 100, Rows: 40}}, slave, slave, door.Options{})
	if err != nil {
		t.Fatal(err)
	}
	term := &spriteTerminal{session: session}
	go func() {
		buf := make([]byte, 1<<16)
		for {
			n, err := master.Read(buf)
			term.mu.Lock()
			term.out.Write(buf[:n])
			term.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		session.Close()
		_ = slave.Close()
		_ = master.Close()
	})
	return term
}

// take waits for output to settle and returns what arrived since last time.
func (s *spriteTerminal) take() string {
	last := -1
	for range 100 {
		time.Sleep(10 * time.Millisecond)
		s.mu.Lock()
		n := s.out.Len()
		s.mu.Unlock()
		if n == last {
			break
		}
		last = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.out.String()
	s.out.Reset()
	return out
}

func spriteBoard(t *testing.T, term *spriteTerminal, composite bool) *board {
	t.Helper()
	assets, err := loadAmbushArt(artwork{})
	if err != nil {
		t.Fatal(err)
	}
	state, err := expedition.NewSignature(expedition.AmbushSite, expedition.SignatureNorth, nil, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	scene := world.WestgateScene{Site: expedition.AmbushSite, Title: "Roadside ambush", Actors: state.VisibleActors(),
		Active: state.Active, Round: state.Round, Initiative: state.VisibleInitiative(), Revision: 1}
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			row = append(row, state.ObservedTile(expedition.Point{X: x, Y: y}))
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	b := &board{ctx: context.Background(), port: term.session, data: scene, assets: assets, focus: sceneFocus(scene),
		repaint: true, focusDirty: true, paintFigures: composite}
	g := term.session.Geometry()
	if !g.Measured {
		t.Skip("the pty did not report its pixel size")
	}
	b.layout = arrangeTactical(g, image.Rectangle{}, b.focus, false)
	b.path.Steps = []expedition.Point{{X: b.focus.X + 1, Y: b.focus.Y}, {X: b.focus.X + 2, Y: b.focus.Y}}
	return b
}

func TestBoardPlacesFiguresFromASpriteSheet(t *testing.T) {
	render := func(composite bool) (*image.RGBA, string, *board, *spriteTerminal) {
		term := openSpriteTerminal(t)
		b := spriteBoard(t, term, composite)
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		if b.spriteMode == composite {
			t.Fatalf("composite=%v: sprite mode %v", composite, b.spriteMode)
		}
		out := term.take()
		screen := kittytest.New(100, 40, image.Pt(10, 20))
		screen.Write(out)
		if screen.Errors() != 0 {
			t.Fatalf("composite=%v: terminal rejected %d Kitty commands", composite, screen.Errors())
		}
		return screen.Image(), out, b, term
	}
	painted, _, _, _ := render(true)
	placed, first, b, term := render(false)
	if !strings.Contains(first, "a=p") || !strings.Contains(first, ",x=") {
		t.Fatal("figures were not placed from a sheet")
	}
	// The sprites land where the painted figures were, up to rounding.
	differing := 0
	for i := range placed.Pix {
		d := int(placed.Pix[i]) - int(painted.Pix[i])
		if d > 3 || d < -3 {
			differing++
		}
	}
	if differing > 0 {
		if os.Getenv("SPRITE_DUMP") != "" {
			writePNG(t, os.Getenv("SPRITE_DUMP")+"/painted.png", painted)
			writePNG(t, os.Getenv("SPRITE_DUMP")+"/placed.png", placed)
		}
		t.Fatalf("%d channel values differ between placed and painted figures", differing)
	}

	// While a receipt's moves play back, each step moves a placement and
	// sends no image at all.
	before := slices.Clone(b.data.Actors)
	var walker string
	var route []expedition.Point
	for _, a := range b.data.Actors {
		one, two := expedition.Point{X: a.At.X, Y: a.At.Y + 1}, expedition.Point{X: a.At.X, Y: a.At.Y + 2}
		if image.Pt(two.X, two.Y).In(b.layout.camera) && sceneTile(b.data, one).Passable && sceneTile(b.data, two).Passable &&
			!occupied(b.data, one) && !occupied(b.data, two) {
			walker, route = a.ID, []expedition.Point{one, two}
			break
		}
	}
	if walker == "" {
		t.Fatal("no figure could walk south")
	}
	after := b.data
	after.Actors = slices.Clone(after.Actors)
	for i := range after.Actors {
		if after.Actors[i].ID == walker {
			after.Actors[i].At = route[1]
		}
	}
	events := []expedition.Event{{Kind: "move", Actor: walker, At: route[0]}, {Kind: "move", Actor: walker, At: route[1]}}
	b.data = after
	b.moves = newMovePlayback(before, after, events)
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	term.take() // the receipt itself may change the readout
	b.moves.started = b.moves.started.Add(-stepDuration)
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	step := term.take()
	if kittytest.Uploaded(step) {
		t.Fatalf("a step uploaded an image (%d bytes)", len(step))
	}
	if !strings.Contains(step, "a=p") || len(step) > 200 {
		t.Fatalf("a step sent %d bytes: %q", len(step), step)
	}

	// A notice covers the board: the figures go back into its image and the
	// sprites, which would sit over the dialog, are taken away.
	b.moves = nil
	b.showNotice("The ridge runner falls", "It does not get up.")
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	if b.spriteMode || !strings.Contains(term.take(), "a=d") {
		t.Fatal("sprites stayed over the notice")
	}
}

func occupied(data world.WestgateScene, p expedition.Point) bool {
	for _, a := range data.Actors {
		if a.At == p {
			return true
		}
	}
	return false
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	data, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
