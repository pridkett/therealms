package westgateui

import (
	"image"
	"image/color"
	"math"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func paintOutdoorHorizon(dst *image.RGBA, facing int) {
	sky := color.RGBA{R: 89, G: 143, B: 173, A: 255}
	haze := color.RGBA{R: 191, G: 202, B: 172, A: 255}
	hills := color.RGBA{R: 100, G: 135, B: 123, A: 255}
	woods := color.RGBA{R: 75, G: 112, B: 87, A: 255}
	grass := color.RGBA{R: 46, G: 62, B: 43, A: 255}
	for x := range viewWidth {
		u := float64(x + facing*100)
		ridge := viewHorizon - 14 + int(7*math.Sin(u/57)+4*math.Sin(u/26))
		treeline := ridge + 10 + int(3*math.Sin(u/18)+2*math.Sin(u/4))
		for y := range viewHeight {
			var c color.RGBA
			switch {
			case y < ridge:
				c = mixAmbushColor(sky, haze, min(256, y*256/viewHorizon))
			case y < treeline:
				c = hills
			case y < viewHorizon:
				c = woods
			default:
				c = mixAmbushColor(woods, grass, min(256, (y-viewHorizon)*8))
			}
			dst.SetRGBA(x, y, c)
		}
	}
}

func (a artwork) paintAmbushRay(view *perspective, data world.WestgateScene, origin, ray direction,
	wall wallHit, x, y int, up, height float64) {
	if wall.depth < viewFar && height >= 0 {
		// Impassable banks and scrub have broken silhouettes against the sky.
		rim := .92 + .11*math.Sin(float64(wall.texX)*.48) + .12*math.Sin(float64(wall.texX+wall.point.X*4+wall.point.Y)*.21)
		if height <= rim {
			tile := sceneTile(data, wall.point)
			texY := min(tileSize-1, int((1-height/rim)*tileSize))
			c := a.signature.sample(ambushTerrainFrame(wall.point, tile), wall.texX, texY)
			view.set(x, y, shade(c, wall.depth), wall.point)
		}
		return
	}
	if up >= 0 {
		return
	}
	depth := -eyeHeight / up
	if depth > wall.depth {
		return
	}
	u, v := origin.x+depth*ray.x, origin.y+depth*ray.y
	p := expedition.Point{X: int(math.Floor(u)), Y: int(math.Floor(v))}
	tile := sceneTile(data, p)
	if tile.Kind == "" || tile.Opaque {
		return
	}
	tx, ty := int((u-float64(p.X))*tileSize), int((v-float64(p.Y))*tileSize)
	key := ambushTerrainFrame(p, tile)
	bitmap := a.ambushGround[key]
	if key == "floor-1" {
		bitmap = a.ambushGround["trail-0"]
		if p.X&1 != 0 {
			bitmap = a.ambushGround["trail-1"]
		}
	}
	if bitmap != nil {
		c := shade(bitmap.RGBAAt(tx, ty), depth)
		if tile.Remembered {
			c = mixAmbushColor(c, view.RGBAAt(x, y), 128)
		}
		view.set(x, y, c, p)
	}
}
