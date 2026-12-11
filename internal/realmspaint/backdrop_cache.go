package realmspaint

import (
	"image"
	"image/draw"
	"sync"
)

// The backdrop scales the full landscape painting, which costs far more than
// everything drawn on top of it. Screens repaint on every pointer move, so
// keep the few most recent results and copy them instead.
const backdropCacheSize = 4

type backdropKey struct {
	bounds     image.Rectangle
	nrgba      bool
	edge, mark int
}

type backdropCache struct {
	mu      sync.Mutex
	entries []backdropEntry
}

type backdropEntry struct {
	key backdropKey
	img draw.Image
}

var backdrops backdropCache

func keyFor(dst draw.Image, units func(int) int) (backdropKey, bool) {
	key := backdropKey{bounds: dst.Bounds(), edge: units(8), mark: units(4)}
	if Landscape() == nil {
		// Without the painting the backdrop tints whatever dst held.
		return key, false
	}
	switch dst.(type) {
	case *image.NRGBA:
		key.nrgba = true
	case *image.RGBA:
	default:
		return key, false
	}
	return key, true
}

func (c *backdropCache) lookup(dst draw.Image, units func(int) int) draw.Image {
	key, ok := keyFor(dst, units)
	if !ok {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, entry := range c.entries {
		if entry.key == key {
			copy(c.entries[1:i+1], c.entries[:i])
			c.entries[0] = entry
			return entry.img
		}
	}
	return nil
}

func (c *backdropCache) store(dst draw.Image, units func(int) int) {
	key, ok := keyFor(dst, units)
	if !ok {
		return
	}
	var saved draw.Image
	switch src := dst.(type) {
	case *image.NRGBA:
		saved = &image.NRGBA{Pix: append([]uint8(nil), src.Pix...), Stride: src.Stride, Rect: src.Rect}
	case *image.RGBA:
		saved = &image.RGBA{Pix: append([]uint8(nil), src.Pix...), Stride: src.Stride, Rect: src.Rect}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = append([]backdropEntry{{key, saved}}, c.entries...)
	if len(c.entries) > backdropCacheSize {
		c.entries = c.entries[:backdropCacheSize]
	}
}

// copyPixels overwrites dst with a cached image of the same type and bounds.
func copyPixels(dst, src draw.Image) {
	switch d := dst.(type) {
	case *image.NRGBA:
		s := src.(*image.NRGBA)
		copyRows(d.Pix, d.Stride, s.Pix, s.Stride, d.Rect.Dx()*4, d.Rect.Dy())
	case *image.RGBA:
		s := src.(*image.RGBA)
		copyRows(d.Pix, d.Stride, s.Pix, s.Stride, d.Rect.Dx()*4, d.Rect.Dy())
	}
}

func copyRows(dst []uint8, dstStride int, src []uint8, srcStride, width, rows int) {
	for y := 0; y < rows; y++ {
		copy(dst[y*dstStride:y*dstStride+width], src[y*srcStride:y*srcStride+width])
	}
}
