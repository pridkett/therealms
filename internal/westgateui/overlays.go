package westgateui

import (
	"fmt"
	"image"
	"image/draw"
	"path"
	"slices"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// overlayRule lays a painted effect over ground. It applies to squares whose
// ground matches On and whose neighbours match North, South, East and West
// (each a list of ground keys; "*" globs work), then to Chance of those.
type overlayRule struct {
	Tile   string   `json:"tile"`
	On     []string `json:"on"`
	North  []string `json:"north,omitempty"`
	South  []string `json:"south,omitempty"`
	East   []string `json:"east,omitempty"`
	West   []string `json:"west,omitempty"`
	Chance float64  `json:"chance,omitempty"`
	// Blend is over (the default), multiply for shadows and stains, or
	// screen for light.
	Blend string `json:"blend,omitempty"`
	seed  uint32
}

func (r overlayRule) check() error {
	if len(r.On) == 0 {
		return fmt.Errorf("%s says no ground to lie on", r.Tile)
	}
	if r.Chance < 0 || r.Chance > 1 {
		return fmt.Errorf("%s has chance %v outside 0 to 1", r.Tile, r.Chance)
	}
	if !slices.Contains([]string{"", "over", "multiply", "screen"}, r.Blend) {
		return fmt.Errorf("%s has an unknown blend %q", r.Tile, r.Blend)
	}
	for _, pattern := range slices.Concat(r.On, r.North, r.South, r.East, r.West) {
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("%s has a bad pattern %q", r.Tile, pattern)
		}
	}
	return nil
}

// neighbours holds the ground keys around a square: north, south, east, west.
type neighbours [4]string

func matches(patterns []string, key string) bool {
	for _, pattern := range patterns {
		if ok, _ := path.Match(pattern, key); ok {
			return true
		}
	}
	return false
}

func (r overlayRule) applies(ground string, around neighbours, p expedition.Point) bool {
	if !matches(r.On, ground) {
		return false
	}
	for i, want := range [][]string{r.North, r.South, r.East, r.West} {
		if len(want) > 0 && !matches(want, around[i]) {
			return false
		}
	}
	if r.Chance == 0 || r.Chance == 1 {
		return true
	}
	hash := (uint32(p.X)*0x9e3779b1 ^ uint32(p.Y)*0x85ebca77) + r.seed
	hash ^= hash >> 13
	hash *= 0xc2b2ae35
	hash ^= hash >> 16
	return float64(hash%10000) < r.Chance*10000
}

// drawOverlays lays every overlay that applies to a square, in order.
func (a atlas) drawOverlays(dst *image.RGBA, at image.Point, res int, p expedition.Point, ground string, around neighbours) {
	for _, rule := range a.overlays {
		if !rule.applies(ground, around, p) {
			continue
		}
		src := paintedVariant(a.painted[rule.Tile], expedition.Point{X: p.X + int(rule.seed%7), Y: p.Y})
		rect := image.Rect(0, 0, res, res).Add(at)
		if rule.Blend == "" || rule.Blend == "over" {
			imagescale.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Over, nil)
			continue
		}
		layer := image.NewRGBA(image.Rect(0, 0, res, res))
		imagescale.ApproxBiLinear.Scale(layer, layer.Bounds(), src, src.Bounds(), draw.Src, nil)
		blend(dst, at, layer, rule.Blend == "screen")
	}
}

// blend multiplies or screens a premultiplied layer into dst, weighted by
// the layer's alpha.
func blend(dst *image.RGBA, at image.Point, layer *image.RGBA, screen bool) {
	b := layer.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			li := layer.PixOffset(x, y)
			alpha := int(layer.Pix[li+3])
			if alpha == 0 || !image.Pt(at.X+x, at.Y+y).In(dst.Bounds()) {
				continue
			}
			di := dst.PixOffset(at.X+x, at.Y+y)
			for c := 0; c < 3; c++ {
				d := int(dst.Pix[di+c])
				l := int(layer.Pix[li+c]) * 255 / alpha // straight colour
				var out int
				if screen {
					out = 255 - (255-d)*(255-l)/255
				} else {
					out = d * l / 255
				}
				dst.Pix[di+c] = uint8(d + (out-d)*alpha/255)
			}
		}
	}
}

// groundKey is the painted ground key under a square, or "" off the board
// or where it is unseen.
func (a artwork) groundKey(data world.WestgateScene, p expedition.Point) string {
	if p.Y < 1 || p.Y > len(data.Tiles) || p.X < 1 || p.X > len(data.Tiles[p.Y-1]) {
		return ""
	}
	tile := data.Tiles[p.Y-1][p.X-1]
	if tile.Kind == "" {
		return ""
	}
	if prefix := scenePalette(data); prefix != "" {
		below := expedition.Point{X: p.X, Y: p.Y + 1}
		face := below.Y <= len(data.Tiles) && data.Tiles[below.Y-1][below.X-1].Kind != "" && data.Tiles[below.Y-1][below.X-1].Kind != expedition.Wall
		return a.signatureGround(prefix, tile, face)
	}
	base, _ := terrain(tile, p, data)
	return base
}

func (a artwork) groundNeighbours(data world.WestgateScene, p expedition.Point) neighbours {
	return neighbours{
		a.groundKey(data, expedition.Point{X: p.X, Y: p.Y - 1}),
		a.groundKey(data, expedition.Point{X: p.X, Y: p.Y + 1}),
		a.groundKey(data, expedition.Point{X: p.X + 1, Y: p.Y}),
		a.groundKey(data, expedition.Point{X: p.X - 1, Y: p.Y}),
	}
}
