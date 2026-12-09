package westgateui

import (
	"image"
	"image/color"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/draw"
)

type portraitKey struct {
	ancestry founder.Ancestry
	gender   founder.Gender
}

type portraitFraming struct {
	head image.Rectangle
	bust image.Rectangle
}

type portraitMaster struct {
	bust *image.NRGBA
	head image.Rectangle
}

// Frame the face and shoulders within each original full-body illustration.
// Coordinates are in thousandths of each image's bounds.
func framing(hx0, hx1, hy1, bx0, bx1, by1 int) portraitFraming {
	return portraitFraming{image.Rect(hx0, 0, hx1, hy1), image.Rect(bx0, 0, bx1, by1)}
}

var founderFraming = map[portraitKey]portraitFraming{
	{founder.Human, founder.Female}:    framing(280, 570, 225, 190, 660, 385),
	{founder.Human, founder.Male}:      framing(300, 530, 205, 190, 645, 385),
	{founder.Dwarf, founder.Female}:    framing(255, 595, 245, 130, 705, 430),
	{founder.Dwarf, founder.Male}:      framing(280, 590, 285, 130, 705, 430),
	{founder.Elf, founder.Female}:      framing(330, 580, 185, 280, 600, 400),
	{founder.Elf, founder.Male}:        framing(340, 510, 210, 275, 610, 410),
	{founder.Halfling, founder.Female}: framing(260, 610, 295, 200, 650, 435),
	{founder.Halfling, founder.Male}:   framing(260, 610, 290, 200, 650, 435),
	{founder.Tiefling, founder.Female}: framing(275, 595, 221, 180, 650, 440),
	{founder.Tiefling, founder.Male}:   framing(250, 585, 204, 180, 650, 440),
	{founder.HalfElf, founder.Female}:  framing(270, 565, 215, 220, 625, 365),
	{founder.HalfElf, founder.Male}:    framing(330, 540, 177, 260, 625, 365),
	{founder.HalfOrc, founder.Female}:  framing(345, 565, 208, 140, 650, 400),
	{founder.HalfOrc, founder.Male}:    framing(360, 560, 206, 140, 650, 400),
	{founder.Gnome, founder.Female}:    framing(240, 675, 262, 120, 770, 460),
	{founder.Gnome, founder.Male}:      framing(270, 655, 255, 125, 765, 460),
}

var founderMasters = func() map[portraitKey]func() (portraitMaster, error) {
	masters := make(map[portraitKey]func() (portraitMaster, error), len(founderFraming))
	for key, frame := range founderFraming {
		masters[key] = loadFounderMaster(key, frame)
	}
	return masters
}()

func loadFounderMaster(key portraitKey, frame portraitFraming) func() (portraitMaster, error) {
	return sync.OnceValues(func() (portraitMaster, error) {
		original, err := art.HeroPortraitReference(string(key.ancestry), string(key.gender))
		if err != nil {
			return portraitMaster{}, err
		}
		width, height := original.Bounds().Dx(), original.Bounds().Dy()
		pixels := func(rect image.Rectangle) image.Rectangle {
			return image.Rect(rect.Min.X*width/1000, rect.Min.Y*height/1000,
				rect.Max.X*width/1000, rect.Max.Y*height/1000).Add(original.Bounds().Min)
		}
		crop := pixels(frame.bust)
		result := image.NewNRGBA(crop.Sub(crop.Min))
		draw.Draw(result, result.Bounds(), original, crop.Min, draw.Src)
		head := pixels(frame.head).Sub(crop.Min)
		return portraitMaster{bust: result, head: head}, nil
	})
}

func masterFor(look founder.VisualIdentity) (portraitMaster, error) {
	get := founderMasters[portraitKey{look.Ancestry, look.Gender.Effective()}]
	if get == nil {
		get = founderMasters[portraitKey{founder.Human, founder.DefaultGender}]
	}
	return get()
}

func faceWidth(face string) int {
	switch face {
	case "narrow":
		return 90
	case "round":
		return 111
	default:
		return 100
	}
}

func drawFounderScar(dst *image.NRGBA, face image.Rectangle) {
	// The full-color masters are all drawn in three-quarter profile.
	for y := face.Dy() * 48 / 100; y < face.Dy()*66/100; y++ {
		x := face.Dx()*68/100 + (y-face.Dy()*48/100)/3
		for offset := range max(1, face.Dx()/65) {
			at := face.Min.Add(image.Pt(x+offset, y))
			tone := dst.NRGBAAt(at.X, at.Y)
			if tone.A > 0 && tone.R >= tone.G {
				tone.R = uint8((int(tone.R)*2 + 121) / 3)
				tone.G = uint8((int(tone.G)*2 + 38) / 3)
				tone.B = uint8((int(tone.B)*2 + 49) / 3)
				dst.SetNRGBA(at.X, at.Y, tone)
			}
		}
	}
}

// DetailedFounderPortrait paints the adventurer's illustrated face and clothing
// colors. The full equipment silhouette is available in FounderSpritePortrait.
func DetailedFounderPortrait(look founder.VisualIdentity) ([]byte, error) {
	master, err := masterFor(look)
	if err != nil {
		return nil, err
	}
	const width, height = 390, 406
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	accent := founderAccent(look.Appearance.Palette)
	for y := range height {
		for x := range width {
			shade := max(0, 100-(max(x-width/2, width/2-x)*30+max(y-height/3, height/3-y)*25)/100)
			result.SetNRGBA(x, y, color.NRGBA{
				R: uint8(21 + int(accent.R)*shade/480),
				G: uint8(24 + int(accent.G)*shade/480),
				B: uint8(31 + int(accent.B)*shade/480), A: 255,
			})
		}
	}
	bounds := master.bust.Bounds()
	scale := min(382*1000/bounds.Dy(), 374*1000/bounds.Dx())
	xsize, ysize := bounds.Dx()*scale*faceWidth(look.Appearance.Face)/100000, bounds.Dy()*scale/1000
	xsize = min(xsize, 382)
	artBounds := image.Rect(0, 0, xsize, ysize).Add(image.Pt((width-xsize)/2, 8))
	illustration := image.NewNRGBA(artBounds)
	draw.BiLinear.Scale(illustration, artBounds, master.bust, bounds, draw.Src, nil)
	head := master.head
	face := image.Rect(head.Min.X*xsize/bounds.Dx(), head.Min.Y*ysize/bounds.Dy(),
		head.Max.X*xsize/bounds.Dx(), head.Max.Y*ysize/bounds.Dy()).Add(artBounds.Min)
	if look.Appearance.Face == "scarred" {
		drawFounderScar(illustration, face)
	}
	dyeFounderClothing(illustration, face, accent)
	fade := max(1, ysize/4)
	for y := artBounds.Max.Y - fade; y < artBounds.Max.Y; y++ {
		for x := artBounds.Min.X; x < artBounds.Max.X; x++ {
			tone := illustration.NRGBAAt(x, y)
			tone.A = uint8(int(tone.A) * (artBounds.Max.Y - y) / fade)
			illustration.SetNRGBA(x, y, tone)
		}
	}
	draw.Draw(result, artBounds, illustration, artBounds.Min, draw.Over)
	return encodeFounderPortrait(result)
}

// Shoulder fabric begins earlier than the garment beneath a long braid or
// beard. Feather the dye in to retain those strands.
func dyeFounderClothing(portrait *image.NRGBA, face image.Rectangle, accent color.RGBA) {
	start := face.Max.Y - face.Dy()/10
	center := (face.Min.X + face.Max.X) / 2
	for y := start; y < portrait.Bounds().Max.Y; y++ {
		for x := portrait.Bounds().Min.X; x < portrait.Bounds().Max.X; x++ {
			tone := portrait.NRGBAAt(x, y)
			if tone.A == 0 {
				continue
			}
			red, green, blue := int(tone.R), int(tone.G), int(tone.B)
			chroma := max(red, green, blue) - min(red, green, blue)
			if chroma < 15 {
				continue
			}
			light := (red + green + blue) / 3
			dist := max(x-center, center-x)
			neck := start + max(0, face.Dx()/2-dist)/4
			blend := min(68, max(0, y-neck)*3/2, chroma*2)
			target := func(channel uint8, from int) uint8 {
				dyed := min(255, int(channel)*(40+light)/130)
				return uint8((from*(100-blend) + dyed*blend) / 100)
			}
			portrait.SetNRGBA(x, y, color.NRGBA{R: target(accent.R, red), G: target(accent.G, green),
				B: target(accent.B, blue), A: tone.A})
		}
	}
}

func founderIdentitySprite(atlas atlas, spec actorArt, look founder.VisualIdentity) *image.RGBA {
	sprite := founderSprite(atlas, spec, look.Class, look.KitID, look.WeaponID, look.Appearance, look.WeaponSeed)
	master, err := masterFor(look)
	if err != nil {
		return sprite
	}
	// The atlas weapons occupy the sides. Replace the face above the collar
	// while retaining its class clothing, dyes, hands, and equipment.
	draw.Draw(sprite, image.Rect(9, 0, 22, 13), image.Transparent, image.Point{}, draw.Src)
	head := master.head
	width := 13 * faceWidth(look.Appearance.Face) / 100
	height := 12
	switch look.Ancestry {
	case founder.Dwarf, founder.HalfOrc:
		width++
	case founder.Gnome:
		width++
		height--
	case founder.Elf, founder.HalfElf:
		width--
	}
	target := image.Rect(0, 0, width, height).Add(image.Pt(15-width/2, 13-height))
	if look.Appearance.Face == "scarred" {
		changed := image.NewNRGBA(head)
		draw.Draw(changed, head, master.bust, head.Min, draw.Src)
		drawFounderScar(changed, head)
		draw.ApproxBiLinear.Scale(sprite, target, changed, head, draw.Over, nil)
	} else {
		draw.ApproxBiLinear.Scale(sprite, target, master.bust, head, draw.Over, nil)
	}
	return sprite
}
