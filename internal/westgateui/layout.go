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
		v.tilePixels = max(1, min(maxW/across, maxH/down, 64))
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
	return v
}

func clampCamera(origin, focus, length, size int) int {
	if origin < 1 {
		origin = focus - length/2
	}
	return min(max(1, size-length+1), max(1, max(focus-length+1, min(focus, origin))))
}

func (v viewport) logicalCell(col, row, width, height int) (image.Point, bool) {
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
