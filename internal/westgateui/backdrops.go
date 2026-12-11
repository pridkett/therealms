package westgateui

import (
	"image"
	"image/draw"
	"io/fs"
	"strings"
	"sync"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// A painted backdrop is a whole battle map in one picture, 128 pixels a
// square, with a 128-pixel band above the board for the northern walls to
// rise into. Its front layer holds what stands in front of a figure north
// of a wall, and is laid over the figures. Things that change, such as a
// lever or the bookcase, stay sprites drawn over the backdrop.

// backdropTop is the band above the board in a backdrop.
const backdropTop = sheetCell

type backdrop struct {
	ground, front, light *image.RGBA
	walls                []string // guide.txt's rows, to check the board matches

	lampsOnce sync.Once
	lamps     []expedition.Point // squares where painted lamps shine brightest
}

var backdrops sync.Map // folder → *backdrop, or nil where there is none

// backdropFolder names the folder of a site's backdrop.
func backdropFolder(site string) string {
	if site == world.WestgateSite {
		return "pump-house"
	}
	return site
}

func loadBackdrop(folder string) *backdrop {
	if b, ok := backdrops.Load(folder); ok {
		return b.(*backdrop)
	}
	dir := "bestiary/backdrops/" + folder + "/"
	var b *backdrop
	ground, okGround := bestiaryImage(dir + "backdrop.png")
	front, okFront := bestiaryImage(dir + "front.png")
	guide, err := fs.ReadFile(art.BestiaryAssets, dir+"guide.txt")
	if okGround && okFront && err == nil {
		b = &backdrop{ground: toRGBA(ground), front: toRGBA(front)}
		if light, ok := bestiaryImage(dir + "light.png"); ok {
			b.light = toRGBA(light)
		}
		for _, row := range strings.Split(string(guide), "\n")[:expedition.Height] {
			b.walls = append(b.walls, row)
		}
	}
	actual, _ := backdrops.LoadOrStore(folder, b)
	return actual.(*backdrop)
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	out := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// backdropFor returns the scene's painted backdrop, or nil where the site
// has none, the board's walls are not the ones it was painted for, or an
// installed art pack replaces the site's tiles.
func (a artwork) backdropFor(data world.WestgateScene) *backdrop {
	if len(a.room.overrides) > 0 || len(a.signature.overrides) > 0 {
		return nil
	}
	return sceneBackdrop(data)
}

// sceneBackdrop is backdropFor without regard to installed art.
func sceneBackdrop(data world.WestgateScene) *backdrop {
	if data.Site == expedition.AmbushSite || data.Site == world.DuelSite || len(data.Tiles) != expedition.Height {
		return nil
	}
	b := loadBackdrop(backdropFolder(data.Site))
	if b == nil || len(b.walls) != expedition.Height {
		return nil
	}
	for y, row := range data.Tiles {
		if len(row) != expedition.Width || len(b.walls[y]) != expedition.Width {
			return nil
		}
		for x, tile := range row {
			if tile.Kind == "" {
				continue // unseen
			}
			if (b.walls[y][x] == '#') != (tile.Kind == expedition.Wall && tile.Object == "") && tile.Object != "lowered-portcullis" {
				return nil
			}
		}
	}
	return b
}

// backdropRect is the part of a backdrop the camera shows.
func backdropRect(camera image.Rectangle) image.Rectangle {
	return image.Rect((camera.Min.X-1)*sheetCell, backdropTop+(camera.Min.Y-1)*sheetCell,
		(camera.Max.X-1)*sheetCell, backdropTop+(camera.Max.Y-1)*sheetCell)
}

// paintBackdrop lays the painted map under the camera, then the sprites
// for what changes, fog and remembered squares.
func (a artwork) paintBackdrop(dst *image.RGBA, b *backdrop, data world.WestgateScene, camera image.Rectangle) {
	draw.Draw(dst, dst.Bounds(), b.ground, backdropRect(camera).Min, draw.Src)
	res := sheetCell
	prefix := scenePalette(data)
	for y := camera.Min.Y; y < camera.Max.Y; y++ {
		for x := camera.Min.X; x < camera.Max.X; x++ {
			p := expedition.Point{X: x, Y: y}
			at := image.Pt((x-camera.Min.X)*res, (y-camera.Min.Y)*res)
			tile := data.Tiles[y-1][x-1]
			if tile.Kind == "" {
				a.paintBattleFogAt(dst, at, p, res)
				continue
			}
			// Only things that change are sprites; the rest is painted.
			if tile.Object != "" && tile.Object != "window-recess" || tile.Trap != "" {
				if prefix != "" {
					a.drawSignatureObject(dst, at, prefix, tile, res, p)
				} else if _, feature := terrain(tile, p, data); feature != "" {
					a.room.drawAt(dst, feature, at, res, p)
				}
			}
			if tile.Remembered {
				drawRememberedAt(dst, at, res)
			}
		}
	}
}

// backdropFront is the front layer under the camera at size pixels a square.
func backdropFront(b *backdrop, camera image.Rectangle, size int) *image.RGBA {
	src := b.front.SubImage(backdropRect(camera)).(*image.RGBA)
	out := image.NewRGBA(image.Rectangle{Max: camera.Size().Mul(size)})
	if size == sheetCell {
		draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
		return out
	}
	scaleInto(out, src)
	return out
}

func scaleInto(dst *image.RGBA, src image.Image) {
	imagescale.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
}
