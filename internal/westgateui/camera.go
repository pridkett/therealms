package westgateui

import (
	"image"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// The board is a fixed 16×12 grid, but a site may use less of it: the
// Drowned Orchard is 13×9. The camera keeps to the squares a site uses, so
// none of the map is spent on the void beyond its walls and the whole of a
// small site shows at once.

// siteBounds is the part of the grid a scene uses: every square that can be
// walked, and the walls around them. Board coordinates start at 1.
func siteBounds(scene world.WestgateScene) image.Rectangle {
	var used image.Rectangle
	for y, row := range scene.Tiles {
		for x, tile := range row {
			if tile.Passable || tile.Exit {
				used = used.Union(image.Rect(x+1, y+1, x+2, y+2))
			}
		}
	}
	all := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
	if used.Empty() {
		return all
	}
	return used.Inset(-1).Intersect(all)
}

// fitCamera moves a camera of the same size so it shows as much of bounds as
// it can, with focus in view.
func fitCamera(camera, bounds image.Rectangle, focus expedition.Point) image.Rectangle {
	axis := func(origin, length, focus, lo, hi int) int {
		if length >= hi-lo {
			// The site fits: centre it, keeping inside the grid.
			origin = lo - (length-(hi-lo))/2
		} else {
			origin = max(lo, min(origin, hi-length))
			origin = max(focus-length+1, min(origin, focus))
		}
		return max(1, min(origin, expedition.Width+expedition.Height))
	}
	x := axis(camera.Min.X, camera.Dx(), focus.X, bounds.Min.X, bounds.Max.X)
	y := axis(camera.Min.Y, camera.Dy(), focus.Y, bounds.Min.Y, bounds.Max.Y)
	x = min(x, max(1, expedition.Width-camera.Dx()+1))
	y = min(y, max(1, expedition.Height-camera.Dy()+1))
	return image.Rect(x, y, x+camera.Dx(), y+camera.Dy())
}

// keepInSite holds a square inside the part of the grid the scene uses.
func keepInSite(p expedition.Point, bounds image.Rectangle) expedition.Point {
	return expedition.Point{X: max(bounds.Min.X, min(bounds.Max.X-1, p.X)), Y: max(bounds.Min.Y, min(bounds.Max.Y-1, p.Y))}
}

// scrollMap pans the tactical map a row per wheel step, carrying the cursor
// with it so it stays on the same spot of the screen.
func (b *board) scrollMap(wheel int) error {
	bounds := siteBounds(b.data)
	focus := keepInSite(expedition.Point{X: b.focus.X, Y: b.focus.Y + wheel}, bounds)
	moved := fitCamera(b.layout.camera.Add(image.Pt(0, wheel)), bounds, focus)
	if moved == b.layout.camera {
		return nil
	}
	b.layout.camera = moved
	return b.point(focus)
}
