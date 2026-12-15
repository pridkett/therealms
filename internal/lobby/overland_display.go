package lobby

import (
	"errors"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
)

// Keep the chart on screen while the next move resolves. The map is already
// composited (terrain, fog, roads, labels and party), so key the cache by
// actual rendered pixels, never by location or the identity of a hex.
type overlandDisplay struct {
	*founderCanvas
	tiles chartTiles
	epoch uint64
	force bool
}

func (c *overlandDisplay) close(terminal *door.Session) error {
	return errors.Join(c.tiles.clear(terminal), c.Close())
}

func (c *overlandDisplay) paint(terminal *door.Session, v screen.CanvasViewport, frame overlandFrame) error {
	if c.Viewport() != v {
		return screen.ErrRedraw
	}
	if c.force || c.shown != v || c.epoch != terminal.KittyEpoch() {
		if err := c.close(terminal); err != nil {
			return err
		}
		c.redraw()
		c.force = false
		c.epoch = terminal.KittyEpoch()
	}
	// A scaled viewport with fractional cells would introduce seams at
	// tile edges. The original full-canvas path handles that geometry.
	if v.Pixels.X%v.Cells.X != 0 || v.Pixels.Y%v.Cells.Y != 0 {
		return paintFounderFrame(terminal, c.founderCanvas, v, frame.founderFrame)
	}
	if err := c.StopAnimation(); err != nil {
		return err
	}
	c.setText(v, frame.founderFrame)
	text, _ := c.text.Take(v.Cells.X)
	wire, err := c.tiles.present(v, frame, text)
	if err != nil {
		return err
	}
	if c.Viewport() != v {
		c.force = true
		return screen.ErrRedraw
	}
	if _, err := terminal.Write([]byte(wire)); err != nil {
		return err
	}
	if err := terminal.Flush(); err != nil {
		return err
	}
	doorsound.Settle()
	return nil
}

type chartTiles struct{ frameTiles }

// Separate the movement counter and progress bar from the much denser
// terrain. Each region covers a whole number of terminal cells.
func chartRegions(v screen.CanvasViewport, chart image.Rectangle) []image.Rectangle {
	cellWidth := v.Pixels.X / v.Cells.X
	split := min(v.Cells.X, (chart.Max.X+cellWidth-1)/cellWidth)
	var regions []image.Rectangle
	grid := func(left, right, w, h int) {
		for y := 0; y < v.Cells.Y; y += h {
			for x := left; x < right; x += w {
				regions = append(regions, image.Rect(x, y, min(x+w, right), min(y+h, v.Cells.Y)))
			}
		}
	}
	grid(0, split, 12, 4)
	grid(split, v.Cells.X, 6, 2)
	return regions
}

func (t *chartTiles) present(v screen.CanvasViewport, frame overlandFrame, text string) (string, error) {
	t.bank.Limit = 16 << 20
	return t.compose(v, frame.Image, chartRegions(v, frame.chart), text, nil)
}
