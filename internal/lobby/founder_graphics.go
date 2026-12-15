package lobby

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/pointer"
	"github.com/pridkett/therealms/internal/realmspaint"
	imagescale "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

var (
	founderInk   = color.NRGBA{15, 25, 33, 255}
	founderPanel = color.NRGBA{24, 39, 47, 255}
	founderWell  = color.NRGBA{19, 32, 41, 255}
	founderLine  = color.NRGBA{72, 90, 92, 255}
	founderGold  = color.NRGBA{240, 193, 111, 255}
	founderPaper = color.NRGBA{251, 235, 205, 255}
	founderMuted = color.NRGBA{175, 198, 192, 255}
	founderDim   = color.NRGBA{119, 144, 146, 255}
	founderFocus = color.NRGBA{58, 62, 54, 255}
)

type founderControl struct {
	box           image.Rectangle
	focus, action door.Key
}

type founderFrame struct {
	image.Image
	controls []founderControl
	order    []door.Key
	text     []string
	regions  []image.Rectangle
	pane     *actionPane
}

func (f founderFrame) hit(point image.Point) (founderControl, bool) {
	for _, control := range f.controls {
		if point.In(control.box) {
			return control, true
		}
	}
	return founderControl{}, false
}

func founderGraphicChoice(terminal menuDisplay, start door.Key, frame func(image.Point, door.Key) (founderFrame, error),
	shortcut func(key, focus door.Key) door.Key, retain func(action, focus door.Key) (door.Key, bool, error)) (door.Key, door.Key, error) {
	return chooseFounderCanvas(terminal, start, image.Pt(48, 16), frame, shortcut, retain)
}

func chooseFounderCanvas(terminal menuDisplay, start door.Key, minimum image.Point, frame func(image.Point, door.Key) (founderFrame, error),
	shortcut func(key, focus door.Key) door.Key, retain func(action, focus door.Key) (door.Key, bool, error)) (chosen, lastFocus door.Key, err error) {
	lastFocus = start
	err = terminal.withCanvas(func(canvas *founderCanvas) (err error) {
		for {
			viewport := canvas.Viewport()
			if viewport.Cells.X < minimum.X || viewport.Cells.Y < minimum.Y {
				return screen.ErrUnavailable
			}
			view, err := frame(viewport.Pixels, lastFocus)
			if err != nil {
				return err
			}
			if err := paintFounderFrame(terminal.Session, canvas, viewport, view); errors.Is(err, screen.ErrRedraw) {
				continue
			} else if err != nil {
				return err
			}
			key, focus, err := readFounderFrame(terminal.Session, canvas, viewport, view, lastFocus, shortcut)
			lastFocus = focus
			if err != nil {
				return err
			}
			if key == 0 {
				continue
			}
			if retain != nil {
				focus, handled, err := retain(key, focus)
				if err != nil {
					return err
				}
				if handled {
					lastFocus = focus
					continue
				}
			}
			chosen = key
			return nil
		}
	})
	return chosen, lastFocus, err
}

func readFounderFrame(terminal *door.Session, canvas *founderCanvas, viewport screen.CanvasViewport, view founderFrame, focus door.Key,
	shortcut func(key, focus door.Key) door.Key) (door.Key, door.Key, error) {
	for {
		key, err := terminal.GetKey()
		if err == nil {
			key, err = pointer.Latest(terminal, key)
		}
		if err != nil {
			return 0, focus, err
		}
		if key == door.KeyResize || key == screen.Redraw || canvas.Viewport() != viewport {
			canvas.redraw()
			return 0, focus, nil
		}
		if view.pane != nil && view.pane.navigate(key, viewport) {
			doorsound.Cue("ui-move")
			return 0, view.order[view.pane.bar.Selected], nil
		}
		if x, y, hover := key.MouseHover(); hover {
			pt, valid := viewport.Point(x, y)
			hit, ok := view.hit(pt)
			if valid && ok && hit.focus != focus {
				return 0, hit.focus, nil
			}
			continue
		}
		if x, y, wheel, click := key.Mouse(); click {
			pt, valid := viewport.Point(x, y)
			hit, ok := view.hit(pt)
			if valid && ok && wheel == 0 {
				menuCue(hit.action)
				return hit.action, hit.focus, nil
			}
			continue
		}
		if key >= 'a' && key <= 'z' {
			key -= 'a' - 'A'
		}
		if shortcut != nil {
			if selected := shortcut(key, focus); selected != 0 {
				menuCue(selected)
				return selected, focus, nil
			}
		}
		switch key {
		case door.KeyEsc, 'Q':
			doorsound.Cue("ui-back")
			return 'B', focus, nil
		case door.KeyEnter, ' ':
			menuCue(focus)
			return focus, focus, nil
		case door.KeyDown, door.KeyRight, door.KeyTab, door.KeyUp, door.KeyLeft:
			step := 1
			if key == door.KeyUp || key == door.KeyLeft {
				step = -1
			}
			i := slices.Index(view.order, focus)
			doorsound.Cue("ui-move")
			return 0, view.order[(max(0, i)+step+len(view.order))%len(view.order)], nil
		default:
			if slices.Contains(view.order, key) {
				menuCue(key)
				return key, key, nil
			}
		}
	}
}

// founderCanvas presents founder-style frames through the shared Kitty
// frame, so each update sends only the cells that changed.
type founderCanvas struct {
	*screen.KittyCanvas
	text  realmspaint.TextRows
	shown screen.CanvasViewport
	buf   *image.NRGBA
	tiles *menuTiles
}

func newFounderCanvas(ks *screen.KittyScreen) *founderCanvas {
	return &founderCanvas{KittyCanvas: ks.Canvas()}
}

func paintFounderFrame(terminal *door.Session, canvas *founderCanvas, viewport screen.CanvasViewport, frame founderFrame) error {
	if canvas.tiles != nil {
		if err := canvas.paintMenu(terminal, viewport, frame); err != nil {
			return err
		}
		doorsound.Settle()
		return nil
	}
	canvas.setText(viewport, frame)
	if err := canvas.writeText(terminal, viewport); err != nil {
		return err
	}
	if err := canvas.present(viewport, frame.Image); err != nil {
		return err
	}
	// Music waits for a visible frame so its upload never delays one.
	doorsound.Settle()
	return nil
}

func (canvas *founderCanvas) setText(viewport screen.CanvasViewport, frame founderFrame) {
	// Give text-mode capture and terminal assistive tools the same current
	// content underneath the opaque canvas. The graphical controls are the
	// pointer targets.
	if viewport != canvas.shown {
		canvas.text.Forget()
		canvas.shown = viewport
	}
	lines := realmspaint.Rows(frame.text, viewport.Cells.X-1, viewport.Cells.Y)
	for row := 1; row <= viewport.Cells.Y; row++ {
		line := ""
		if row <= len(lines) {
			line = lines[row-1]
		}
		canvas.text.Set(1, row, line)
	}
}

func (c *founderCanvas) writeText(terminal *door.Session, viewport screen.CanvasViewport) error {
	out, erased := c.text.Take(viewport.Cells.X)
	if out == "" {
		return nil
	}
	if _, err := terminal.Write([]byte(out)); err != nil {
		return err
	}
	c.Refresh(realmspaint.CellPixels(erased, image.Rect(1, 1, viewport.Cells.X+1, viewport.Cells.Y+1), viewport.Pixels)...)
	return terminal.Flush()
}

// redraw resends the whole frame and its text after the terminal was
// resized or the host drew over the screen.
func (c *founderCanvas) redraw() {
	c.shown = screen.CanvasViewport{}
	c.Invalidate()
	c.text.Forget()
}

// present sends the cells of art that differ from the last frame.
func (c *founderCanvas) present(viewport screen.CanvasViewport, art image.Image) error {
	c.buf = realmspaint.NRGBA(art, c.buf)
	_, err := c.Present(viewport, c.buf, nil)
	return err
}

type founderType struct {
	pixels int
	bold   bool
}

type founderPainter struct {
	*image.NRGBA
	scale float64
	faces map[founderType]font.Face
}

func newFounderPainter(size image.Point) *founderPainter {
	p := &founderPainter{NRGBA: image.NewNRGBA(image.Rectangle{Max: size}),
		scale: min(float64(size.X)/720, float64(size.Y)/400), faces: map[founderType]font.Face{}}
	p.fill(p.Bounds(), founderInk)
	return p
}

func (p *founderPainter) u(n int) int { return max(1, int(float64(n)*p.scale+.5)) }

func (p *founderPainter) close() {
	for _, face := range p.faces {
		_ = face.Close()
	}
}

func (p *founderPainter) face(size int, bold bool) font.Face {
	key := founderType{p.u(size), bold}
	if found := p.faces[key]; found != nil {
		return found
	}
	face := realmspaint.Face(key.pixels, bold)
	p.faces[key] = face
	return face
}

func (p *founderPainter) fill(box image.Rectangle, ink color.Color) {
	realmspaint.Fill(p.NRGBA, box, ink)
}

func (p *founderPainter) panel(box image.Rectangle, paper, border color.Color) {
	p.fill(box, border)
	p.fill(box.Inset(p.u(1)), paper)
}

func (p *founderPainter) write(box image.Rectangle, label string, size int, bold bool, ink color.Color, center bool) {
	face := p.face(size, bold)
	line := strings.TrimSpace(label)
	runes := []rune(line)
	for len(runes) > 0 && font.MeasureString(face, line).Ceil() > box.Dx() {
		runes = runes[:len(runes)-1]
		line = string(runes) + "…"
	}
	x := box.Min.X
	if center {
		x += (box.Dx() - font.MeasureString(face, line).Ceil()) / 2
	}
	metrics := face.Metrics()
	y := box.Min.Y + (box.Dy()-metrics.Height.Ceil())/2 + metrics.Ascent.Ceil()
	d := font.Drawer{Dst: p.NRGBA.SubImage(box.Intersect(p.Bounds())).(*image.NRGBA), Src: image.NewUniform(ink), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(line)
}

func (p *founderPainter) paragraph(box image.Rectangle, label string, size int, ink color.Color) {
	var line string
	row := box.Min.Y
	lineHeight := p.u(size + 5)
	face := p.face(size, false)
	write := func() {
		if row+lineHeight <= box.Max.Y {
			p.write(image.Rect(box.Min.X, row, box.Max.X, row+lineHeight), line, size, false, ink, false)
		}
		row += lineHeight
	}
	for _, word := range strings.Fields(label) {
		candidate := strings.TrimSpace(line + " " + word)
		if line != "" && font.MeasureString(face, candidate).Ceil() > box.Dx() {
			write()
			line = word
		} else {
			line = candidate
		}
	}
	if line != "" {
		write()
	}
}

func (p *founderPainter) illustration(box image.Rectangle, img image.Image, scaler imagescale.Scaler) {
	src := img.Bounds()
	ratio := min(float64(box.Dx())/float64(src.Dx()), float64(box.Dy())/float64(src.Dy()))
	size := image.Pt(int(float64(src.Dx())*ratio), int(float64(src.Dy())*ratio))
	origin := box.Min.Add(box.Size().Sub(size).Div(2))
	scaler.Scale(p.NRGBA, image.Rectangle{Min: origin, Max: origin.Add(size)}, img, src, draw.Over, nil)
}

// menuCue sounds a chosen control: Back closes, anything else selects.
// Pointer hover stays silent; only deliberate focus moves tick.
func menuCue(action door.Key) {
	if action == 'B' {
		doorsound.Cue("ui-back")
	} else {
		doorsound.Cue("ui-select")
	}
}
