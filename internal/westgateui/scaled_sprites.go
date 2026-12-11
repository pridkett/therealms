package westgateui

import (
	"image"
	"image/draw"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/pridkett/bbs-common/kitty"
)

// Scaled sprites let the terminal resize art: a placement that names a
// source rectangle and a box of c×r cells stretches the one over the other,
// width and height apart. First-person figures and effects use them to grow
// and shrink with depth without sending new art.
//
// The box is whole cells, but the source rectangle is free, so each art is
// kept padded: content of m×m pixels in the middle of a 2m×2m image of
// transparency. Widening the source rectangle into that margin shrinks the
// content inside a fixed box, which sets its drawn size to the pixel.

// scaledSprite is padded art to show with its content at a device rectangle.
type scaledSprite struct {
	id   uint32
	art  *image.RGBA // 2m×2m, content in the middle m×m
	at   image.Rectangle
	z    int32
	name string // names art for caching; art with one name never changes
	// clip, when set, is the screen area the sprite may show in.
	clip image.Rectangle
}

// padded puts content in the middle of a transparent square twice its size.
func padded(content *image.RGBA) *image.RGBA {
	m := content.Bounds().Size()
	out := image.NewRGBA(image.Rect(0, 0, 2*m.X, 2*m.Y))
	draw.Draw(out, image.Rectangle{Min: m.Div(2), Max: m.Div(2).Add(m)}, content, content.Bounds().Min, draw.Src)
	return out
}

// scaledAxis fits content of m pixels to d device pixels starting at at,
// along one axis with cells of cell pixels. It returns where the box starts,
// how many cells it covers, and the source span inside the 2m padded art. It
// fails when the content is too small for one cell or the box would leave
// [0, limit).
func scaledAxis(at, d, m, cell, limit int) (start, cells, src0, src int, ok bool) {
	if d < 1 || m < 1 || cell < 1 {
		return 0, 0, 0, 0, false
	}
	cells = max(1, (d+cell-1)/cell)
	if cells*cell > 2*d {
		return 0, 0, 0, 0, false // under half a cell: no margin wide enough
	}
	src = min(2*m, int(math.Round(float64(cells*cell)*float64(m)/float64(d))))
	src0 = m/2 - (src-m)/2
	scale := float64(cells*cell) / float64(src)
	start = at - int(math.Round(float64(m/2-src0)*scale))
	if start < 0 || start+cells*cell > limit {
		return 0, 0, 0, 0, false
	}
	return start, cells, src0, src, true
}

// presentScaled shows exactly these scaled sprites. Each distinct art is its
// own image in the bank, uploaded once. A sprite the terminal cannot scale
// into place, too small for a cell or hanging off the screen, is scaled here
// instead and sent at its drawn size.
func (l *spriteLayer) presentScaled(sprites []scaledSprite, cell, screen image.Point) (string, error) {
	var out strings.Builder
	next := make(map[uint32]kitty.Placement, len(sprites))
	for _, s := range sprites {
		bounds := image.Rectangle{Max: screen}
		if !s.clip.Empty() {
			bounds = bounds.Intersect(s.clip)
		}
		m := s.art.Bounds().Size().Div(2)
		x, cols, sx, sw, okX := scaledAxis(s.at.Min.X, s.at.Dx(), m.X, cell.X, screen.X)
		y, rows, sy, sh, okY := scaledAxis(s.at.Min.Y, s.at.Dy(), m.Y, cell.Y, screen.Y)
		// The box covers whole cells, but only its middle holds art: that
		// is all that must fit inside the clip.
		inside := s.at.In(bounds)
		art, name := s.art, s.name
		var where kitty.Placement
		if okX && okY && inside {
			where = kitty.Placement{Cols: cols, Rows: rows, Source: image.Rect(sx, sy, sx+sw, sy+sh)}
		} else {
			shown := s.at.Intersect(bounds)
			if shown.Empty() {
				continue
			}
			art, name = scaledHere(s.art, s.at, shown), s.name+"@"+shown.Sub(s.at.Min).String()+"/"+s.at.Size().String()
			x, y = shown.Min.X, shown.Min.Y
		}
		data, ok := l.scaledPNG[name]
		if !ok {
			var err error
			if data, err = pngBytes(art); err != nil {
				return "", err
			}
			if l.scaledPNG == nil || len(l.scaledPNG) > 256 {
				l.scaledPNG = make(map[string][]byte)
			}
			l.scaledPNG[name] = data
		}
		id, upload := l.bank.Ensure(data)
		out.WriteString(upload)
		where.ImageID, where.PlacementID, where.Z = id, s.id, s.z
		where.Col, where.Row, where.Offset = x/cell.X+1, y/cell.Y+1, image.Pt(x%cell.X, y%cell.Y)
		next[s.id] = where
		old, was := l.scaledShown[s.id]
		if was && old.ImageID != id {
			out.WriteString(l.bank.Remove(old))
			was = false
		}
		if !was || old != where || l.scaledStale {
			out.WriteString(l.bank.Place(where))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(l.scaledShown)) {
		if _, kept := next[id]; !kept {
			out.WriteString(l.bank.Remove(l.scaledShown[id]))
		}
	}
	l.scaledShown, l.scaledStale = next, false
	return out.String(), nil
}

// scaledHere draws the content of padded art stretched over at, keeping the
// part inside shown, at one image pixel per screen pixel.
func scaledHere(art *image.RGBA, at, shown image.Rectangle) *image.RGBA {
	m := art.Bounds().Size().Div(2)
	content := image.Rectangle{Min: m.Div(2), Max: m.Div(2).Add(m)}
	out := image.NewRGBA(image.Rectangle{Max: shown.Size()})
	for y := range shown.Dy() {
		sy := content.Min.Y + (shown.Min.Y-at.Min.Y+y)*m.Y/max(1, at.Dy())
		for x := range shown.Dx() {
			sx := content.Min.X + (shown.Min.X-at.Min.X+x)*m.X/max(1, at.Dx())
			out.SetRGBA(x, y, art.RGBAAt(sx, sy))
		}
	}
	return out
}
