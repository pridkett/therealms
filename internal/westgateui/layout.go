package westgateui

import (
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
)

type viewport struct {
	geometry    door.Geometry
	camera      image.Rectangle
	panel       screen.Placement
	tilePixels  int
	initiative  int
	turnStrip   bool
	perspective bool
	chrome      battlePanels
	mapPixels   image.Rectangle // the map on screen, in device pixels
	// panelPixels is the compact layout's map panel in device pixels, when
	// the cell size is known: its image is exactly this size, so one image
	// pixel is one screen pixel.
	panelPixels image.Rectangle
}

type battlePanels struct {
	header, mapWell, roster, dashboard, actions image.Rectangle
}

func (v viewport) decorated() bool {
	return !v.chrome.mapWell.Empty()
}

func battleUnits(size image.Point, n int) int {
	ratio := min(float64(size.X)/720, float64(size.Y)/400)
	return max(1, int(float64(n)*ratio+.5))
}

func arrangeTactical(g door.Geometry, old image.Rectangle, focus expedition.Point, firstPerson bool) viewport {
	if g.Cells.X < 60 || g.Cells.Y < 18 || g.Pixels.X < 480 || g.Pixels.Y < 280 {
		return arrangeView(g, old, focus, firstPerson)
	}
	u := func(n int) int { return battleUnits(g.Pixels, n) }
	w, h := g.Pixels.X, g.Pixels.Y
	pad, gap := u(16), u(10)
	sideWidth := max(u(184), (w-2*pad)*27/100)
	actions := image.Rect(pad, h-pad-u(54), w-pad, h-pad)
	dashboard := image.Rect(pad, actions.Min.Y-u(73), w-pad, actions.Min.Y-gap/2)
	content := image.Rect(pad, u(58), w-pad, dashboard.Min.Y+u(4))
	sidebar := image.Rect(content.Max.X-sideWidth, content.Min.Y, content.Max.X, content.Max.Y)
	well := image.Rect(content.Min.X, content.Min.Y, sidebar.Min.X-gap, content.Max.Y)
	panels := battlePanels{header: image.Rect(pad, u(12), w-pad, content.Min.Y-u(6)),
		mapWell: well, roster: sidebar, dashboard: dashboard, actions: actions}
	mapRoom := well.Inset(u(7))
	v := viewport{geometry: g, perspective: firstPerson, chrome: panels,
		panel: screen.Placement{Col: 1, Row: 1, Cols: g.Cells.X, Rows: g.Cells.Y}}
	var pixels image.Point
	if firstPerson {
		width := min(mapRoom.Dx(), mapRoom.Dy()*viewWidth/viewHeight)
		pixels = image.Pt(width, width*viewHeight/viewWidth)
	} else {
		minTile := max(24, u(29))
		across := min(expedition.Width, max(1, mapRoom.Dx()/minTile))
		down := min(expedition.Height, max(1, mapRoom.Dy()/minTile))
		// Fill the well on at least one axis. A fixed ceiling here left a
		// measured high-density terminal with a small map in a wide border.
		v.tilePixels = max(1, min(mapRoom.Dx()/across, mapRoom.Dy()/down))
		x := clampCamera(old.Min.X, focus.X, across, expedition.Width)
		y := clampCamera(old.Min.Y, focus.Y, down, expedition.Height)
		v.camera = image.Rect(x, y, x+across, y+down)
		pixels = image.Pt(across*v.tilePixels, down*v.tilePixels)
	}
	start := mapRoom.Min.Add(mapRoom.Size().Sub(pixels).Div(2))
	v.mapPixels = image.Rectangle{Min: start, Max: start.Add(pixels)}
	return v
}

func (v viewport) pointer(col, row int) (image.Point, bool) {
	cell, ok := v.geometry.CellBox(image.Rect(col, row, col+1, row+1))
	return cell.Min.Add(cell.Size().Div(2)), ok && !cell.Empty()
}

func arrange(g door.Geometry, old image.Rectangle, focus expedition.Point) viewport {
	return arrangeView(g, old, focus, false)
}

func arrangeView(g door.Geometry, old image.Rectangle, focus expedition.Point, firstPerson bool) viewport {
	// Reserve the header and three action/status rows at every size.
	cols, rows := g.Cells.X, g.Cells.Y
	mapCols, mapRows, mapRow := cols, max(1, rows-4), 2
	v := viewport{geometry: g, perspective: firstPerson}
	if cols >= 100 && g.Pixels.X >= 720 {
		mapCols -= 21
		v.initiative = mapCols + 2
	} else if rows >= 38 && g.Pixels.Y >= 608 {
		v.turnStrip = true
		mapRow++
		mapRows--
	}
	pixels, _ := g.CellBox(image.Rect(1, mapRow, mapCols+1, mapRows+mapRow))
	maxW, maxH := pixels.Dx(), pixels.Dy()
	width, height := viewWidth, viewHeight
	if !firstPerson {
		across, down := min(expedition.Width, max(1, maxW/tileSize)), min(expedition.Height, max(1, maxH/tileSize))
		minX := clampCamera(old.Min.X, focus.X, across, expedition.Width)
		minY := clampCamera(old.Min.Y, focus.Y, down, expedition.Height)
		v.camera = image.Rect(minX, minY, minX+across, minY+down)
		v.tilePixels = max(1, min(maxW/across, maxH/down))
		width, height = across*v.tilePixels, down*v.tilePixels
	} else if scale := min(maxW/width, maxH/height); scale > 1 {
		width, height = width*scale, height*scale
	}
	// Below the first-person native resolution, use the same aspect ratio and
	// hit transform over a smaller terminal placement.
	if width > maxW && maxW > 0 {
		width, height = maxW, height*maxW/width
	}
	if height > maxH && maxH > 0 {
		width, height = width*maxH/height, maxH
	}
	colsUsed := max(1, (width*cols+g.Pixels.X-1)/max(1, g.Pixels.X))
	rowsUsed := max(1, (height*rows+g.Pixels.Y-1)/max(1, g.Pixels.Y))
	v.panel = screen.Placement{Col: (mapCols-colsUsed)/2 + 1, Row: mapRow, Cols: colsUsed, Rows: rowsUsed}
	if g.Measured && !firstPerson {
		// Pad the map to the whole cells it covers rather than stretch it,
		// so its squares land on exact screen pixels.
		box, ok := g.CellBox(image.Rect(v.panel.Col, v.panel.Row, v.panel.Col+colsUsed, v.panel.Row+rowsUsed))
		if ok && box.Dx() >= width && box.Dy() >= height {
			at := box.Min.Add(box.Size().Sub(image.Pt(width, height)).Div(2))
			v.panelPixels, v.mapPixels = box, image.Rectangle{Min: at, Max: at.Add(image.Pt(width, height))}
		}
	}
	return v
}

// padded reports whether the compact map panel is padded to whole cells.
func (v viewport) padded() bool { return !v.decorated() && !v.panelPixels.Empty() }

func clampCamera(origin, focus, length, size int) int {
	if origin < 1 {
		origin = focus - length/2
	}
	return min(max(1, size-length+1), max(1, max(focus-length+1, min(focus, origin))))
}

func (v viewport) logicalCell(col, row, width, height int) (image.Point, bool) {
	if v.decorated() || v.padded() {
		p, ok := v.pointer(col, row)
		if !ok || !p.In(v.mapPixels) {
			return image.Point{}, false
		}
		p = p.Sub(v.mapPixels.Min)
		return image.Pt(p.X*width/v.mapPixels.Dx(), p.Y*height/v.mapPixels.Dy()), true
	}
	p := v.panel
	panel := image.Rect(p.Col, p.Row, p.Col+p.Cols, p.Row+p.Rows)
	if !image.Pt(col, row).In(panel) {
		return image.Point{}, false
	}
	box, ok := v.geometry.CellBox(panel)
	if !ok || box.Empty() {
		return image.Point{}, false
	}
	cell, _ := v.geometry.CellBox(image.Rect(col, row, col+1, row+1))
	center := cell.Min.Add(cell.Max).Sub(box.Min.Mul(2))
	return image.Pt(center.X*width/(2*box.Dx()), center.Y*height/(2*box.Dy())), true
}

func (v viewport) hit(col, row int) (expedition.Point, bool) {
	p, ok := v.logicalCell(col, row, v.camera.Dx(), v.camera.Dy())
	return expedition.Point{X: v.camera.Min.X + p.X, Y: v.camera.Min.Y + p.Y}, ok
}
