package westgateui

import (
	"image"
	"image/color"
	"math"

	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/vector"
)

const battleIconSize = 128

var (
	iconInk     = iconColor(0x252030)
	iconLeather = iconColor(0x663c39)
	iconBoot    = iconColor(0x544555)
	iconSole    = iconColor(0x887083)
	iconMetal   = iconColor(0x8197a5)
	iconSilver  = iconColor(0xe2e9e6)
	iconCopper  = iconColor(0xe5a459)
	iconWood    = iconColor(0xa86742)
)

func iconColor(rgb uint32) color.RGBA {
	return color.RGBA{R: byte(rgb >> 16), G: byte(rgb >> 8), B: byte(rgb), A: 255}
}

func iconMix(a, b color.RGBA, toward int) color.RGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*(100-toward) + int(b)*toward) / 100) }
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

type battleBrush struct {
	canvas *image.RGBA
	raster vector.Rasterizer
	sx, sy float32
}

func (b *battleBrush) path(fill color.RGBA, shape func()) {
	b.raster.Reset(battleIconSize, battleIconSize)
	shape()
	b.raster.ClosePath()
	b.raster.Draw(b.canvas, b.canvas.Bounds(), image.NewUniform(fill), image.Point{})
}

func (b *battleBrush) move(x, y float32) {
	b.raster.MoveTo(64+(x-64)*b.sx, 119+(y-119)*b.sy)
}

func (b *battleBrush) to(x, y float32) {
	b.raster.LineTo(64+(x-64)*b.sx, 119+(y-119)*b.sy)
}

func (b *battleBrush) curve(x1, y1, x2, y2 float32) {
	b.raster.QuadTo(64+(x1-64)*b.sx, 119+(y1-119)*b.sy,
		64+(x2-64)*b.sx, 119+(y2-119)*b.sy)
}

func (b *battleBrush) polygon(fill color.RGBA, points ...float32) {
	b.path(fill, func() {
		b.move(points[0], points[1])
		for i := 2; i < len(points); i += 2 {
			b.to(points[i], points[i+1])
		}
	})
}

func (b *battleBrush) oval(fill color.RGBA, x, y, rx, ry float32) {
	b.path(fill, func() {
		b.move(x-rx, y)
		b.curve(x-rx, y-ry, x, y-ry)
		b.curve(x+rx, y-ry, x+rx, y)
		b.curve(x+rx, y+ry, x, y+ry)
		b.curve(x-rx, y+ry, x-rx, y)
	})
}

func (b *battleBrush) stroke(fill color.RGBA, x1, y1, x2, y2, width float32) {
	length := float32(math.Hypot(float64(x2-x1), float64(y2-y1)))
	nx, ny := (y2-y1)*width/(2*length), (x1-x2)*width/(2*length)
	b.polygon(fill, x1+nx, y1+ny, x2+nx, y2+ny, x2-nx, y2-ny, x1-nx, y1-ny)
}

type battleFigure struct {
	battleBrush
	look                                                              founder.VisualIdentity
	kit                                                               founder.Kit
	light, shade, cloth, clothDark, clothLight, hair, hairLight, skin color.RGBA
}

// renderBattleIcon paints an independent tactical figure. All measurements are
// registered to the same sole line and weapon grips before ancestry scaling.
func newBattleFigure(look founder.VisualIdentity) battleFigure {
	f := battleFigure{look: look, kit: founderKit(look.Class, look.KitID)}
	if look.ArmorID != "" {
		f.kit.Armor.ID = look.ArmorID
	}
	if look.Shield != nil {
		f.kit.Shield = *look.Shield
	}
	if look.WeaponID == "" {
		f.look.WeaponID = f.kit.Weapon.ID
	}
	f.canvas = image.NewRGBA(image.Rect(0, 0, battleIconSize, battleIconSize))
	f.sx, f.sy = battleProportions(look.Ancestry)
	f.cloth = founderAccent(look.Appearance.Palette)
	f.clothDark = iconMix(f.cloth, iconInk, 46)
	f.clothLight = iconMix(f.cloth, iconColor(0xffe9b2), 46)
	f.skin = battleSkin(look.Ancestry)
	f.shade = iconMix(f.skin, iconColor(0x622b48), 44)
	f.light = iconMix(f.skin, iconColor(0xffe6a4), 45)
	f.hair = battleHair(look)
	f.hairLight = iconMix(f.hair, iconColor(0xffdd8d), 36)
	return f
}

func renderBattleIcon(look founder.VisualIdentity) *image.RGBA {
	f := newBattleFigure(look)
	f.cloak()
	f.legs()
	f.garment()
	f.armor()
	leftX, leftY, rightX, rightY := f.arms()
	f.head()
	f.weapon(rightX, rightY)
	f.hand(leftX, leftY)
	f.hand(rightX, rightY)
	if f.kit.Shield && !battleBow(f.look.WeaponID) {
		f.shield(leftX, leftY)
	}
	return f.canvas
}

func battleProportions(ancestry founder.Ancestry) (float32, float32) {
	switch ancestry {
	case founder.Elf:
		return .91, 1.04
	case founder.Dwarf:
		return 1.08, .88
	case founder.Halfling:
		return .90, .79
	case founder.Tiefling:
		return .96, 1
	case founder.Gnome:
		return .84, .74
	case founder.HalfElf:
		return .97, 1
	case founder.HalfOrc:
		return 1.10, 1.01
	default:
		return 1, 1
	}
}

func battleSkin(ancestry founder.Ancestry) color.RGBA {
	switch ancestry {
	case founder.Tiefling:
		return iconColor(0xc47673)
	case founder.HalfOrc:
		return iconColor(0x9daa75)
	case founder.Elf, founder.Gnome:
		return iconColor(0xe0aa87)
	case founder.Dwarf:
		return iconColor(0xc68d6a)
	default:
		return iconColor(0xd49576)
	}
}

func battleHair(look founder.VisualIdentity) color.RGBA {
	switch look.Appearance.EffectiveHairColor() {
	case "black":
		return iconColor(0x353041)
	case "brown":
		return iconColor(0x754331)
	case "blond":
		return iconColor(0xcc9852)
	case "red":
		return iconColor(0xa54932)
	case "gray":
		return iconColor(0xa5a0a9)
	case "blue":
		return iconColor(0x3c71a7)
	case "green":
		return iconColor(0x548446)
	case "violet":
		return iconColor(0x8657a9)
	}
	switch look.Ancestry {
	case founder.Elf:
		return iconColor(0x99724c)
	case founder.HalfElf:
		return iconColor(0x655248)
	case founder.HalfOrc:
		return iconColor(0x353540)
	case founder.Dwarf, founder.Gnome:
		return iconColor(0x8d513b)
	case founder.Tiefling:
		return iconColor(0x593853)
	default:
		return iconColor(0x4f323a)
	}
}

func (f *battleFigure) cloak() {
	switch f.look.Class {
	case founder.Fighter, founder.Cleric, founder.Thief, founder.Ranger, founder.Wizard, founder.Bard, founder.Druid:
		f.path(iconInk, func() {
			f.move(46, 48)
			f.curve(31, 60, 34, 89)
			f.to(26, 111)
			f.curve(43, 118, 52, 106)
			f.to(74, 104)
			f.curve(94, 113, 101, 98)
			f.to(90, 62)
			f.to(73, 47)
		})
		f.path(f.clothDark, func() {
			f.move(47, 52)
			f.curve(37, 63, 38, 90)
			f.to(31, 108)
			f.curve(46, 112, 54, 102)
			f.to(76, 100)
			f.curve(89, 107, 97, 97)
			f.to(87, 65)
			f.to(73, 52)
		})
		f.polygon(f.cloth, 44, 71, 45, 96, 37, 109, 33, 108, 39, 89)
		if f.kit.Armor.ID == "chain-shirt" {
			f.path(f.cloth, func() {
				f.move(82, 63)
				f.curve(88, 77, 91, 91)
				f.to(96, 97)
				f.curve(94, 104, 87, 103)
				f.to(79, 93)
				f.to(72, 73)
			})
			f.stroke(f.clothLight, 88, 91, 93, 98, 3)
		}
	}
	if battleBow(f.look.WeaponID) {
		f.stroke(iconInk, 37, 47, 67, 83, 14)
		f.stroke(iconLeather, 37, 47, 67, 83, 8)
		for i := float32(0); i < 3; i++ {
			x := 31 + i*6
			f.stroke(iconCopper, x, 36+i*2, x+13, 56+i*2, 2)
			f.polygon(f.clothLight, x-3, 36+i*2, x, 34+i*2, x+6, 39+i*2, x+5, 43+i*2)
		}
	}
}

func (f *battleFigure) legs() {
	f.polygon(iconInk, 45, 82, 78, 82, 87, 105, 91, 110, 90, 117, 70, 119, 65, 114, 64, 103, 58, 99, 55, 111, 55, 117, 37, 119, 31, 115, 33, 110, 40, 105)
	f.polygon(iconBoot, 47, 83, 58, 91, 55, 100, 51, 112, 36, 114, 37, 111, 44, 108)
	f.polygon(iconSole, 39, 112, 51, 110, 51, 114, 36, 116)
	f.polygon(iconBoot, 59, 89, 75, 85, 83, 107, 87, 112, 86, 115, 72, 116, 69, 111, 68, 100)
	f.polygon(iconSole, 73, 108, 83, 107, 88, 112, 86, 114, 73, 115)
	f.stroke(iconLeather, 45, 105, 52, 103, 4)
	f.stroke(iconLeather, 71, 104, 80, 102, 4)
}

func (f *battleFigure) garment() {
	f.path(iconInk, func() {
		f.move(45, 49)
		f.curve(59, 45, 74, 48)
		f.curve(87, 49, 87, 59)
		f.to(80, 79)
		f.to(87, 94)
		f.curve(69, 103, 63, 93)
		f.curve(55, 100, 40, 94)
		f.to(44, 76)
		f.to(38, 63)
	})
	f.path(f.cloth, func() {
		f.move(45, 53)
		f.curve(61, 48, 74, 51)
		f.curve(82, 51, 84, 58)
		f.to(76, 80)
		f.to(82, 92)
		f.curve(68, 98, 63, 89)
		f.curve(54, 96, 44, 91)
		f.to(48, 76)
		f.to(42, 62)
	})
	f.polygon(f.clothDark, 66, 62, 81, 56, 76, 80, 82, 92, 72, 95, 65, 90, 69, 80)
	f.stroke(f.clothLight, 47, 89, 53, 91, 3)
	f.stroke(f.clothLight, 70, 92, 78, 91, 3)
	f.polygon(iconInk, 44, 76, 77, 73, 80, 82, 45, 87)
	f.polygon(iconLeather, 47, 77, 76, 75, 78, 80, 47, 84)
	f.polygon(iconCopper, 58, 77, 66, 77, 67, 82, 59, 84)
}

func (f *battleFigure) armor() {
	switch f.kit.Armor.ID {
	case "chain-shirt":
		f.polygon(iconInk, 46, 52, 76, 48, 82, 55, 77, 70, 65, 76, 49, 71)
		f.polygon(iconMetal, 49, 54, 75, 51, 79, 56, 75, 68, 64, 73, 51, 68)
		f.polygon(iconSilver, 49, 54, 68, 52, 64, 57, 51, 59)
		for i := float32(0); i < 3; i++ {
			f.stroke(iconMix(iconMetal, iconInk, 35), 53, 62+i*3, 72, 60+i*3, 1.8)
		}
		f.polygon(f.cloth, 47, 53, 55, 52, 70, 71, 62, 74)
		f.stroke(f.clothLight, 49, 53, 58, 63, 3)
		f.oval(f.clothLight, 51, 56, 2.1, 2.1)
	case "leather":
		f.stroke(iconInk, 51, 52, 73, 75, 8)
		f.stroke(iconLeather, 51, 52, 73, 75, 5)
		f.oval(iconCopper, 62, 64, 2.9, 3.4)
	default:
		f.polygon(f.clothLight, 46, 53, 51, 53, 60, 63, 74, 52, 77, 53, 64, 69, 62, 77, 57, 77, 58, 69)
	}
	switch f.look.Class {
	case founder.Cleric:
		f.stroke(iconCopper, 65, 56, 63, 66, 2)
		f.oval(iconCopper, 63, 66, 4, 4)
	case founder.Bard:
		f.oval(iconInk, 57, 68, 5, 5)
		f.oval(iconCopper, 57, 68, 3, 3)
	case founder.Monk:
		f.polygon(f.clothLight, 46, 80, 77, 74, 77, 80, 47, 86)
	case founder.Druid:
		f.polygon(iconCopper, 63, 62, 55, 60, 51, 54, 60, 55, 64, 61, 70, 54, 76, 55, 71, 61)
	}
}

func battleBow(weapon string) bool {
	return weapon == "shortbow" || weapon == founder.LamplightersBow
}

// hands is where the figure's hands close, before ancestry proportions.
func (f *battleFigure) hands() (leftX, leftY, rightX, rightY float32) {
	leftX, leftY, rightX, rightY = 35, 78, 94, 72
	if battleBow(f.look.WeaponID) {
		leftX, leftY, rightX, rightY = 77, 71, 100, 69
	} else if f.look.WeaponID == "unarmed" {
		leftX, leftY, rightX, rightY = 34, 65, 93, 64
	} else if f.kit.Shield {
		leftX, leftY = 37, 75
	}
	return leftX, leftY, rightX, rightY
}

func (f *battleFigure) arms() (leftX, leftY, rightX, rightY float32) {
	leftX, leftY, rightX, rightY = f.hands()
	f.stroke(iconInk, 80, 58, 87, 70, 15)
	f.stroke(iconInk, 86, 70, rightX, rightY, 12)
	f.stroke(f.clothDark, 80, 59, 87, 69, 10)
	f.stroke(f.cloth, 87, 69, rightX, rightY, 8)
	leftElbowX, leftElbowY := float32(37), float32(72)
	if battleBow(f.look.WeaponID) {
		leftElbowX, leftElbowY = 49, 71
	}
	f.stroke(iconInk, 45, 57, leftElbowX, leftElbowY, 15)
	f.stroke(iconInk, leftElbowX, leftElbowY, leftX, leftY, 12)
	f.stroke(f.cloth, 45, 58, leftElbowX, leftElbowY, 10)
	f.stroke(f.clothLight, leftElbowX, leftElbowY, leftX, leftY, 7)
	if f.kit.Armor.ID == "chain-shirt" {
		f.oval(iconInk, 44, 57, 9, 9)
		f.oval(iconMetal, 44, 56, 7, 7)
		f.oval(iconSilver, 43, 54, 4, 3)
		f.oval(iconInk, 81, 56, 8, 8)
		f.oval(iconMetal, 81, 56, 6, 6)
	}
	return
}

func (f *battleFigure) hand(x, y float32) {
	f.oval(iconInk, x, y, 7, 6)
	f.oval(f.skin, x, y-0.5, 4.7, 3.9)
	f.oval(f.light, x-1.5, y-1.8, 2.7, 1.8)
	if f.look.Class == founder.Monk {
		f.stroke(iconSilver, x-4, y-1, x+4, y+1, 3)
	}
}

func (f *battleFigure) head() {
	gender := f.look.Gender.Effective()
	if gender == founder.Female {
		f.path(iconInk, func() {
			f.move(46, 26)
			f.curve(37, 37, 42, 54)
			f.curve(47, 65, 58, 54)
			f.to(56, 28)
		})
		f.path(f.hair, func() {
			f.move(46, 31)
			f.curve(41, 42, 46, 53)
			f.curve(49, 59, 54, 54)
			f.to(53, 31)
		})
	}
	if f.look.Class == founder.Thief || f.look.Class == founder.Wizard {
		f.path(iconInk, func() {
			f.move(41, 49)
			f.curve(32, 27, 47, 15)
			f.to(62, 11)
			f.to(74, 16)
			f.curve(91, 19, 85, 48)
			f.to(78, 55)
			f.to(58, 57)
		})
		f.path(f.clothDark, func() {
			f.move(42, 45)
			f.curve(39, 25, 50, 18)
			f.to(62, 15)
			f.to(76, 20)
			f.curve(87, 23, 82, 46)
			f.to(75, 51)
			f.to(57, 53)
		})
	}
	f.ears()
	if f.look.Ancestry == founder.Tiefling {
		f.horns()
	}
	// The head turns slightly toward the weapon hand. Altering the jaw
	// preserves the eye line and ears, so the same cap and hair still fit.
	jaw, cheek := float32(17), float32(24)
	switch f.look.Appearance.FaceShape() {
	case "narrow":
		jaw, cheek = 11, 19
	case "round":
		jaw, cheek = 18, 27
	}
	f.path(iconInk, func() {
		f.move(47, 31)
		f.curve(45, 20, 61, 17)
		f.curve(80, 14, 85, 27)
		f.curve(63+cheek, 38, 80, 47)
		f.curve(72, 56, 64, 56)
		f.curve(63-jaw, 55, 47, 44)
	})
	f.path(f.skin, func() {
		f.move(49, 31)
		f.curve(48, 22, 61, 20)
		f.curve(78, 17, 82, 28)
		f.curve(61+cheek, 38, 78, 46)
		f.curve(71, 53, 64, 53)
		f.curve(64-jaw, 52, 50, 43)
	})
	f.path(f.shade, func() {
		f.move(49, 36)
		f.curve(56, 49, 70, 47)
		f.curve(77, 46, 81, 41)
		f.curve(77, 53, 64, 53)
		f.curve(54, 52, 50, 44)
	})
	f.oval(f.light, 69, 40, 5.2, 3.5)
	f.stroke(iconInk, 55, 32, 62, 32, 2.5)
	f.stroke(iconInk, 72, 30, 79, 31, 2.4)
	f.oval(iconInk, 60, 36, 2.2, 2.4)
	f.oval(iconInk, 76, 35, 2.1, 2.4)
	f.oval(iconSilver, 76.5, 34.3, .8, .8)
	f.stroke(f.shade, 69, 35, 72, 39, 2.3)
	f.stroke(iconInk, 66, 45, 72, 44, 1.8)
	if f.look.Ancestry == founder.HalfOrc {
		f.polygon(iconInk, 58, 47, 60, 39, 65, 46, 75, 45, 80, 40, 79, 48)
		f.polygon(iconSilver, 60, 45, 60, 42, 63, 46, 60, 47)
		f.polygon(iconSilver, 75, 46, 79, 42, 77, 47)
	}
	f.facialHair()
	if f.look.Appearance.HasScar() {
		f.stroke(iconColor(0x813c56), 78, 31, 74, 44, 2.9)
		f.stroke(iconColor(0xf3b393), 78, 33, 75, 43, 1.1)
	}
	f.hairline()
}

func (f *battleFigure) ears() {
	switch f.look.Ancestry {
	case founder.Elf, founder.HalfElf, founder.Tiefling:
		tip := float32(37)
		if f.look.Ancestry == founder.HalfElf {
			tip = 42
		}
		f.polygon(iconInk, 53, 33, tip, 24, tip+5, 37, 53, 44)
		f.polygon(f.skin, 52, 35, tip+3, 28, tip+8, 38, 52, 41)
		f.polygon(f.shade, 51, 35, tip+5, 32, tip+8, 38, 51, 39)
		f.polygon(iconInk, 80, 32, 92, 23, 91, 34, 84, 41)
		f.polygon(f.skin, 82, 33, 89, 27, 88, 34, 83, 38)
	case founder.Gnome, founder.Halfling:
		f.oval(iconInk, 47, 37, 8, 7)
		f.oval(f.skin, 47, 37, 5, 5)
		f.oval(f.shade, 47, 38, 2.5, 3)
	default:
		f.oval(iconInk, 49, 37, 6, 6)
		f.oval(f.skin, 49, 37, 4, 4)
	}
}

func (f *battleFigure) horns() {
	f.path(iconInk, func() {
		f.move(48, 25)
		f.curve(33, 20, 41, 4)
		f.curve(43, 14, 53, 12)
		f.to(57, 23)
	})
	f.path(iconCopper, func() {
		f.move(48, 22)
		f.curve(38, 19, 41, 10)
		f.curve(44, 16, 51, 15)
		f.to(54, 21)
	})
	f.path(iconInk, func() {
		f.move(73, 23)
		f.curve(76, 16, 83, 8)
		f.curve(90, 18, 84, 28)
		f.to(76, 28)
	})
	f.path(iconCopper, func() {
		f.move(76, 23)
		f.curve(80, 17, 83, 13)
		f.curve(87, 19, 82, 25)
		f.to(77, 25)
	})
}

func (f *battleFigure) hairline() {
	f.path(iconInk, func() {
		f.move(45, 34)
		f.curve(42, 21, 52, 17)
		f.curve(58, 10, 73, 14)
		f.curve(79, 14, 84, 20)
		f.to(86, 30)
		f.to(76, 26)
		f.to(66, 30)
		f.to(60, 27)
		f.to(52, 35)
		f.to(49, 42)
	})
	f.path(f.hair, func() {
		f.move(47, 34)
		f.curve(45, 23, 54, 19)
		f.curve(60, 13, 72, 16)
		f.curve(78, 16, 83, 23)
		f.to(83, 27)
		f.to(76, 23)
		f.to(66, 27)
		f.to(60, 24)
		f.to(51, 33)
		f.to(49, 37)
	})
	f.path(f.hairLight, func() {
		f.move(49, 28)
		f.curve(54, 18, 65, 17)
		f.to(73, 18)
		f.curve(59, 18, 49, 28)
	})
	if f.look.Class == founder.Ranger || f.look.Class == founder.Druid {
		f.polygon(iconInk, 47, 33, 40, 16, 44, 13, 50, 19, 53, 30)
		f.polygon(f.clothLight, 47, 29, 42, 17, 44, 16, 49, 21, 50, 29)
	}
	if f.look.Class == founder.Wizard || f.look.Class == founder.Monk {
		f.stroke(f.clothLight, 48, 28, 78, 23, 4)
		f.oval(iconCopper, 66, 24, 3.2, 3.2)
	}
}

func (f *battleFigure) facialHair() {
	switch f.look.Appearance.EffectiveFacialHair() {
	case "clean":
		return
	case "moustache":
		f.path(iconInk, func() {
			f.move(57, 47)
			f.curve(60, 41, 67, 41)
			f.curve(73, 41, 77, 46)
			f.curve(72, 48, 67, 45)
			f.curve(63, 48, 57, 47)
		})
		f.stroke(f.hair, 61, 45, 66, 43, 1.6)
		f.stroke(f.hair, 68, 43, 74, 45, 1.6)
		return
	case "natural":
		if f.look.Gender.Effective() != founder.Male || f.look.Ancestry != founder.Dwarf {
			return
		}
	}
	f.path(iconInk, func() {
		f.move(51, 42)
		f.curve(57, 43, 64, 47)
		f.curve(73, 46, 80, 41)
		f.to(79, 53)
		f.to(68, 65)
		f.to(60, 58)
		f.to(53, 55)
	})
	f.path(f.hair, func() {
		f.move(54, 45)
		f.curve(58, 46, 64, 50)
		f.curve(72, 49, 77, 45)
		f.to(76, 52)
		f.to(67, 60)
		f.to(56, 53)
	})
	f.stroke(f.hairLight, 58, 49, 64, 54, 2.2)
}

func (f *battleFigure) weapon(x, y float32) {
	switch f.look.WeaponID {
	case "", "unarmed":
		return
	case "shortbow", founder.LamplightersBow:
		f.bow(x, y)
	case "sword", "rapier", "dagger":
		f.blade(x, y)
	case "axe", "mace":
		f.haft(x, y, x+6, y-25, y+11)
		if f.look.WeaponID == "axe" {
			f.path(iconInk, func() {
				f.move(x+2, y-31)
				f.to(x+11, y-31)
				f.curve(x+20, y-27, x+20, y-31)
				f.curve(x+23, y-21, x+17, y-15)
				f.to(x+8, y-19)
				f.to(x+1, y-24)
			})
			f.path(iconMetal, func() {
				f.move(x+4, y-28)
				f.to(x+11, y-28)
				f.to(x+17, y-26)
				f.to(x+19, y-27)
				f.curve(x+19, y-21, x+16, y-18)
				f.to(x+9, y-22)
				f.to(x+4, y-25)
			})
			f.stroke(iconSilver, x+18, y-26, x+16, y-19, 2.5)
		} else {
			f.polygon(iconInk, x-1, y-27, x+3, y-32, x+13, y-33, x+18, y-24, x+12, y-17, x+3, y-18)
			f.polygon(iconMetal, x+2, y-27, x+5, y-30, x+12, y-30, x+15, y-24, x+11, y-20, x+5, y-20)
			f.polygon(iconSilver, x+3, y-25, x+7, y-29, x+11, y-29, x+7, y-24)
		}
	case "spark", "thorn", "quarterstaff":
		topX, topY := x+7, y-35
		f.haft(x, y, topX, topY, y+34)
		if f.look.WeaponID == "spark" {
			f.polygon(iconInk, topX, topY-13, topX+8, topY-6, topX+6, topY+4, topX-5, topY+4, topX-8, topY-5)
			f.polygon(iconColor(0x7cded5), topX, topY-10, topX+5, topY-5, topX+4, topY+1, topX-4, topY+1, topX-5, topY-5)
			f.polygon(iconSilver, topX, topY-8, topX+2, topY-4, topX-2, topY-2, topX-4, topY-4)
		} else if f.look.WeaponID == "thorn" {
			f.polygon(iconInk, topX-2, topY+6, topX-11, topY-7, topX-10, topY-13, topX-3, topY-9, topX+2, topY-16, topX+10, topY-16, topX+11, topY-9, topX+4, topY)
			f.polygon(iconColor(0xa5bd69), topX-1, topY+1, topX-8, topY-8, topX-8, topY-10, topX-3, topY-7, topX+3, topY-13, topX+8, topY-13, topX+7, topY-9)
		}
	case founder.MillwrightHook:
		f.haft(x, y, x+9, y-27, y+16)
		f.path(iconInk, func() {
			f.move(x+4, y-28)
			f.curve(x+10, y-43, x+21, y-31)
			f.curve(x+27, y-19, x+16, y-18)
			f.curve(x+22, y-30, x+11, y-29)
			f.to(x+11, y-22)
		})
		f.path(iconSilver, func() {
			f.move(x+7, y-27)
			f.curve(x+12, y-39, x+19, y-30)
			f.curve(x+21, y-26, x+20, y-24)
			f.curve(x+17, y-33, x+10, y-29)
		})
		f.stroke(f.weaponBinding(), x, y-9, x+3, y-15, 4)
	case founder.ReedSling:
		f.stroke(iconInk, x, y, x+17, y-21, 5)
		f.stroke(iconCopper, x, y, x+17, y-21, 2)
		f.stroke(iconInk, x+2, y+1, x+19, y-17, 5)
		f.stroke(iconCopper, x+2, y+1, x+19, y-17, 1.6)
		f.oval(iconInk, x+18, y-21, 5, 6)
		f.oval(f.weaponBinding(), x+18, y-22, 2.8, 3.5)
	}
}

func (f *battleFigure) haft(x, y, topX, topY, bottomY float32) {
	f.stroke(iconInk, x-4, bottomY, topX, topY, 9)
	f.stroke(iconWood, x-4, bottomY-2, topX, topY, 4)
	f.stroke(iconCopper, x-4, bottomY-3, x-2, bottomY-9, 2)
	f.stroke(iconLeather, x-1, y+3, x+2, y-10, 3)
}

func (f *battleFigure) blade(x, y float32) {
	reach, tip, width := float32(34), float32(14), float32(7)
	if f.look.WeaponID == "dagger" {
		reach, tip, width = 22, 10, 5
	} else if f.look.WeaponID == "rapier" {
		reach, tip, width = 44, 17, 3.8
	}
	f.polygon(iconInk, x-5, y-6, x+tip, y-reach-3, x+tip+4, y-reach+3, x+width, y-3, x+1, y+8, x-6, y+9)
	f.polygon(iconMetal, x-2, y-7, x+tip, y-reach, x+tip+1, y-reach+6, x+width-1, y-5)
	f.polygon(iconSilver, x-2, y-7, x+tip, y-reach, x+tip-1, y-reach+7, x+2, y-6)
	f.stroke(iconInk, x-6, y-9, x+6, y-4, 6)
	f.stroke(iconCopper, x-5, y-9, x+5, y-5, 2.8)
	f.stroke(iconWood, x-3, y+5, x+1, y-4, 4)
}

func (f *battleFigure) weaponBinding() color.RGBA {
	colors := [...]color.RGBA{
		iconColor(0xd3a364), iconColor(0xb98972), iconColor(0x91bf9e), iconColor(0xa7a0d1),
	}
	return colors[uint64(f.look.WeaponSeed)%uint64(len(colors))]
}

func (f *battleFigure) bow(x, y float32) {
	f.stroke(iconInk, x-8, y-29, x-9, y+25, 3)
	f.stroke(iconSilver, x-8, y-29, x-9, y+25, 1)
	f.path(iconInk, func() {
		f.move(x-14, y-34)
		f.curve(x+3, y-39, x+9, y-12)
		f.curve(x+13, y+12, x-13, y+30)
		f.to(x-16, y+25)
		f.curve(x+11, y+4, x+1, y-14)
		f.curve(x-2, y-31, x-14, y-27)
	})
	f.path(iconWood, func() {
		f.move(x-12, y-32)
		f.curve(x+2, y-34, x+7, y-12)
		f.curve(x+10, y+12, x-13, y+27)
		f.to(x-13, y+25)
		f.curve(x+10, y+7, x+4, y-13)
		f.curve(x+1, y-30, x-12, y-30)
	})
	f.stroke(iconCopper, x+4, y-12, x+6, y-3, 2.5)
	if f.look.WeaponID == founder.LamplightersBow {
		f.oval(f.weaponBinding(), x+7, y-14, 3.6, 4.4)
		f.oval(f.weaponBinding(), x+4, y+11, 3.6, 4.4)
	}
	f.stroke(iconInk, 73, 71, 114, 68, 4)
	f.stroke(iconSilver, 74, 70, 113, 67, 1.8)
	f.polygon(iconSilver, 110, 65, 120, 67, 110, 71, 112, 67)
}

func (f *battleFigure) shield(x, y float32) {
	f.path(iconInk, func() {
		f.move(x-21, y-10)
		f.curve(x-9, y-18, x+9, y-12)
		f.to(x+15, y-8)
		f.to(x+13, y+8)
		f.curve(x+8, y+20, x-3, y+25)
		f.curve(x-17, y+20, x-21, y+7)
	})
	f.path(iconMetal, func() {
		f.move(x-18, y-8)
		f.curve(x-7, y-14, x+8, y-9)
		f.to(x+12, y-6)
		f.to(x+10, y+7)
		f.curve(x+6, y+18, x-3, y+22)
		f.curve(x-14, y+17, x-18, y+6)
	})
	f.path(f.clothDark, func() {
		f.move(x-15, y-5)
		f.curve(x-6, y-11, x+6, y-7)
		f.to(x+9, y-4)
		f.to(x+7, y+7)
		f.curve(x+4, y+15, x-3, y+18)
		f.curve(x-13, y+12, x-15, y+5)
	})
	f.polygon(f.clothLight, x-11, y+1, x-5, y+1, x-4, y-5, x, y+1, x+6, y+1, x+1, y+6, x-2, y+12, x-5, y+6)
	f.stroke(iconSilver, x-16, y-6, x-11, y-8, 2.8)
	f.oval(iconCopper, x-13, y+4, 1.8, 2.2)
	f.oval(iconCopper, x+8, y+1, 1.8, 2.2)
}
