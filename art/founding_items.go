package art

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"sync"
)

//go:embed references/founding-items/atlas-v1.png
var foundingItemsPNG []byte

const foundingItemSize = 176

var foundingItems = sync.OnceValues(func() (*image.NRGBA, error) {
	decoded, err := png.Decode(bytes.NewReader(foundingItemsPNG))
	if err != nil {
		return nil, err
	}
	if decoded.Bounds().Size() != image.Pt(5*foundingItemSize, 4*foundingItemSize) {
		return nil, fmt.Errorf("founding item atlas has unexpected dimensions")
	}
	if img, ok := decoded.(*image.NRGBA); ok {
		return img, nil
	}
	img := image.NewNRGBA(decoded.Bounds())
	draw.Draw(img, img.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return img, nil
})

var foundingItemCells = map[string]image.Point{
	"sword": {0, 0}, "axe": {1, 0}, "dagger": {2, 0}, "shortbow": {3, 0}, "mace": {4, 0},
	"rapier": {0, 1}, "quarterstaff": {1, 1}, "focus": {2, 1}, "oak-focus": {3, 1}, "unarmed": {4, 1},
	"chain-shirt": {0, 2}, "leather": {1, 2}, "robes": {2, 2}, "shield": {3, 2}, "lock-tools": {4, 2},
	"arrow": {0, 3}, "lute": {1, 3}, "prayer-book": {2, 3}, "workshop": {3, 3}, "medicine": {4, 3},
}

// FoundingItemReference returns a read-only illustration for a starter kit or
// background. Playable gear uses the same IDs as the founder catalog.
func FoundingItemReference(id string) (image.Image, error) {
	cell, ok := foundingItemCells[id]
	if !ok {
		return nil, fmt.Errorf("no founding illustration for %q", id)
	}
	atlas, err := foundingItems()
	if err != nil {
		return nil, err
	}
	min := cell.Mul(foundingItemSize)
	return atlas.SubImage(image.Rectangle{Min: min, Max: min.Add(image.Pt(foundingItemSize, foundingItemSize))}), nil
}
