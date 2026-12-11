package westgateui

import (
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

// firstPersonBoard is the ambush in first person, looking east from Ida with
// the runners ahead of her.
func firstPersonBoard(t *testing.T, term *spriteTerminal, composite bool) *board {
	t.Helper()
	b := spriteBoard(t, term, composite)
	b.port.Ctx.BaudRate = 9600 // no breathing: the figures hold still for comparisons
	eye := sceneFocus(b.data)
	b.firstPerson, b.facing = true, 1
	// Spread the runners down the road ahead.
	for i := range b.data.Actors {
		a := &b.data.Actors[i]
		switch a.ID {
		case "brush-runner":
			a.At = expedition.Point{X: eye.X + 4, Y: eye.Y}
		case "ridge-runner":
			a.At = expedition.Point{X: eye.X + 2, Y: eye.Y + 1}
		}
	}
	for x := eye.X; x <= eye.X+6; x++ {
		for y := eye.Y - 1; y <= eye.Y+1; y++ {
			b.data.Tiles[y-1][x-1] = expedition.Tile{Passable: true}
		}
	}
	b.layout = arrangeTactical(term.session.Geometry(), image.Rectangle{}, eye, true)
	return b
}

func renderFirstPerson(t *testing.T, composite bool) (*image.RGBA, string, *board, *spriteTerminal) {
	t.Helper()
	term := openSpriteTerminal(t)
	b := firstPersonBoard(t, term, composite)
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
		t.Fatalf("composite=%v: the terminal rejected %d Kitty commands", composite, screen.Errors())
	}
	return screen.Image(), out, b, term
}

func TestFirstPersonFiguresAreScaledBillboards(t *testing.T) {
	painted, _, _, _ := renderFirstPerson(t, true)
	placed, out, b, _ := renderFirstPerson(t, false)
	if !strings.Contains(out, ",c=") || !strings.Contains(out, ",r=") {
		t.Fatal("the figures should be placed scaled by the terminal")
	}
	// The billboards stand where the painted figures stood. The terminal
	// scales smoothly where the painted view doubles pixels, so compare the
	// map as a whole.
	m := b.layout.mapPixels
	var total, far int
	for y := m.Min.Y; y < m.Max.Y; y++ {
		for x := m.Min.X; x < m.Max.X; x++ {
			p, q := placed.RGBAAt(x, y), painted.RGBAAt(x, y)
			d := abs(int(p.R)-int(q.R)) + abs(int(p.G)-int(q.G)) + abs(int(p.B)-int(q.B))
			total += d
			if d > 120 {
				far++
			}
		}
	}
	area := m.Dx() * m.Dy()
	if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
		writePNG(t, dir+"/fp-painted.png", painted)
		writePNG(t, dir+"/fp-placed.png", placed)
	}
	t.Logf("mean difference %.2f, %d of %d pixels far apart", float64(total)/float64(area), far, area)
	if float64(total)/float64(area) > 4 || far > area/100 {
		t.Fatalf("billboards strayed from the painted figures: mean %.2f, %d far pixels", float64(total)/float64(area), far)
	}
}

func TestFirstPersonFoeAdvancesWithPlacementsOnly(t *testing.T) {
	_, first, b, term := renderFirstPerson(t, false)
	screen := kittytest.New(100, 40, image.Pt(10, 20))
	screen.Write(first)
	eye := sceneFocus(b.data)
	before := slices.Clone(b.data.Actors)
	after := b.data
	after.Actors = slices.Clone(after.Actors)
	var events []expedition.Event
	for i := range after.Actors {
		if after.Actors[i].ID == "brush-runner" {
			after.Actors[i].At = expedition.Point{X: eye.X + 2, Y: eye.Y}
			events = []expedition.Event{{Kind: "move", Actor: "brush-runner", At: expedition.Point{X: eye.X + 3, Y: eye.Y}},
				{Kind: "move", Actor: "brush-runner", At: expedition.Point{X: eye.X + 2, Y: eye.Y}}}
		}
	}
	b.data = after
	b.moves = newMovePlayback(before, after, events, true)
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	screen.Write(term.take())
	var widths []int
	uploads := 0
	for _, f := range []float64{.25, .75, 1.25, 1.75} {
		b.moves.started = time.Now().Add(-time.Duration(f * float64(stepDuration)))
		if n := b.moves.step(time.Now()); n != b.movesShown {
			b.repaint, b.focusDirty = true, true
		} else {
			b.motionDirty = true
		}
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		frame := term.take()
		if kittytest.Uploaded(frame) {
			uploads++
		}
		screen.Write(frame)
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			writePNG(t, dir+"/fp-advance-"+strconvU(uint32(len(widths)))+".png", screen.Image())
		}
		width, ok := placedCols(frame, figureID("brush-runner"))
		if !ok {
			t.Fatalf("step %v did not move the runner: %q", f, frame)
		}
		widths = append(widths, width)
		t.Logf("step %v: %d bytes, runner %d cells wide", f, len(frame), width)
	}
	// The runner's art is shaded by the square it is nearest, so walking
	// two squares changes it at most twice.
	if uploads > 2 {
		t.Fatalf("the walk sent art %d times", uploads)
	}
	if !slices.IsSorted(widths) || widths[0] == widths[len(widths)-1] {
		t.Fatalf("the runner should grow as it nears: %v", widths)
	}
}

// placedCols finds the box width in cells of the last placement p=id.
func placedCols(output string, id uint32) (int, bool) {
	cols, found := 0, false
	for _, cmd := range strings.Split(output, "\x1b_G") {
		if !strings.HasPrefix(cmd, "a=p,") || !strings.Contains(cmd, ",p="+strconvU(id)+",") {
			continue
		}
		for _, f := range strings.Split(strings.SplitN(cmd, "\x1b", 2)[0], ",") {
			if v, ok := strings.CutPrefix(f, "c="); ok {
				cols, found = atoiOr(v), true
			}
		}
	}
	return cols, found
}

func atoiOr(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func TestFirstPersonWallsCutBillboards(t *testing.T) {
	render := func(composite bool) (*image.RGBA, *board) {
		term := openSpriteTerminal(t)
		b := firstPersonBoard(t, term, composite)
		eye := sceneFocus(b.data)
		// A tree trunk a square ahead and to the right hides part of the
		// ridge runner behind it.
		b.data.Tiles[eye.Y][eye.X] = expedition.Tile{Kind: expedition.Wall, Opaque: true}
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		screen := kittytest.New(100, 40, image.Pt(10, 20))
		screen.Write(term.take())
		return screen.Image(), b
	}
	painted, _ := render(true)
	placed, b := render(false)
	s, ok := b.billboard(actorNamed(b.figureScene, "ridge-runner"), squareCentre(actorNamed(b.figureScene, "ridge-runner").At), time.Now())
	if !ok || !strings.Contains(s.name[strings.LastIndex(s.name, "/"):], "x") {
		t.Fatalf("the ridge runner should be cut by the wall: %q %v", s.name, ok)
	}
	m := b.layout.mapPixels
	var total int
	for y := m.Min.Y; y < m.Max.Y; y++ {
		for x := m.Min.X; x < m.Max.X; x++ {
			p, q := placed.RGBAAt(x, y), painted.RGBAAt(x, y)
			total += abs(int(p.R)-int(q.R)) + abs(int(p.G)-int(q.G)) + abs(int(p.B)-int(q.B))
		}
	}
	if mean := float64(total) / float64(m.Dx()*m.Dy()); mean > 4 {
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			writePNG(t, dir+"/fp-cut-painted.png", painted)
			writePNG(t, dir+"/fp-cut-placed.png", placed)
		}
		t.Fatalf("the cut billboard strayed from the painted view: mean %.2f", mean)
	}
}

func TestFirstPersonShotsAndSpellsStandInDepth(t *testing.T) {
	_, _, b, term := renderFirstPerson(t, false)
	eye := sceneFocus(b.data)
	runner := actorNamed(b.data, "brush-runner")
	events := []expedition.Event{
		{Kind: "hit", Actor: b.data.Actors[0].ID, Target: runner.ID, At: runner.At, Amount: 3, Text: "Ida hits Brush runner with shortbow for 3.", Cue: "hit"},
		{Kind: "spell_released", Actor: b.data.Actors[0].ID, At: expedition.Point{X: eye.X + 3, Y: eye.Y}, Text: "Ida releases Fireball."},
	}
	b.data.Revision++
	b.moves = newMovePlayback(b.data.Actors, b.data, events, true)
	shot, burst := b.moves.effects[0], b.moves.effects[2]
	at := func(e effect, f float64) string {
		b.moves.started = time.Now().Add(-e.start - time.Duration(f*float64(e.length)))
		b.motionDirty = true
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
		return term.take()
	}
	b.repaint = true
	at(shot, .1)
	early, ok1 := placedCols(at(shot, .4), spriteDepthEffect)
	late, ok2 := placedCols(at(shot, .9), spriteDepthEffect)
	if !ok1 || !ok2 || late >= early {
		t.Fatalf("an arrow flying away should shrink: %d then %d cells", early, late)
	}
	ring := at(burst, .5)
	var squashed bool
	for _, cmd := range strings.Split(ring, "\x1b_G") {
		if strings.HasPrefix(cmd, "a=p,") && strings.Contains(cmd, ",p="+strconvU(spriteDepthEffect+1)+",") {
			cols, rows := fieldOf(cmd, "c="), fieldOf(cmd, "r=")
			w, h := fieldOf(cmd, "w="), fieldOf(cmd, "h=")
			// Cells are twice as tall as wide; a ring lying flat is drawn
			// much wider than tall.
			squashed = cols*10*h > 2*rows*20*w
		}
	}
	if !squashed {
		t.Fatalf("the spell's ring should lie flat on the floor: %q", ring)
	}
	b.moves.started = time.Now().Add(-time.Minute)
	b.repaint = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	if out := term.take(); !strings.Contains(out, "a=d") {
		t.Fatal("the effects should leave once played")
	}
}

func actorNamed(scene world.WestgateScene, id string) expedition.Actor {
	for _, a := range scene.Actors {
		if a.ID == id {
			return a
		}
	}
	return expedition.Actor{}
}

func fieldOf(cmd, key string) int {
	for _, f := range strings.Split(strings.SplitN(cmd, "\x1b", 2)[0], ",") {
		if v, ok := strings.CutPrefix(f, key); ok {
			return atoiOr(v)
		}
	}
	return 0
}

func TestScaledAxisSizesContentToThePixel(t *testing.T) {
	for _, c := range []struct{ at, d, m, cell int }{{37, 50, 128, 10}, {5, 11, 64, 10}, {200, 333, 128, 20}, {40, 10, 64, 10}} {
		start, cells, src0, src, ok := scaledAxis(c.at, c.d, c.m, c.cell, 1000)
		if !ok {
			t.Fatalf("%+v: no fit", c)
		}
		scale := float64(cells*c.cell) / float64(src)
		left := float64(start) + float64(c.m/2-src0)*scale
		width := float64(c.m) * scale
		if math.Abs(left-float64(c.at)) > 1 || math.Abs(width-float64(c.d)) > 1.5 {
			t.Fatalf("%+v: content at %.1f, %.1f wide", c, left, width)
		}
	}
	if _, _, _, _, ok := scaledAxis(5, 4, 64, 10, 1000); ok {
		t.Fatal("content under half a cell cannot be fitted")
	}
	if _, _, _, _, ok := scaledAxis(-5, 50, 64, 10, 1000); ok {
		t.Fatal("a box hanging off the screen cannot be placed")
	}
}

func TestScaledSpritesOffTheScreenAreDrawnHere(t *testing.T) {
	var l spriteLayer
	art := padded(image.NewRGBA(image.Rect(0, 0, 64, 64)))
	out, err := l.presentScaled([]scaledSprite{{id: 1, art: art, at: image.Rect(-30, 10, 70, 110), name: "a"}}, image.Pt(10, 20), image.Pt(400, 400))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, ",c=") || !kittytest.Uploaded(out) {
		t.Fatalf("a sprite hanging off the left edge should be sent cut, at its size: %q", out[:min(len(out), 120)])
	}
}
