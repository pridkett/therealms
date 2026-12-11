package westgateui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const ambushArtDir = "tiles/roadside-ambush/"

var ambushRunnerArt = sync.OnceValues(func() ([4]image.Image, error) {
	var sprites [4]image.Image
	file, err := art.AmbushAssets.Open(ambushArtDir + "runners.png")
	if err != nil {
		return sprites, err
	}
	defer file.Close()
	sheet, err := png.Decode(file)
	if err != nil {
		return sprites, err
	}
	crops, ok := sheet.(interface {
		SubImage(image.Rectangle) image.Image
	})
	const pixels = 128
	if !ok || sheet.Bounds().Size() != image.Pt(2*pixels, 2*pixels) {
		return sprites, fmt.Errorf("roadside runner art needs four %d-pixel cells", pixels)
	}
	for i := range sprites {
		at := image.Pt(i%2, i/2).Mul(pixels)
		sprites[i] = crops.SubImage(image.Rectangle{Min: at, Max: at.Add(image.Pt(pixels, pixels))})
	}
	// The bestiary's painted sheets supersede the first roadside masters.
	for i, id := range []string{"brush-runner", "ridge-runner"} {
		if idle := sheetPose(id, false, poseIdle); idle != nil {
			sprites[i], sprites[i+2] = idle, sheetPose(id, false, poseFallen)
		}
	}
	return sprites, nil
})

func loadAmbushArt(assets artwork) (artwork, error) {
	names := []string{
		"floor-0", "floor-1", "floor-2", "floor-3",
		"cover-0", "cover-1", "cover-2", "cover-3",
		"wall-0", "wall-1", "wall-2", "wall-3",
		"exit",
	}
	var err error
	assets.signature, err = loadAtlasFrom(art.AmbushAssets, ambushArtDir+"terrain.png", atlasLayout{Columns: 4, Tiles: names})
	if err != nil {
		return assets, err
	}
	assets.ambushGround = make(map[string]*image.RGBA, len(names))
	for _, name := range names {
		tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
		draw.Draw(tile, tile.Bounds(), assets.signature.bitmap, assets.signature.cells[name], draw.Src)
		assets.ambushGround[name] = tile
	}
	trail := assets.ambushGround["floor-1"]
	for phase := range 2 {
		frame := image.NewRGBA(trail.Bounds())
		for y := 0; y < tileSize; y++ {
			for x := 0; x < tileSize; x++ {
				along := x
				if phase == 1 {
					along = tileSize - 1 - x
				}
				frame.SetRGBA(x, y, trail.RGBAAt(y, along))
			}
		}
		assets.ambushGround[fmt.Sprintf("trail-%d", phase)] = frame
	}
	assets.fog, err = loadBattleFog()
	if err != nil {
		return assets, err
	}
	assets.runners, err = ambushRunnerArt()
	assets.decals = nil
	return assets, err
}

func ambushActorSprite(sprites [4]image.Image, actor expedition.Actor) image.Image {
	var index int
	switch actor.ID {
	case "brush-runner":
		index = 0
	case "ridge-runner":
		index = 1
	default:
		return nil
	}
	if actor.Condition() == expedition.Dead {
		index += 2
	}
	return sprites[index]
}

func ambushTerrainFrame(point expedition.Point, tile expedition.Tile) string {
	hash := uint32(point.X)*0x97b47ad1 ^ uint32(point.Y)*0xb1984b65
	variant := int((hash ^ (hash >> 21)) & 3)
	kind := "floor"
	switch {
	case tile.Cover:
		kind = "cover"
	case tile.Kind == expedition.Wall:
		kind = "wall"
	case point.Y == 3 && point.X <= 7:
		// Keep the worn trail cohesive between the entry and the first cover.
		variant = 1
	case variant == 1:
		variant = int((hash >> 8) % 3)
		if variant > 0 {
			variant++
		}
	}
	return kind + "-" + strconv.Itoa(variant)
}

type ambushSurface struct {
	bitmap     *image.RGBA
	remembered bool
}

func (a artwork) paintAmbushGround(dst *image.RGBA, data world.WestgateScene, camera image.Rectangle) {
	// Include the neighbors just beyond the camera so panning leaves the art
	// on a square unchanged. Only the worker's observed terrain is available.
	surfaces := make(map[image.Point]ambushSurface)
	extent := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
	nearby := camera.Inset(-1).Intersect(extent)
	for y := nearby.Min.Y; y < nearby.Max.Y; y++ {
		for x := nearby.Min.X; x < nearby.Max.X; x++ {
			pt := image.Pt(x, y)
			tile := data.Tiles[pt.Y-1][pt.X-1]
			if tile.Kind == "" {
				continue
			}
			key := ambushTerrainFrame(expedition.Point{X: pt.X, Y: pt.Y}, tile)
			bitmap := a.ambushGround[key]
			if key == "floor-1" {
				bitmap = a.ambushGround[fmt.Sprintf("trail-%d", pt.X&1)]
			}
			surfaces[pt] = ambushSurface{bitmap: bitmap, remembered: tile.Remembered}
		}
	}
	for squareY := camera.Min.Y; squareY < camera.Max.Y; squareY++ {
		for squareX := camera.Min.X; squareX < camera.Max.X; squareX++ {
			pt := image.Pt(squareX, squareY)
			position := expedition.Point{X: pt.X, Y: pt.Y}
			at := tileOffset(camera, position)
			center, known := surfaces[pt]
			if !known {
				a.paintBattleFog(dst, at, position)
				continue
			}
			for y := 0; y < tileSize; y++ {
				dy, sy, wy := ambushEdge(y)
				for x := 0; x < tileSize; x++ {
					dx, sx, wx := ambushEdge(x)
					pixel := center.sample(x, y)
					if wx != 0 || wy != 0 {
						fog := a.fogAt(pt, x, y)
						near := surfaces[pt.Add(image.Pt(dx, 0))].sampleOrFog(sx, y, fog)
						top := surfaces[pt.Add(image.Pt(0, dy))].sampleOrFog(x, sy, fog)
						corner := surfaces[pt.Add(image.Pt(dx, dy))].sampleOrFog(sx, sy, fog)
						pixel = mixAmbushColor(mixAmbushColor(pixel, near, wx), mixAmbushColor(top, corner, wx), wy)
					}
					dst.SetRGBA(at.X+x, at.Y+y, pixel)
				}
			}
			if data.Tiles[pt.Y-1][pt.X-1].Exit {
				a.signature.draw(dst, "exit", at)
			}
		}
	}
}

// Reflect samples across the shared edge. The cubic ramp gives both squares
// the same color at their meeting point and leaves the middle of each intact.
func ambushEdge(pixel int) (direction, sample, weight int) {
	direction = 1
	inset := tileSize - 1 - pixel
	if pixel < tileSize/2 {
		direction, inset = -1, pixel
	}
	const fringe = 9
	if inset >= fringe {
		return 0, pixel, 0
	}
	n := fringe - inset
	weight = 128 * n * n * (3*fringe - 2*n) / (fringe * fringe * fringe)
	return direction, tileSize - 1 - pixel, weight
}

func (s ambushSurface) sample(x, y int) color.RGBA {
	pixel := s.bitmap.RGBAAt(x, y)
	if s.remembered {
		gray := color.GrayModel.Convert(pixel).(color.Gray).Y
		return mixAmbushColor(pixel, color.RGBA{R: gray / 2, G: gray / 2, B: gray / 2, A: 255}, 94)
	}
	return pixel
}

func (s ambushSurface) sampleOrFog(x, y int, fog color.RGBA) color.RGBA {
	if s.bitmap == nil {
		return fog
	}
	return s.sample(x, y)
}

func mixAmbushColor(a, b color.RGBA, weight int) color.RGBA {
	mix := func(x, y uint8) uint8 {
		return uint8((int(x)*(256-weight) + int(y)*weight + 128) >> 8)
	}
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}
