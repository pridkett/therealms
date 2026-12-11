package westgateui

import (
	"image"
	"image/draw"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// Raised walls stand half a square tall. A wall square's cap, its top seen
// from above, is drawn half a square higher than the square, over the
// lower half of the square north of it; its face, the wall's front, fills
// the lower half of the square where open floor lies south. A site has
// raised walls when its tiles.json paints "<prefix>wall-cap"; its other
// pieces are "<prefix>wall-face" (a cell with the face in its lower half)
// and the rims "<prefix>wall-rim-north", "-east", "-west" and
// "-corner", laid on the cap where its side is open.

// raisedWalls reports the atlas and key prefix of a site's raised walls.
func (a artwork) raisedWalls(data world.WestgateScene) (atlas, string, bool) {
	if data.Site == expedition.AmbushSite || data.Site == world.DuelSite {
		return atlas{}, "", false
	}
	sheet, prefix := a.room, ""
	if palette := scenePalette(data); palette != "" {
		sheet, prefix = a.signature, palette+"-"
	}
	return sheet, prefix, len(sheet.painted[prefix+"wall-cap"]) > 0
}

// wallBlock reports whether a square holds a solid wall. Off the board
// counts as wall, so the board's edge shows no rim; a wall square holding an
// object, such as a bookcase in a gap, is floor with the object on it.
func wallBlock(data world.WestgateScene, p expedition.Point) bool {
	if p.Y < 1 || p.Y > len(data.Tiles) || p.X < 1 || p.X > len(data.Tiles[p.Y-1]) {
		return true
	}
	tile := data.Tiles[p.Y-1][p.X-1]
	return tile.Kind == expedition.Wall && tile.Object == ""
}

// doorway names the way through a wall that a square holds, "" for none:
// closed, open, arch (an exit with no door) or portcullis.
func doorway(data world.WestgateScene, p expedition.Point) string {
	if p.Y < 1 || p.Y > len(data.Tiles) || p.X < 1 || p.X > len(data.Tiles[p.Y-1]) {
		return ""
	}
	tile := data.Tiles[p.Y-1][p.X-1]
	switch {
	case tile.Kind == expedition.Wall && tile.Object == "lowered-portcullis":
		return "portcullis"
	case tile.Kind != expedition.Door:
		return ""
	case tile.Exit:
		return "arch"
	case tile.Passable:
		return "open"
	}
	return "closed"
}

// solid reports whether a square is wall or a way through one: what a
// neighbouring wall joins to without showing an edge.
func solid(data world.WestgateScene, p expedition.Point) bool {
	return wallBlock(data, p) || doorway(data, p) != ""
}

// raisedDoor reports how a raised-wall site draws a square's way through a
// wall: its key, and whether it is a side door, seen from above in a wall
// running north to south. ok is false where the site has no art for it,
// and the square is drawn as floor with its fixture.
func (a artwork) raisedDoor(data world.WestgateScene, p expedition.Point) (key string, side, ok bool) {
	sheet, prefix, raised := a.raisedWalls(data)
	state := doorway(data, p)
	if !raised || state == "" {
		return "", false, false
	}
	north, south := expedition.Point{X: p.X, Y: p.Y - 1}, expedition.Point{X: p.X, Y: p.Y + 1}
	east, west := expedition.Point{X: p.X + 1, Y: p.Y}, expedition.Point{X: p.X - 1, Y: p.Y}
	switch {
	case wallBlock(data, west) && wallBlock(data, east):
		key = prefix + "wall-door-" + state
	case solid(data, north) && solid(data, south):
		key, side = prefix+"wall-side-"+state, true
	default:
		return "", false, false
	}
	// Side doors are painted in a west wall, opening east; a door in the
	// board's east half takes the mirrored art, opening west.
	if east := key + "-east"; side && 2*p.X > len(data.Tiles[p.Y-1]) && len(sheet.painted[east]) > 0 {
		key = east
	}
	return key, side, len(sheet.painted[key]) > 0
}

// paintRaisedWalls draws every raised wall over the camera's floor, row by
// row from the north so a cap lies over the floor north of it. With
// capsOnly, it draws only the part of each wall that stands over the square
// north of it: what hides a figure standing there.
func (a artwork) paintRaisedWalls(dst *image.RGBA, data world.WestgateScene, camera image.Rectangle, res int, capsOnly bool) {
	sheet, prefix, ok := a.raisedWalls(data)
	if !ok {
		return
	}
	// One row past the camera: its caps reach up into the last row shown.
	for y := camera.Min.Y; y <= camera.Max.Y; y++ {
		for x := camera.Min.X; x < camera.Max.X; x++ {
			p := expedition.Point{X: x, Y: y}
			if y > len(data.Tiles) || data.Tiles[y-1][x-1].Kind == "" {
				continue
			}
			at := image.Pt((x-camera.Min.X)*res, (y-camera.Min.Y)*res)
			top := at.Sub(image.Pt(0, res/2))
			canvas := dst
			if capsOnly {
				// Only the half square above the wall's own square.
				canvas = dst.SubImage(image.Rect(at.X, top.Y, at.X+res, at.Y)).(*image.RGBA)
			}
			if key, side, ok := a.raisedDoor(data, p); ok {
				if !capsOnly {
					sheet.drawAt(canvas, key, at, res, p)
				}
				if side {
					sheet.drawAt(canvas, key+"-cap", top, res, p)
				} else {
					sheet.drawAt(canvas, prefix+"wall-cap", top, res, p)
				}
				continue
			}
			if !wallBlock(data, p) {
				continue
			}
			south := expedition.Point{X: x, Y: y + 1}
			if !capsOnly && !solid(data, south) {
				face := prefix + "wall-face"
				lamp := prefix + "wall-face-lamp"
				if len(sheet.painted[lamp]) > 0 && squareHash(p)%7 == 3 {
					face = lamp
					// The lamp's pool of light on the floor below it.
					if light := sheet.painted[prefix+"wall-lamp-light"]; len(light) > 0 && y < camera.Max.Y {
						src := paintedVariant(light, p)
						layer := image.NewRGBA(image.Rect(0, 0, res, res))
						imagescale.ApproxBiLinear.Scale(layer, layer.Bounds(), src, src.Bounds(), draw.Src, nil)
						blend(dst, at.Add(image.Pt(0, res)), layer, true)
					}
				}
				sheet.drawAt(canvas, face, at, res, p)
			}
			sheet.drawAt(canvas, prefix+"wall-cap", top, res, p)
			north := !solid(data, expedition.Point{X: x, Y: y - 1})
			east := !solid(data, expedition.Point{X: x + 1, Y: y})
			west := !solid(data, expedition.Point{X: x - 1, Y: y})
			for _, rim := range []struct {
				open bool
				key  string
			}{{north, "north"}, {east, "east"}, {west, "west"}, {north && west, "corner"}} {
				if key := prefix + "wall-rim-" + rim.key; rim.open && len(sheet.painted[key]) > 0 {
					sheet.drawAt(canvas, key, top, res, p)
				}
			}
		}
	}
}

// wallOccluderAt is the raised walls' caps alone, at size pixels a square,
// for laying over the figures; nil where a site has no raised walls.
func (a artwork) wallOccluderAt(data world.WestgateScene, camera image.Rectangle, size int) *image.RGBA {
	if back := a.backdropFor(data); back != nil {
		return backdropFront(back, camera, size)
	}
	if _, _, ok := a.raisedWalls(data); !ok {
		return nil
	}
	res := a.groundRes(data)
	caps := image.NewRGBA(image.Rect(0, 0, camera.Dx()*res, camera.Dy()*res))
	a.paintRaisedWalls(caps, data, camera, res, true)
	if res == size {
		return caps
	}
	out := image.NewRGBA(image.Rectangle{Max: camera.Size().Mul(size)})
	imagescale.ApproxBiLinear.Scale(out, out.Bounds(), caps, caps.Bounds(), draw.Src, nil)
	return out
}

// occluderSquare cuts one square of the caps, or nil where no wall stands
// over it.
func occluderSquare(caps *image.RGBA, camera image.Rectangle, p expedition.Point, size int) *image.RGBA {
	at := image.Pt((p.X-camera.Min.X)*size, (p.Y-camera.Min.Y)*size)
	src := image.Rect(0, 0, size, size).Add(at).Intersect(caps.Bounds())
	opaque := false
	for y := src.Min.Y; y < src.Max.Y && !opaque; y++ {
		for x := src.Min.X; x < src.Max.X; x++ {
			if caps.RGBAAt(x, y).A > 0 {
				opaque = true
				break
			}
		}
	}
	if !opaque {
		return nil
	}
	square := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(square, src.Sub(at), caps, src.Min, draw.Src)
	return square
}
