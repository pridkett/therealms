package art

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"slices"
	"strings"
	"sync"
)

//go:embed landing/landscape.png
var landingLandscape string

//go:embed landing/wordmark.png
var landingWordmark string

var cachedLandingScene = sync.OnceValues(composeLandingScene)

// LandingScene layers the title and landscape and returns a Kitty-ready PNG.
func LandingScene() ([]byte, error) {
	scene, err := cachedLandingScene()
	return []byte(scene), err
}

// LandingLandscape opens the title landscape without lettering or controls.
func LandingLandscape() io.Reader { return strings.NewReader(landingLandscape) }

// LandingWordmark opens the transparent title layer independently of the landscape.
func LandingWordmark() io.Reader { return strings.NewReader(landingWordmark) }

func composeLandingScene() (string, error) {
	decoded, err := png.Decode(strings.NewReader(landingLandscape))
	if err != nil {
		return "", fmt.Errorf("decode title landscape: %w", err)
	}
	landscape, ok := decoded.(*image.Paletted)
	if !ok || len(landscape.Palette) > 253 {
		return "", fmt.Errorf("title landscape needs an indexed palette with room for wordmark colors")
	}
	mark, err := png.Decode(strings.NewReader(landingWordmark))
	if err != nil {
		return "", fmt.Errorf("decode title wordmark: %w", err)
	}
	palette := append(slices.Clone(landscape.Palette),
		color.RGBA{R: 0x13, G: 0x0c, B: 0x19, A: 0xff}, // Outline
		color.RGBA{R: 0xba, G: 0x87, B: 0x4e, A: 0xff}, // Rules
		color.RGBA{R: 0xf5, G: 0xd6, B: 0x93, A: 0xff}, // Lettering
	)
	frame := image.NewPaletted(landscape.Bounds(), palette)
	copy(frame.Pix, landscape.Pix)
	area := frame.Bounds().Intersect(mark.Bounds())
	patch := image.NewNRGBA(area)
	draw.Draw(patch, area, landscape, area.Min, draw.Src)
	draw.Draw(patch, area, mark, area.Min, draw.Over)
	draw.FloydSteinberg.Draw(frame, area, patch, area.Min)

	var encoded bytes.Buffer
	writer := png.Encoder{CompressionLevel: png.BestCompression}
	if err := writer.Encode(&encoded, frame); err != nil {
		return "", fmt.Errorf("encode title frame: %w", err)
	}
	return encoded.String(), nil
}
