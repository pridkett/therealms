package lobby

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
)

type terrainAtlas struct {
	Size    [2]int   `json:"tile_pixels"`
	Anchor  [2]int   `json:"anchor"`
	Polygon [][2]int `json:"polygon"`
	Columns int      `json:"atlas_columns"`
	Names   []string `json:"atlas_tiles"`
	Edges   []struct {
		Index    int    `json:"index"`
		Neighbor [2]int `json:"neighbor_delta"`
	} `json:"edges"`
}

type regionalAtlas struct {
	terrainAtlas
	image  image.Image
	lookup map[string]image.Point
}

func showSurvey(terminal *door.Session, tiles []frontier.Tile, center travel.Hex, caption string) error {
	bitmap, err := paintSurvey(tiles, center)
	if err != nil {
		return err
	}
	panel := screen.Splash{PNG: bitmap, Caption: caption, Theme: screen.Amber}
	if err := panel.Show(menuPort{terminal}, terminal.GetKey); !errors.Is(err, screen.ErrUnavailable) {
		return err
	}
	var visible []string
	for _, tile := range tiles {
		if tile.Landmark != "" {
			visible = append(visible, tile.Landmark)
		}
	}
	_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Surveyed landmarks", Info: visible, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: "Back"}},
	})
	return err
}

var loadRegionalAtlas = sync.OnceValues(func() (*regionalAtlas, error) {
	const dir = "tiles/regional-terrain/"
	var spec terrainAtlas
	manifest, err := art.RegionalAssets.ReadFile(dir + "manifest.json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(manifest, &spec); err != nil {
		return nil, err
	}
	encoded, err := art.RegionalAssets.ReadFile(dir + "tiles.png")
	if err != nil {
		return nil, err
	}
	atlas, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	lookup := make(map[string]image.Point, len(spec.Names))
	for i, name := range spec.Names {
		lookup[name] = image.Pt((i%spec.Columns)*spec.Size[0], (i/spec.Columns)*spec.Size[1])
	}
	return &regionalAtlas{terrainAtlas: spec, image: atlas, lookup: lookup}, nil
})

func (atlas *regionalAtlas) drawTile(dst draw.Image, key string, at image.Point) {
	if src, ok := atlas.lookup[key]; ok {
		box := image.Rectangle{Max: image.Pt(atlas.Size[0], atlas.Size[1])}.Add(at)
		draw.Draw(dst, box, atlas.image, src, draw.Over)
	}
}

func paintSurvey(tiles []frontier.Tile, center travel.Hex) ([]byte, error) {
	spec, err := loadRegionalAtlas()
	if err != nil {
		return nil, err
	}

	visible := make(map[travel.Hex]frontier.Tile)
	pixel := func(hex travel.Hex) image.Point {
		q, r := hex.Q-center.Q, hex.R-center.R
		return image.Pt(q*36, q*21+r*42)
	}
	bounds := image.Rect(0, 0, spec.Size[0], spec.Size[1])
	for _, tile := range tiles {
		q, r := tile.At.Q-center.Q, tile.At.R-center.R
		if absHex(q) <= 5 && absHex(r) <= 5 && absHex(q+r) <= 5 {
			visible[tile.At] = tile
			bounds = bounds.Union(image.Rectangle{Max: image.Pt(spec.Size[0], spec.Size[1])}.Add(pixel(tile.At)))
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx()+16, bounds.Dy()+16))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{R: 16, G: 23, B: 28, A: 255}), image.Point{}, draw.Src)
	for _, tile := range tiles {
		if _, ok := visible[tile.At]; !ok {
			continue
		}
		at := pixel(tile.At).Sub(bounds.Min).Add(image.Pt(8, 8))
		name := tile.Terrain
		switch name {
		case "water", "wetland":
			name = "lake"
		case "grass":
			name = "plains"
		}
		spec.drawTile(dst, name, at)
		if tile.Road {
			mask := 0
			for _, edge := range spec.Edges {
				neighbor := travel.Hex{Q: tile.At.Q + edge.Neighbor[0], R: tile.At.R + edge.Neighbor[1]}
				if visible[neighbor].Road {
					mask |= 1 << edge.Index
				}
			}
			if mask != 0 {
				spec.drawTile(dst, fmt.Sprintf("road-%02d", mask), at)
			}
		}
		if tile.At == travel.PumpHouse {
			spec.drawTile(dst, "cave", at)
		}
		mark := color.RGBA{}
		switch {
		case tile.At == center:
			mark = color.RGBA{R: 250, G: 219, B: 126, A: 255}
		case tile.Service == "market":
			mark = color.RGBA{R: 234, G: 153, B: 85, A: 255}
		case tile.Service == "temple":
			mark = color.RGBA{R: 184, G: 222, B: 231, A: 255}
		}
		if mark.A != 0 {
			for y := -5; y <= 5; y++ {
				span := 5 - absHex(y)
				for x := -span; x <= span; x++ {
					dst.Set(at.X+24+x, at.Y+21+y, mark)
				}
			}
		}
	}
	var result bytes.Buffer
	if err := png.Encode(&result, dst); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func absHex(n int) int {
	return max(n, -n)
}
