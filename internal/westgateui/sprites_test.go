package westgateui

import (
	"context"
	"image"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/bbs-common/doorctx"
	"github.com/pridkett/bbs-common/kitty"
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
	return openSpriteTerminalWith(t, kitty.FrameCapabilities{}, 100, 40)
}

// openSpriteTerminalWith opens the terminal with the frame features the
// host verified.
func openSpriteTerminalWith(t *testing.T, frames kitty.FrameCapabilities, cols, rows int) *spriteTerminal {
	t.Helper()
	t.Setenv("TERM", "xterm-kitty")
	master, slave, err := pty.Open()
	if err != nil {
		t.Skip("no pty:", err)
	}
	if err := pty.Setsize(master, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows), X: uint16(cols * 10), Y: uint16(rows * 20)}); err != nil {
		t.Fatal(err)
	}
	session, err := door.Open(door.Context{KittyGraphics: true, KittyFrames: frames, Terminal: doorctx.Terminal{Cols: cols, Rows: rows}}, slave, slave, door.Options{})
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
		b.port.Ctx.BaudRate = 9600 // no breathing: the figures hold still for the comparison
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
	b.moves = newMovePlayback(before, after, events, true)
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	term.take() // the receipt itself may change the readout
	b.moves.started = time.Now().Add(-stepDuration)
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

	// Half way through the second step the figure glides between squares:
	// a motion frame moves only its placement, by a pixel offset.
	b.moves.started = time.Now().Add(-stepDuration - stepDuration/2)
	b.motionDirty = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	frame := term.take()
	at, ok := placedAt(frame, figureID(walker), image.Pt(10, 20))
	if !ok || kittytest.Uploaded(frame) {
		t.Fatalf("a glide frame should only move %s: %q", walker, frame)
	}
	square := func(p expedition.Point) image.Point {
		return b.layout.mapPixels.Min.Add(image.Pt(p.X, p.Y).Sub(b.layout.camera.Min).Mul(b.layout.tilePixels))
	}
	from, to := square(route[0]), square(route[1])
	if at.X != from.X || at.Y <= from.Y || at.Y >= to.Y {
		t.Fatalf("mid-glide %s is at %v, want between %v and %v", walker, at, from, to)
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

var placement = regexp.MustCompile(`\x1b\[(\d+);(\d+)H\x1b_Ga=p,([^\x1b]*)\x1b\\`)

// placedAt finds the last placement with ID id in output and returns its
// top-left corner in device pixels.
func placedAt(output string, id uint32, cell image.Point) (image.Point, bool) {
	var at image.Point
	found := false
	for _, m := range placement.FindAllStringSubmatch(output, -1) {
		fields := map[string]int{}
		for _, f := range strings.Split(m[3], ",") {
			if k, v, ok := strings.Cut(f, "="); ok {
				n, _ := strconv.Atoi(v)
				fields[k] = n
			}
		}
		if uint32(fields["p"]) != id {
			continue
		}
		row, _ := strconv.Atoi(m[1])
		col, _ := strconv.Atoi(m[2])
		at, found = image.Pt((col-1)*cell.X+fields["X"], (row-1)*cell.Y+fields["Y"]), true
	}
	return at, found
}
