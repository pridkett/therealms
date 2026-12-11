package westgateui

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"strings"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/internal/expedition"
)

// paintedTiles reads a site's painted sheets and the tiles.json that maps
// each board key to its variants, each a stack of 128-pixel cells; a
// variant ending in "flip" is mirrored, for more floor from the same art.
func paintedTiles(site string) (map[string][]image.Image, error) {
	tiles, _, err := paintedSite(site)
	return tiles, err
}

// paintedSite reads a site's painted tiles and the overlays laid on them.
func paintedSite(site string) (map[string][]image.Image, []overlayRule, error) {
	dir := "bestiary/sites/" + site + "/"
	var manifest struct {
		Format   string              `json:"format"`
		Tiles    map[string][]string `json:"tiles"`
		Overlays []overlayRule       `json:"overlays"`
		Soft     []string            `json:"soft"`
		Seamless []string            `json:"seamless"`
	}
	raw, err := readBestiary(dir + "tiles.json")
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Format != "realms.painted-tiles.v1" {
		return nil, nil, fmt.Errorf("%stiles.json: not a painted tile map: %v", dir, err)
	}
	sheets := map[string]image.Image{}
	tiles := make(map[string][]image.Image, len(manifest.Tiles))
	for key, variants := range manifest.Tiles {
		for _, variant := range variants {
			cell := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
			variant, flip := strings.CutSuffix(strings.TrimSpace(variant), " flip")
			for _, layer := range strings.Split(variant, "+") {
				var sheet string
				var col, row int
				// A layer may move part of its cell: "sheet col row x0 y0 x1 y1 > X0 Y0 X1 Y1"
				// scales that part of the cell onto the other.
				part, onto, moved := strings.Cut(layer, ">")
				var from, to image.Rectangle
				if moved {
					if _, err := fmt.Sscan(part, &sheet, &col, &row, &from.Min.X, &from.Min.Y, &from.Max.X, &from.Max.Y); err != nil {
						return nil, nil, fmt.Errorf("%stiles.json: %s has a bad layer %q", dir, key, layer)
					}
					if _, err := fmt.Sscan(onto, &to.Min.X, &to.Min.Y, &to.Max.X, &to.Max.Y); err != nil {
						return nil, nil, fmt.Errorf("%stiles.json: %s has a bad layer %q", dir, key, layer)
					}
				} else if _, err := fmt.Sscan(layer, &sheet, &col, &row); err != nil {
					return nil, nil, fmt.Errorf("%stiles.json: %s has a bad layer %q", dir, key, layer)
				}
				img := sheets[sheet]
				if img == nil {
					var ok bool
					if img, ok = bestiaryImage(dir + sheet + ".png"); !ok {
						return nil, nil, fmt.Errorf("%stiles.json: %s names a missing sheet %q", dir, key, sheet)
					}
					sheets[sheet] = img
				}
				at := img.Bounds().Min.Add(image.Pt(col, row).Mul(sheetCell))
				if moved {
					// A part may come from anywhere on the sheet, for
					// sheets whose rows are not a square tall.
					if !from.Add(at).In(img.Bounds()) {
						return nil, nil, fmt.Errorf("%stiles.json: %s reaches past %s.png", dir, key, sheet)
					}
				} else if !image.Rect(0, 0, sheetCell, sheetCell).Add(at).In(img.Bounds()) {
					return nil, nil, fmt.Errorf("%stiles.json: %s reaches past %s.png", dir, key, sheet)
				}
				if moved {
					whole := image.Rect(0, 0, sheetCell, sheetCell)
					if !to.In(whole) || from.Empty() || to.Empty() {
						return nil, nil, fmt.Errorf("%stiles.json: %s moves a part outside its cell", dir, key)
					}
					imagescale.CatmullRom.Scale(cell, to, img, from.Add(at), draw.Over, nil)
					continue
				}
				draw.Draw(cell, cell.Bounds(), img, at, draw.Over)
			}
			if flip {
				cell = mirrored(cell)
			}
			tiles[key] = append(tiles[key], cell)
		}
	}
	for i, rule := range manifest.Overlays {
		if len(tiles[rule.Tile]) == 0 {
			return nil, nil, fmt.Errorf("%stiles.json: overlay %d lays %q, which has no painted cells", dir, i, rule.Tile)
		}
		if err := rule.check(); err != nil {
			return nil, nil, fmt.Errorf("%stiles.json: overlay %d: %v", dir, i, err)
		}
		manifest.Overlays[i].seed = uint32(i+1) * 0x27d4eb2d
	}
	for _, key := range manifest.Soft {
		if len(tiles[key]) == 0 {
			return nil, nil, fmt.Errorf("%stiles.json: soft ground %q has no painted cells", dir, key)
		}
	}
	for _, key := range manifest.Seamless {
		if len(tiles[key]) == 0 {
			return nil, nil, fmt.Errorf("%stiles.json: seamless ground %q has no painted cells", dir, key)
		}
	}
	if len(manifest.Soft) > 1 || len(manifest.Seamless) > 0 {
		manifest.Overlays = append([]overlayRule{{On: manifest.Soft, soft: manifest.Soft, seamless: manifest.Seamless}}, manifest.Overlays...)
	}
	return tiles, manifest.Overlays, nil
}

// paintedVariant picks one of a key's variants for a square, the same each
// time, so floors vary without flickering. It never repeats the pick of the
// square to the west or north when it has another to choose.
func paintedVariant(variants []image.Image, p expedition.Point) image.Image {
	n := len(variants)
	if n == 1 {
		return variants[0]
	}
	pick := squareHash(p) % uint32(n)
	west, north := squareHash(expedition.Point{X: p.X - 1, Y: p.Y})%uint32(n), squareHash(expedition.Point{X: p.X, Y: p.Y - 1})%uint32(n)
	for range n {
		if pick != west && (pick != north || n == 2) {
			break
		}
		pick = (pick + 1) % uint32(n)
	}
	return variants[pick]
}

// squareHash mixes a square's coordinates so neighbouring squares land far
// apart (the murmur3 finaliser).
func squareHash(p expedition.Point) uint32 {
	h := uint32(p.X)*0x9e3779b1 + uint32(p.Y)*0x85ebca77
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

// drawAt draws key on a square of res pixels: painted art scaled to fit,
// older 32-pixel art enlarged without smoothing.
func (a atlas) drawAt(dst draw.Image, key string, at image.Point, res int, p expedition.Point) {
	rect := image.Rect(0, 0, res, res).Add(at)
	if key == "bridge-south" && len(a.painted[key]) == 0 && len(a.painted["bridge"]) > 0 {
		key = "bridge"
	}
	if variants := a.painted[key]; len(variants) > 0 && a.overrides[key] == nil {
		src := paintedVariant(variants, p)
		if src.Bounds().Dx() == res {
			draw.Draw(dst, rect, src, src.Bounds().Min, draw.Over)
		} else {
			imagescale.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Over, nil)
		}
		return
	}
	if res == tileSize {
		a.draw(dst, key, at)
		return
	}
	tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	a.draw(tile, key, image.Point{})
	imagescale.NearestNeighbor.Scale(dst, rect, tile, tile.Bounds(), draw.Over, nil)
}

// withPainted gives an atlas the painted tiles of a site, when they load.
func (a atlas) withPainted(site string) atlas {
	tiles, overlays, err := paintedSite(site)
	if err != nil {
		return a
	}
	a.painted, a.overlays = tiles, overlays
	return a
}
