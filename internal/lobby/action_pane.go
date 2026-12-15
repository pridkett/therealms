package lobby

import (
	"fmt"
	"image"
	"slices"

	"github.com/pridkett/bbs-common/lightbar"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

// actionPane keeps the complete shortcut order but only exposes hit targets
// for visible rows. Its scroll position survives a trip into a submenu.
type actionPane struct {
	bar             lightbar.Bar
	top             int
	track, up, down image.Rectangle
}

func (a *actionPane) navigate(key door.Key, v screen.CanvasViewport) bool {
	if x, y, wheel, mouse := key.Mouse(); mouse {
		pt, ok := v.Point(x, y)
		if !ok {
			return false
		}
		if wheel == 0 {
			switch {
			case pt.In(a.up):
				wheel = -1
			case pt.In(a.down):
				wheel = 1
			case pt.In(a.track):
				a.bar.Selected = (pt.Y - a.track.Min.Y) * len(a.bar.Selectable) / a.track.Dy()
				a.top = a.bar.Selected - a.bar.Height/2
				return true
			default:
				return false
			}
		}
		a.top = max(0, min(a.top+wheel, len(a.bar.Selectable)-a.bar.Height))
		a.bar.Selected = max(a.top, min(a.bar.Selected, a.top+a.bar.Height-1))
		return true
	}
	return a.bar.Navigate(key, true)
}

func (a *actionPane) paint(p *founderPainter, f *founderFrame, cells image.Point, area image.Rectangle, items []screen.Item, focus door.Key) {
	for _, item := range items {
		f.order = append(f.order, door.Key(item.Key))
	}
	if len(a.bar.Selectable) != len(items) {
		a.bar.Selectable = make([]bool, len(items))
		for i := range items {
			a.bar.Selectable[i] = true
		}
		a.bar.Wrap = true
	}
	a.bar.Selected = max(0, slices.Index(f.order, focus))
	f.pane = a
	// Place each button on whole terminal rows. Its strip has an opaque
	// gutter so it can move to another slot with the same content ID.
	size := p.Bounds().Size()
	row := p.u(38)
	label := p.u(23)
	aligned := size.X%cells.X == 0 && size.Y%cells.Y == 0
	if aligned {
		cw, ch := size.X/cells.X, size.Y/cells.Y
		area.Min.X = (area.Min.X + cw/2) / cw * cw
		area.Max.X = area.Max.X / cw * cw
		area.Min.Y = (area.Min.Y + ch/2) / ch * ch
		label = max(1, (label+ch/2)/ch) * ch
		row = max(1, (row+ch/2)/ch) * ch
		if row < p.u(31) {
			row += ch
		}
	}
	heading := area
	if area.Dy()/row < len(items) {
		area.Min.Y += label
	}
	heading.Max.Y = area.Min.Y
	count := min(len(items), max(1, area.Dy()/row))
	a.bar.Height = count
	a.top = a.bar.Scroll(a.top, count)
	end := a.top + count
	area.Max.Y = area.Min.Y + count*row
	a.track, a.up, a.down = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	if count < len(items) {
		a.track = image.Rect(area.Max.X-p.u(9), area.Min.Y, area.Max.X, area.Max.Y)
		p.fill(a.track, founderWell)
		thumb := a.track
		thumb.Min.Y = a.track.Min.Y + a.track.Dy()*a.top/len(items)
		thumb.Max.Y = a.track.Min.Y + a.track.Dy()*end/len(items)
		p.fill(thumb, founderGold)
		area.Max.X -= p.u(15)
		if aligned {
			area.Max.X -= area.Max.X % (size.X / cells.X)
		}
		hint := fmt.Sprintf("%d–%d of %d  ·  Scroll", a.top+1, end, len(items))
		p.fill(heading, founderWell)
		p.write(heading.Add(image.Pt(p.u(6), 0)), hint, 14, true, founderGold, false)
		a.down = image.Rect(heading.Max.X-p.u(21), heading.Min.Y, heading.Max.X, heading.Max.Y)
		a.up = a.down.Sub(image.Pt(a.down.Dx(), 0))
		paintScrollArrow(p, a.up, -1, a.top > 0)
		paintScrollArrow(p, a.down, 1, end < len(items))
		f.text = append(f.text, hint)
	}
	for i := a.top; i < end; i++ {
		y := area.Min.Y + (i-a.top)*row
		strip := image.Rect(area.Min.X, y, area.Max.X, y+row)
		p.fill(strip, founderInk)
		box := strip
		box.Min.Y += p.u(2)
		box.Max.Y -= p.u(2)
		k := f.order[i]
		paintOperatorAction(p, box, items[i], focus == k)
		f.controls = append(f.controls, founderControl{box: box, focus: k, action: k})
	}
	if aligned {
		f.regions = paneRegions(cells, area, heading, size, row)
	}
}

func paintScrollArrow(p *founderPainter, box image.Rectangle, step int, enabled bool) {
	ink := founderGold
	if !enabled {
		ink = founderLine
	}
	center := box.Min.Add(box.Size().Div(2))
	for i := 0; i < p.u(6); i++ {
		y := center.Y + step*(p.u(3)-i)
		p.fill(image.Rect(center.X-i, y, center.X+i+1, y+1), ink)
	}
}

// Keep the scrollbar, header and overview separate from the moving strips.
func paneRegions(cells image.Point, area, heading image.Rectangle, size image.Point, row int) []image.Rectangle {
	cw, ch := size.X/cells.X, size.Y/cells.Y
	x0, x1, y0, y1 := area.Min.X/cw, area.Max.X/cw, area.Min.Y/ch, area.Max.Y/ch
	var regions []image.Rectangle
	add := func(r image.Rectangle) {
		if !r.Empty() {
			regions = append(regions, r)
		}
	}
	top := heading.Min.Y / ch
	add(image.Rect(0, 0, cells.X, top))
	if top < y0 {
		add(image.Rect(0, top, x0, y0))
		add(image.Rect(x0, top, heading.Max.X/cw, y0))
		add(image.Rect(heading.Max.X/cw, top, cells.X, y0))
	}
	add(image.Rect(0, y0, x0, y1))
	for y := y0; y < y1; y += row / ch {
		add(image.Rect(x0, y, x1, y+row/ch))
	}
	split := heading.Max.X / cw
	add(image.Rect(x1, y0, split, y1))
	add(image.Rect(split, y0, cells.X, y1))
	add(image.Rect(0, y1, cells.X, cells.Y))
	return regions
}
