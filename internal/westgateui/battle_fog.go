package westgateui

import (
	"image"
	"image/color"
	"image/png"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
)

var loadBattleFog = sync.OnceValues(func() (*image.Gray, error) {
	file, err := art.RegionalAssets.Open("tiles/regional-terrain/painted-terrain.png")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sheet, err := png.Decode(file)
	if err != nil {
		return nil, err
	}
	// The overland atlas's cloud swatch, in a neutral gray suited to play.
	swatch := image.NewGray(image.Rect(0, 0, 128, 112))
	for y := 0; y < swatch.Bounds().Dy(); y++ {
		for x := 0; x < swatch.Bounds().Dx(); x++ {
			p := image.Pt(x, y)
			shade := color.GrayModel.Convert(sheet.At(p.X, 3*112+p.Y)).(color.Gray).Y
			swatch.SetGray(p.X, p.Y, color.Gray{Y: 21 + uint8(int(shade)*5/12)})
		}
	}
	return swatch, nil
})

func (a artwork) fogAt(square image.Point, x, y int) color.RGBA {
	shade := uint8(43)
	if a.fog != nil {
		reflect := func(at, width int) int {
			at %= width * 2
			return min(at, width*2-1-at)
		}
		px := reflect(((square.X-1)*tileSize+x)*2/3, a.fog.Bounds().Dx())
		py := reflect(((square.Y-1)*tileSize+y)*2/3, a.fog.Bounds().Dy())
		shade = a.fog.GrayAt(px, py).Y
	}
	return color.RGBA{R: shade, G: shade, B: shade, A: 255}
}

func (a artwork) paintBattleFog(dst *image.RGBA, at image.Point, square expedition.Point) {
	a.paintBattleFogAt(dst, at, square, tileSize)
}

// paintBattleFogAt paints unseen ground on a square of res pixels.
func (a artwork) paintBattleFogAt(dst *image.RGBA, at image.Point, square expedition.Point, res int) {
	p := image.Pt(square.X, square.Y)
	for y := 0; y < res; y++ {
		for x := 0; x < res; x++ {
			dst.SetRGBA(at.X+x, at.Y+y, a.fogAt(p, x*tileSize/res, y*tileSize/res))
		}
	}
}
