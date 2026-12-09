package westgateui

import (
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
)

type viewport struct {
	geometry door.Geometry
	camera   image.Rectangle
	panel    screen.Placement
}

func arrange(g door.Geometry, old image.Rectangle, focus expedition.Point) viewport {
	// Reserve the header and three action/status rows at every size.
	cols, rows := g.Cells.X, g.Cells.Y
	cellW := max(1, g.Pixels.X/max(1, cols))
	cellH := max(1, g.Pixels.Y/max(1, rows))
	mapCols, mapRows := max(1, cols), max(1, rows-4)
	width := min(expedition.Width, max(1, mapCols*cellW/tileSize))
	height := min(expedition.Height, max(1, mapRows*cellH/tileSize))
	minX := clampCamera(old.Min.X, focus.X, width, expedition.Width)
	minY := clampCamera(old.Min.Y, focus.Y, height, expedition.Height)
	colsUsed := min(mapCols, (width*tileSize+cellW-1)/cellW)
	rowsUsed := min(mapRows, (height*tileSize+cellH-1)/cellH)
	return viewport{
		geometry: g,
		camera:   image.Rect(minX, minY, minX+width, minY+height),
		panel:    screen.Placement{Col: (cols-colsUsed)/2 + 1, Row: 2, Cols: colsUsed, Rows: rowsUsed},
	}
}

func clampCamera(origin, focus, length, size int) int {
	if origin < 1 {
		origin = focus - length/2
	}
	return min(max(1, size-length+1), max(1, max(focus-length+1, min(focus, origin))))
}

func (v viewport) hit(col, row int) (expedition.Point, bool) {
	p := v.panel
	x, y := col-p.Col, row-p.Row
	if x < 0 || y < 0 || x >= p.Cols || y >= p.Rows {
		return expedition.Point{}, false
	}
	return expedition.Point{
		X: v.camera.Min.X + (2*x+1)*v.camera.Dx()/(2*p.Cols),
		Y: v.camera.Min.Y + (2*y+1)*v.camera.Dy()/(2*p.Rows),
	}, true
}
