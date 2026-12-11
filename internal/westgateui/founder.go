package westgateui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/draw"
)

// FounderPortrait returns the compact tactical portrait for older callers.
func FounderPortrait(class founder.Class, ancestry founder.Ancestry, kit string, appearance founder.Appearance) ([]byte, error) {
	return FounderSpritePortrait(founder.VisualIdentity{Class: class, Ancestry: ancestry, KitID: kit,
		WeaponID: founderKit(class, kit).Weapon.ID, Appearance: appearance})
}

func EquipmentPortrait(hero founder.Hero, weapon string, seed int64) ([]byte, error) {
	look := hero.VisualIdentity()
	look.WeaponID, look.WeaponSeed = weapon, seed
	return FounderSpritePortrait(look)
}

// FounderBattleIcon renders the transparent native figure used on the battlefield.
func FounderBattleIcon(look founder.VisualIdentity) (image.Image, error) {
	return renderBattleIcon(look), nil
}

// FounderSpritePortrait displays the battle figure on the legacy preview backdrop.
func FounderSpritePortrait(look founder.VisualIdentity) ([]byte, error) {
	sprite := renderBattleIcon(look)
	portrait := image.NewRGBA(image.Rect(0, 0, 120, 120))
	draw.Draw(portrait, portrait.Bounds(), image.NewUniform(color.RGBA{R: 22, G: 27, B: 35, A: 255}), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(portrait, portrait.Bounds(), sprite, sprite.Bounds(), draw.Over, nil)
	return encodeFounderPortrait(portrait)
}

func encodeFounderPortrait(portrait image.Image) ([]byte, error) {
	var output bytes.Buffer
	if err := png.Encode(&output, portrait); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func founderKit(class founder.Class, id string) founder.Kit {
	for _, kit := range founder.Kits(class) {
		if kit.ID == id {
			return kit
		}
	}
	return founder.Kit{}
}

func legacyFounderFrame(class founder.Class, weapon string) string {
	frame := map[founder.Class]string{
		founder.Fighter: "fighter-sword", founder.Thief: "thief-dagger", founder.Cleric: "cleric-mace",
		founder.Wizard: "wizard-staff", founder.Ranger: "thief-bow",
		founder.Bard: "thief-dagger", founder.Monk: "cleric-mace", founder.Druid: "wizard-staff",
	}[class]
	weaponFrame := map[string]string{
		"sword": "fighter-sword", "axe": "fighter-sword", "dagger": "thief-dagger",
		"mace": "cleric-mace", "spark": "wizard-staff", "shortbow": "thief-bow",
	}[weapon]
	if weaponFrame != "" {
		return weaponFrame
	}
	return frame
}

func hasPinnedFounderArt(atlas atlas, art actorArt, look founder.VisualIdentity) bool {
	kit := founderKit(look.Class, look.KitID)
	// An authored legacy sprite cannot compose armor or a shield that did
	// not belong to its kit. The layered figure renders those overrides.
	if look.ArmorID != "" && look.ArmorID != kit.Armor.ID || look.Shield != nil && *look.Shield != kit.Shield {
		return false
	}
	for _, layer := range art.Frames[legacyFounderFrame(look.Class, look.WeaponID)].Layers {
		if atlas.overrides[layer] != nil {
			return true
		}
	}
	return kit.Shield && atlas.overrides["fighter.shield"] != nil
}

func founderIdentitySprite(atlas atlas, art actorArt, look founder.VisualIdentity) *image.RGBA {
	if !hasPinnedFounderArt(atlas, art, look) {
		return renderBattleIcon(look)
	}
	// Pinned 32-pixel packs keep their authored body and equipment. The
	// independently painted face follows the same saved identity.
	sprite := founderSprite(atlas, art, look.Class, look.KitID, look.WeaponID, look.Appearance, look.WeaponSeed)
	fig := newBattleFigure(look)
	fig.sx, fig.sy = 1, 1
	fig.head()
	bounds := image.Rect(8, 0, 23, 15)
	draw.Draw(sprite, bounds, image.Transparent, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(sprite, bounds, fig.canvas, image.Rect(33, 3, 94, 64), draw.Over, nil)
	return sprite
}

func founderSprite(atlas atlas, art actorArt, class founder.Class, kit, weapon string, appearance founder.Appearance, seed ...int64) *image.RGBA {
	frame := legacyFounderFrame(class, weapon)
	sprite := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	for _, layer := range art.Frames[frame].Layers {
		if strings.Contains(layer, ".held-") {
			if _, recovered := founder.RecoveredEquipment(weapon); recovered || !legacyAtlasWeapon(weapon) {
				continue
			}
			if weapon == "axe" {
				drawFounderAxe(sprite)
				continue
			}
		}
		if artpack.IsDyeLayer(layer) {
			body := image.NewRGBA(sprite.Bounds())
			atlas.draw(body, layer, image.Point{})
			dyes := atlas.dyes[layer]
			if len(dyes) == 0 {
				dyes = builtinCloth
			}
			applyFounderPalette(body, appearance, dyes)
			draw.Draw(sprite, sprite.Bounds(), body, image.Point{}, draw.Over)
			continue
		}
		atlas.draw(sprite, layer, image.Point{})
	}
	drawStartingWeapon(sprite, weapon)
	var equipmentSeed int64
	if len(seed) > 0 {
		equipmentSeed = seed[0]
	}
	drawRecoveredWeapon(sprite, image.Point{}, weapon, equipmentSeed)
	if founderKit(class, kit).Shield && weapon != founder.LamplightersBow {
		atlas.draw(sprite, "fighter.shield", image.Point{})
	}
	drawFaceDetail(sprite, class, appearance.Face)
	return sprite
}

func legacyAtlasWeapon(weapon string) bool {
	switch weapon {
	case "sword", "axe", "dagger", "mace", "spark", "shortbow":
		return true
	default:
		return false
	}
}

func drawStartingWeapon(sprite *image.RGBA, weapon string) {
	steel := color.RGBA{R: 214, G: 224, B: 222, A: 255}
	wood := color.RGBA{R: 146, G: 95, B: 54, A: 255}
	linen := color.RGBA{R: 228, G: 184, B: 121, A: 255}
	switch weapon {
	case "rapier":
		for rise := range 11 {
			sprite.SetRGBA(23+rise/2, 18-rise, steel)
		}
		for x := 21; x <= 24; x++ {
			sprite.SetRGBA(x, 19, linen)
		}
		sprite.SetRGBA(22, 20, wood)
	case "unarmed":
		sprite.SetRGBA(12, 19, linen)
		sprite.SetRGBA(13, 19, linen)
		sprite.SetRGBA(22, 17, linen)
		sprite.SetRGBA(23, 17, linen)
	case "quarterstaff", string(founder.Thorn):
		for y := 7; y <= 26; y++ {
			sprite.SetRGBA(24+(20-y)/9, y, wood)
		}
		if weapon == string(founder.Thorn) {
			fern := color.RGBA{R: 130, G: 169, B: 81, A: 255}
			sprite.SetRGBA(24, 6, fern)
			sprite.SetRGBA(26, 6, fern)
			sprite.SetRGBA(26, 5, fern)
		}
	}
}

func founderSize(ancestry founder.Ancestry) (width, height int) {
	switch ancestry {
	case founder.Dwarf:
		return 102, 84
	case founder.Elf:
		return 91, 101
	case founder.Halfling:
		return 80, 77
	case founder.Tiefling:
		return 87, 103
	case founder.Gnome:
		return 70, 70
	case founder.HalfElf:
		return 94, 99
	case founder.HalfOrc:
		return 108, 90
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

var builtinCloth = map[uint32]bool{
	0x844a3f: true, 0xb46e56: true, // Fighter cape.
	0x417c78: true, 0x72a595: true, 0x70a090: true, // Thief and bow.
	0xc3ad83: true, 0xded0a3: true, 0xd9c899: true, // Cleric robe.
	0x68527e: true, 0xac86ae: true, 0x59466d: true, // Wizard robe.
}

func founderAccent(palette string) color.RGBA {
	palettes := map[string]color.RGBA{
		"river":  {R: 66, G: 136, B: 149, A: 255},
		"ember":  {R: 185, G: 76, B: 57, A: 255},
		"forest": {R: 87, G: 142, B: 76, A: 255},
		"slate":  {R: 127, G: 118, B: 167, A: 255},
	}
	accent := palettes[palette]
	var r, g, b uint8
	if n, _ := fmt.Sscanf(palette, "#%02x%02x%02x", &r, &g, &b); n == 3 {
		// People in packs may wear any colour; founders keep to the four.
		accent = color.RGBA{R: r, G: g, B: b, A: 255}
	}
	if accent.A == 0 {
		accent = palettes["river"]
	}
	return accent
}

func applyFounderPalette(sprite *image.RGBA, appearance founder.Appearance, cloth map[uint32]bool) {
	accent := founderAccent(appearance.Palette)
	for y := range tileSize {
		for x := range tileSize {
			tone := color.NRGBAModel.Convert(sprite.RGBAAt(x, y)).(color.NRGBA)
			rgb := uint32(tone.R)<<16 | uint32(tone.G)<<8 | uint32(tone.B)
			if !cloth[rgb] {
				continue
			}
			light := (int(tone.R) + int(tone.G) + int(tone.B)) / 3
			fit := func(channel uint8) uint8 { return uint8(min(255, int(channel)*(96+light)/192)) }
			sprite.Set(x, y, color.NRGBA{R: fit(accent.R), G: fit(accent.G), B: fit(accent.B), A: tone.A})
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

// Draw the same recovered weapon on its encounter bearer and its eventual owner.
func drawRecoveredWeapon(dst draw.Image, at image.Point, weapon string, seed int64) {
	wood := color.RGBA{R: 146, G: 95, B: 54, A: 255}
	metal := color.RGBA{R: 206, G: 224, B: 226, A: 255}
	binding := color.RGBA{R: 239, G: 175, B: 70, A: 255}
	if seed&1 != 0 {
		binding = color.RGBA{R: 156, G: 195, B: 222, A: 255}
	}
	switch weapon {
	case founder.MillwrightHook:
		for row := 9; row < 25; row++ {
			dst.Set(at.X+26-(row-9)/3, at.Y+row, wood)
		}
		for _, p := range []image.Point{{25, 9}, {26, 8}, {26, 7}, {27, 6}, {28, 6}, {29, 6}, {30, 7}, {30, 8}, {29, 9}} {
			dst.Set(at.X+p.X, at.Y+p.Y, metal)
		}
		dst.Set(at.X+24, at.Y+15, binding)
		dst.Set(at.X+24, at.Y+16, binding)
	case founder.LamplightersBow:
		for row := 7; row <= 25; row++ {
			limb := 26 + min(row-7, 25-row)/2
			dst.Set(at.X+limb, at.Y+row, wood)
			dst.Set(at.X+26, at.Y+row, metal)
		}
		for _, row := range []int{7, 15, 16, 17, 25} {
			limb := 26 + min(row-7, 25-row)/2
			dst.Set(at.X+limb, at.Y+row, binding)
		}
	case founder.ReedSling:
		for _, p := range []image.Point{{23, 18}, {24, 16}, {25, 14}, {26, 12}, {27, 10}, {28, 9}} {
			dst.Set(at.X+p.X, at.Y+p.Y, wood)
		}
		draw.Draw(dst, image.Rect(27, 7, 31, 10).Add(at), image.NewUniform(binding), image.Point{}, draw.Over)
	}
}
