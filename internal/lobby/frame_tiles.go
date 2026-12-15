package lobby

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"strings"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/realmspaint"
)

type frameTiles struct {
	bank     kitty.Bank
	visible  []kitty.Placement
	previous *image.NRGBA
	regions  []image.Rectangle
}

func (t *frameTiles) reset() string {
	t.visible = nil
	t.regions = nil
	t.previous = nil
	return t.bank.Reset()
}

func (t *frameTiles) clear(terminal *door.Session) error {
	if data := t.reset(); data != "" {
		if _, err := terminal.Write([]byte(data)); err != nil {
			return err
		}
		return terminal.Flush()
	}
	return nil
}

// compose uploads missing art while the old frame is still visible. Only
// the short text, removal and placement sequence changes the display.
// A nil dirty list requests every placement (the overland chart).
func (t *frameTiles) compose(v screen.CanvasViewport, img image.Image, regions []image.Rectangle, text string, dirty []image.Rectangle) (string, error) {
	var uploads, updates, placements strings.Builder
	updates.WriteString(text)
	art := realmspaint.NRGBA(img, nil)
	sameLayout := slices.Equal(t.regions, regions)
	// Keep old placements pinned during uploads so eviction cannot
	// expose the text beneath a frame before its replacement is ready.
	next := make([]kitty.Placement, len(regions))
	for i, r := range regions {
		box := image.Rect(r.Min.X*v.Pixels.X/v.Cells.X, r.Min.Y*v.Pixels.Y/v.Cells.Y, r.Max.X*v.Pixels.X/v.Cells.X, r.Max.Y*v.Pixels.Y/v.Cells.Y)
		if sameLayout && samePixels(t.previous, art, box) {
			next[i] = t.visible[i]
			continue
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, art.SubImage(box)); err != nil {
			return "", err
		}
		id, upload := t.bank.Ensure(buf.Bytes())
		uploads.WriteString(upload)
		next[i] = kitty.Placement{ImageID: id, PlacementID: uint32(i + 1), Z: 10, Col: r.Min.X + 1, Row: r.Min.Y + 1, Cols: r.Dx(), Rows: r.Dy()}
		// Pin the new asset immediately, including when several slots
		// share it. The placement itself is emitted below.
		t.bank.Place(next[i])
	}
	for i, old := range t.visible {
		if i >= len(next) || next[i].ImageID != old.ImageID {
			updates.WriteString(t.bank.Remove(old))
		}
	}
	// Text erases image cells. At fractional CSS cell widths xterm.js can
	// also round a placement into its right neighbor. Restore affected rows
	// left to right after all removals, without retransmitting their PNGs.
	right := 0
	for i, r := range regions {
		if r.Min.X == 0 {
			right = 0
		}
		if sameLayout && next[i] == t.visible[i] && r.Min.X >= right && dirty != nil && !slices.ContainsFunc(dirty, r.Add(image.Pt(1, 1)).Overlaps) {
			continue
		}
		placements.WriteString(next[i].String())
		right = r.Max.X + 1
	}
	t.visible, t.previous, t.regions = next, art, regions
	if updates.Len() == 0 && placements.Len() == 0 {
		return "", nil
	}
	return uploads.String() + "\x1b[?2026h" + updates.String() + placements.String() + "\x1b[?2026l", nil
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
