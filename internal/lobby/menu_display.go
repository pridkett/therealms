package lobby

import (
	"errors"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

// menuDisplay borrows one canvas for a sequence of menus. Standalone
// gameplay menus still own and close their individual screens.
type menuDisplay struct {
	*door.Session
	canvas *founderCanvas
}

func (d menuDisplay) withCanvas(draw func(*founderCanvas) error) error {
	if d.canvas == nil {
		return screen.WithKitty(menuPort{d.Session}, func(ks *screen.KittyScreen) (err error) {
			c := newFounderCanvas(ks)
			defer func() { err = errors.Join(err, c.Close()) }()
			return draw(c)
		})
	}
	err := draw(d.canvas)
	if errors.Is(err, screen.ErrUnavailable) {
		// A fallback may need to write text anywhere on the screen.
		if clearErr := d.canvas.tiles.clear(d.Session); clearErr != nil {
			return clearErr
		}
		d.canvas.redraw()
	}
	return err
}

type menuTiles struct {
	frameTiles
	session *door.Session
	epoch   uint64
}

// On large displays the canvas scales down to fit the transfer budget.
// If possible choose a scale that preserves the measured cell aspect
// ratio exactly and keeps each cell an integral number of pixels.
func (c *founderCanvas) Viewport() screen.CanvasViewport {
	v := c.KittyCanvas.Viewport()
	if c.tiles == nil || v.Pixels.X%v.Cells.X == 0 && v.Pixels.Y%v.Cells.Y == 0 {
		return v
	}
	g := c.tiles.session.Geometry()
	if g.Cells == v.Cells && g.Pixels.X%v.Cells.X == 0 && g.Pixels.Y%v.Cells.Y == 0 {
		a, b := g.Pixels.X/v.Cells.X, g.Pixels.Y/v.Cells.Y
		for b != 0 {
			a, b = b, a%b
		}
		unit := g.Pixels.Div(a)
		n := min(v.Pixels.X/unit.X, v.Pixels.Y/unit.Y)
		if n > 0 {
			v.Pixels = unit.Mul(n)
		}
	}
	return v
}

func (c *founderCanvas) paintMenu(s *door.Session, v screen.CanvasViewport, f founderFrame) error {
	if c.Viewport() != v {
		return screen.ErrRedraw
	}
	// Compact text widgets restore the primary screen and mouse modes on exit.
	if !s.AlternateScreen() {
		if _, err := s.Write([]byte("\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1003h\x1b[?1006h")); err != nil {
			return err
		}
	}
	if c.shown != v || c.tiles.epoch != s.KittyEpoch() {
		if err := c.tiles.clear(s); err != nil {
			return err
		}
		c.text.Forget()
		c.tiles.epoch = s.KittyEpoch()
	}
	c.setText(v, f)
	text, dirty := c.text.Take(v.Cells.X)
	if dirty == nil {
		dirty = []image.Rectangle{}
	}
	regions := f.regions
	if regions == nil {
		regions = menuRegions(v)
	}
	wire, err := c.tiles.compose(v, f.Image, regions, text, dirty)
	if err != nil {
		return err
	}
	if c.Viewport() != v {
		c.redraw()
		return screen.ErrRedraw
	}
	if _, err := s.Write([]byte(wire)); err != nil {
		return err
	}
	return s.Flush()
}

func menuRegions(v screen.CanvasViewport) []image.Rectangle {
	// Avoid seams on scaled displays by cutting only at whole pixel edges.
	step := func(n, pixels, cells int) int {
		for n < cells && n*pixels%cells != 0 {
			n++
		}
		return min(n, cells)
	}
	w, h := step(14, v.Pixels.X, v.Cells.X), step(3, v.Pixels.Y, v.Cells.Y)
	var regions []image.Rectangle
	for y := 0; y < v.Cells.Y; y += h {
		for x := 0; x < v.Cells.X; x += w {
			regions = append(regions, image.Rect(x, y, min(x+w, v.Cells.X), min(y+h, v.Cells.Y)))
		}
	}
	return regions
}
