package lobby

import (
	"image"
	"slices"

	"github.com/pridkett/therealms/internal/travel"
)

// overlandGroundKey names everything the painted terrain under the routes
// and highlights depends on. The chart's tiles never change after
// newOverlandMap, so they are part of the cache's owner rather than the key.
type overlandGroundKey struct {
	atlas  *regionalAtlas
	center travel.Hex
	radius int
	panel  image.Rectangle
	size   image.Point
}

// overlandGroundCache keeps the last painted terrain panel. Scaling the
// native hex art to the panel is most of a frame's cost, and a pointer move
// only changes the highlights drawn on top.
type overlandGroundCache struct {
	key        overlandGroundKey
	valid      bool
	pix        *image.NRGBA
	cells      []overlandCell
	projection overlandProjection
}

func (c *overlandGroundCache) restore(key overlandGroundKey, dst *image.NRGBA, frame *overlandFrame) bool {
	if c == nil || !c.valid || c.key != key {
		return false
	}
	copyNRGBA(dst, c.pix)
	frame.cells = append(frame.cells, c.cells...)
	frame.projection = c.projection
	return true
}

func (c *overlandGroundCache) save(key overlandGroundKey, src *image.NRGBA, frame *overlandFrame) {
	if c == nil {
		return
	}
	area := key.panel.Intersect(src.Bounds())
	if c.pix == nil || c.pix.Rect != area {
		c.pix = image.NewNRGBA(area)
	}
	copyNRGBA(c.pix, src.SubImage(area).(*image.NRGBA))
	c.key, c.valid = key, true
	c.cells = slices.Clone(frame.cells)
	c.projection = frame.projection
}

// copyNRGBA copies the pixels where dst and src overlap.
func copyNRGBA(dst, src *image.NRGBA) {
	area := dst.Rect.Intersect(src.Rect)
	width := area.Dx() * 4
	for y := area.Min.Y; y < area.Max.Y; y++ {
		d := dst.PixOffset(area.Min.X, y)
		s := src.PixOffset(area.Min.X, y)
		copy(dst.Pix[d:d+width], src.Pix[s:s+width])
	}
}
