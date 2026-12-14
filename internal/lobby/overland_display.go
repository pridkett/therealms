package lobby

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/realmspaint"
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

type chartTiles struct {
	bank     kitty.Bank
	visible  []kitty.Placement
	previous *image.NRGBA
}

func (t *chartTiles) reset() string {
	t.visible = nil
	t.previous = nil
	return t.bank.Reset()
}

func (t *chartTiles) clear(terminal *door.Session) error {
	if data := t.reset(); data != "" {
		if _, err := terminal.Write([]byte(data)); err != nil {
			return err
		}
		return terminal.Flush()
	}
	return nil
}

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
	// Send all uploads first, then text and removals, then every placement
	// from left to right. Text erases overwrite image cells, and at fractional
	// CSS cell widths xterm.js sometimes rounds a placement one column into
	// its neighbor. Re-placing the entire row repairs both without new PNGs.
	var uploads, updates, placements strings.Builder
	updates.WriteString(text)
	art := realmspaint.NRGBA(frame.Image, nil)
	cell := image.Pt(v.Pixels.X/v.Cells.X, v.Pixels.Y/v.Cells.Y)
	regions := chartRegions(v, frame.chart)
	next := make([]kitty.Placement, len(regions))
	for i, r := range regions {
		box := image.Rect(r.Min.X*cell.X, r.Min.Y*cell.Y, r.Max.X*cell.X, r.Max.Y*cell.Y)
		if t.previous != nil && samePixels(t.previous, art, box) {
			next[i] = t.visible[i]
			placements.WriteString(t.bank.Place(next[i]))
			continue
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, art.SubImage(box)); err != nil {
			return "", err
		}
		id, upload := t.bank.Ensure(buf.Bytes())
		uploads.WriteString(upload)
		if t.previous != nil {
			updates.WriteString(t.bank.Remove(t.visible[i]))
		}
		next[i] = kitty.Placement{
			ImageID: id, PlacementID: uint32(i + 1), Z: 10,
			Col: r.Min.X + 1, Row: r.Min.Y + 1, Cols: r.Dx(), Rows: r.Dy(),
		}
		placements.WriteString(t.bank.Place(next[i]))
	}
	t.visible, t.previous = next, art
	return uploads.String() + updates.String() + placements.String(), nil
}

func samePixels(a, b *image.NRGBA, box image.Rectangle) bool {
	for y := box.Min.Y; y < box.Max.Y; y++ {
		i, j := a.PixOffset(box.Min.X, y), b.PixOffset(box.Min.X, y)
		n := box.Dx() * 4
		if !bytes.Equal(a.Pix[i:i+n], b.Pix[j:j+n]) {
			return false
		}
	}
	return true
}
