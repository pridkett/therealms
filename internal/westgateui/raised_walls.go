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
// object, such as a bookcase in a gap or a lowered portcullis, is floor
// with the object on it.
func wallBlock(data world.WestgateScene, p expedition.Point) bool {
	if p.Y < 1 || p.Y > len(data.Tiles) || p.X < 1 || p.X > len(data.Tiles[p.Y-1]) {
		return true
	}
	tile := data.Tiles[p.Y-1][p.X-1]
	return tile.Kind == expedition.Wall && tile.Object == ""
}

// paintRaisedWalls draws every raised wall over the camera's floor, row by
// row from the north so a cap lies over the floor north of it. With
// capsOnly, it draws only the caps and rims: the part that stands in front
// of a figure north of the wall.
func (a artwork) paintRaisedWalls(dst *image.RGBA, data world.WestgateScene, camera image.Rectangle, res int, capsOnly bool) {
	sheet, prefix, ok := a.raisedWalls(data)
	if !ok {
		return
	}
	// One row past the camera: its caps reach up into the last row shown.
	for y := camera.Min.Y; y <= camera.Max.Y; y++ {
		for x := camera.Min.X; x < camera.Max.X; x++ {
			p := expedition.Point{X: x, Y: y}
			if y > len(data.Tiles) || !wallBlock(data, p) || data.Tiles[y-1][x-1].Kind == "" {
				continue
			}
			at := image.Pt((x-camera.Min.X)*res, (y-camera.Min.Y)*res)
			if !capsOnly {
				if south := (expedition.Point{X: x, Y: y + 1}); !wallBlock(data, south) {
					sheet.drawAt(dst, prefix+"wall-face", at, res, p)
				}
			}
			top := at.Sub(image.Pt(0, res/2))
			sheet.drawAt(dst, prefix+"wall-cap", top, res, p)
			north := !wallBlock(data, expedition.Point{X: x, Y: y - 1})
			east := !wallBlock(data, expedition.Point{X: x + 1, Y: y})
			west := !wallBlock(data, expedition.Point{X: x - 1, Y: y})
			for _, rim := range []struct {
				open bool
				key  string
			}{{north, "north"}, {east, "east"}, {west, "west"}, {north && west, "corner"}} {
				if key := prefix + "wall-rim-" + rim.key; rim.open && len(sheet.painted[key]) > 0 {
					sheet.drawAt(dst, key, top, res, p)
				}
			}
		}
	}
}

// wallOccluderAt is the raised walls' caps alone, at size pixels a square,
// for laying over the figures; nil where a site has no raised walls.
func (a artwork) wallOccluderAt(data world.WestgateScene, camera image.Rectangle, size int) *image.RGBA {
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
