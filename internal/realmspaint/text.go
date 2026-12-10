package realmspaint

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
)

// TextRows keeps the readable text under an opaque Kitty raster in step with
// it. Only lines whose text changed are rewritten. Some clients keep one image
// per cell, so the erased cells are reported for the shared Kitty frame to
// resend with Refresh.
type TextRows struct {
	shown map[image.Point]string
	known bool
	out   strings.Builder
	dirty []image.Rectangle
}

// Forget rewrites every line on the next update, for a screen whose text is
// not known, such as a new canvas or a resized terminal.
func (t *TextRows) Forget() { t.shown, t.known = nil, false }

// Cleared records that the terminal erased every line, as ESC [2J does.
func (t *TextRows) Cleared() { t.shown, t.known = nil, true }

// Set shows text from a one-based column to the end of a row. The text must
// already fit the row.
func (t *TextRows) Set(col, row int, text string) {
	at := image.Pt(col, row)
	if shown, ok := t.shown[at]; t.known && (shown == text || !ok && text == "") {
		return
	}
	if t.shown == nil {
		t.shown = make(map[image.Point]string)
	}
	t.shown[at] = text
	fmt.Fprintf(&t.out, "\x1b[%d;%dH\x1b[0m\x1b[K%s", row, col, text)
	t.dirty = append(t.dirty, image.Rect(col, row, col+1, row+1))
}

// Take returns the pending output and the one-based cell rectangles it
// erased, which run to the end of each row in a terminal cols wide.
func (t *TextRows) Take(cols int) (string, []image.Rectangle) {
	out, dirty := t.out.String(), t.dirty
	for i := range dirty {
		dirty[i].Max.X = max(dirty[i].Max.X, cols+1)
	}
	t.out.Reset()
	t.dirty, t.known = nil, true
	return out, dirty
}

// CellPixels maps one-based cell rectangles to pixel boxes in a raster of
// the given size that covers area. Cells outside area are dropped.
func CellPixels(cells []image.Rectangle, area image.Rectangle, size image.Point) []image.Rectangle {
	if area.Empty() || size.X <= 0 || size.Y <= 0 {
		return nil
	}
	scale := func(n, pixels, span int, up bool) int {
		if up {
			return (n*pixels + span - 1) / span
		}
		return n * pixels / span
	}
	var boxes []image.Rectangle
	for _, r := range cells {
		r = r.Intersect(area)
		if r.Empty() {
			continue
		}
		r = r.Sub(area.Min)
		boxes = append(boxes, image.Rect(
			scale(r.Min.X, size.X, area.Dx(), false), scale(r.Min.Y, size.Y, area.Dy(), false),
			scale(r.Max.X, size.X, area.Dx(), true), scale(r.Max.Y, size.Y, area.Dy(), true)))
	}
	return boxes
}

// NRGBA returns img as an *image.NRGBA with a zero origin, reusing buf when
// it has the right size. Shared Kitty frames compare and encode this form.
func NRGBA(img image.Image, buf *image.NRGBA) *image.NRGBA {
	if direct, ok := img.(*image.NRGBA); ok && direct.Rect.Min == (image.Point{}) {
		return direct
	}
	size := img.Bounds().Size()
	if buf == nil || buf.Rect.Size() != size || buf.Rect.Min != (image.Point{}) {
		buf = image.NewNRGBA(image.Rectangle{Max: size})
	}
	draw.Draw(buf, buf.Rect, img, img.Bounds().Min, draw.Src)
	return buf
}
