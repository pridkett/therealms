package westgateui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/draw"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

func terminalText(value string) string {
	text, _ := encoding.ReplaceUnsupported(charmap.CodePage437.NewEncoder()).String(value)
	return text
}

// FounderPortrait composes the same authored tactical layers the expedition
// draws. Appearance and equipped weapon change the preview without changing
// the shared atlas.
func FounderPortrait(class founder.Class, ancestry founder.Ancestry, kit string, appearance founder.Appearance) ([]byte, error) {
	var art actorArt
	if err := readManifest("tiles/westgate-actors/pieces.json", &art); err != nil {
		return nil, err
	}
	atlas, err := loadAtlas("tiles/westgate-actors/pieces.png", art.atlasLayout)
	if err != nil {
		return nil, err
	}
	sprite := founderSprite(atlas, art, class, kit, appearance)
	width, height := founderSize(ancestry)
	portrait := image.NewRGBA(image.Rect(0, 0, 120, 120))
	draw.Draw(portrait, portrait.Bounds(), image.NewUniform(color.RGBA{R: 22, G: 27, B: 35, A: 255}), image.Point{}, draw.Src)
	origin := image.Pt((portrait.Bounds().Dx()-width)/2, 109-height)
	draw.NearestNeighbor.Scale(portrait, image.Rect(0, 0, width, height).Add(origin), sprite, sprite.Bounds(), draw.Over, nil)
	var output bytes.Buffer
	if err := png.Encode(&output, portrait); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func founderSprite(atlas atlas, art actorArt, class founder.Class, kit string, appearance founder.Appearance) *image.RGBA {
	frame := map[founder.Class]string{
		founder.Fighter: "fighter-sword", founder.Thief: "thief-dagger", founder.Cleric: "cleric-mace",
		founder.Wizard: "wizard-staff", founder.Ranger: "thief-bow",
	}[class]
	sprite := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	for _, layer := range art.Frames[frame].Layers {
		if kit == "axe-and-shield" && layer == "fighter.sword.held-sword" {
			drawFounderAxe(sprite)
			continue
		}
		atlas.draw(sprite, layer, image.Point{})
	}
	applyFounderPalette(sprite, appearance)
	drawFaceDetail(sprite, class, appearance.Face)
	return sprite
}

func founderSize(ancestry founder.Ancestry) (width, height int) {
	switch ancestry {
	case founder.Dwarf:
		return 102, 84
	case founder.Elf:
		return 91, 101
	case founder.Halfling:
		return 80, 77
	default:
		return 96, 96
	}
}

func drawFounderAt(dst draw.Image, at image.Point, sprite image.Image, ancestry founder.Ancestry) {
	width, height := founderSize(ancestry)
	width, height = min(tileSize, width/3), min(tileSize, height/3)
	origin := at.Add(image.Pt((tileSize-width)/2, tileSize-height))
	rect := image.Rect(0, 0, width, height).Add(origin)
	draw.NearestNeighbor.Scale(dst, rect, sprite, sprite.Bounds(), draw.Over, nil)
}

func drawFounderAxe(sprite *image.RGBA) {
	steel := color.RGBA{R: 178, G: 190, B: 195, A: 255}
	hilt := color.RGBA{R: 146, G: 95, B: 54, A: 255}
	edge := color.RGBA{R: 220, G: 229, B: 225, A: 255}
	for step := 0; step < 9; step++ {
		sprite.SetRGBA(22+step/2, 17-step, hilt)
	}
	draw.Draw(sprite, image.Rect(25, 7, 31, 10), image.NewUniform(steel), image.Point{}, draw.Src)
	draw.Draw(sprite, image.Rect(30, 6, 31, 11), image.NewUniform(edge), image.Point{}, draw.Src)
}

func applyFounderPalette(sprite *image.RGBA, appearance founder.Appearance) {
	palettes := map[string]color.RGBA{
		"river":  {R: 66, G: 136, B: 149, A: 255},
		"ember":  {R: 185, G: 76, B: 57, A: 255},
		"forest": {R: 87, G: 142, B: 76, A: 255},
		"slate":  {R: 127, G: 118, B: 167, A: 255},
	}
	cloth := map[uint32]bool{
		0x844a3f: true, 0xb46e56: true, // Fighter cape.
		0x417c78: true, 0x72a595: true, 0x70a090: true, // Thief and bow.
		0xc3ad83: true, 0xded0a3: true, 0xd9c899: true, // Cleric robe.
		0x68527e: true, 0xac86ae: true, 0x59466d: true, // Wizard robe.
	}
	accent := palettes[appearance.Palette]
	if accent.A == 0 {
		accent = palettes["river"]
	}
	for y := range tileSize {
		for x := range tileSize {
			tone := sprite.RGBAAt(x, y)
			rgb := uint32(tone.R)<<16 | uint32(tone.G)<<8 | uint32(tone.B)
			if !cloth[rgb] {
				continue
			}
			light := (int(tone.R) + int(tone.G) + int(tone.B)) / 3
			fit := func(channel uint8) uint8 { return uint8(min(255, int(channel)*(96+light)/192)) }
			sprite.SetRGBA(x, y, color.RGBA{R: fit(accent.R), G: fit(accent.G), B: fit(accent.B), A: 255})
		}
	}
}

func drawFaceDetail(sprite *image.RGBA, class founder.Class, face string) {
	x, y := 17, 10
	if class == founder.Fighter {
		x, y = 17, 9
	}
	cloth := color.RGBA{R: 51, G: 37, B: 45, A: 255}
	light := color.RGBA{R: 235, G: 177, B: 117, A: 255}
	switch face {
	case "broad":
		sprite.SetRGBA(x-1, y+1, cloth)
		sprite.SetRGBA(x, y+1, cloth)
	case "narrow":
		sprite.SetRGBA(x+1, y, light)
	case "round":
		sprite.SetRGBA(x, y+1, light)
		sprite.SetRGBA(x+1, y+1, light)
	case "scarred":
		sprite.SetRGBA(x, y-1, light)
		sprite.SetRGBA(x+1, y, cloth)
		sprite.SetRGBA(x+2, y+1, light)
	}
}
