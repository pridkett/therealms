package lobby

import (
	"image"
	"image/color"
	"sync"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

var adventurePlates = sync.OnceValue(func() map[string]image.Image {
	pictures := make(map[string]image.Image)
	for _, id := range []string{"quest-completed", "hero-recruited", "city-under-siege"} {
		pictures[id], _ = art.AdventurePlate(id)
	}
	return pictures
})

var adventureInn = sync.OnceValue(func() image.Image {
	picture, _ := art.SettlementReference("stoneford-rise", "")
	return picture
})

var adventureTown = sync.OnceValue(func() image.Image {
	picture, _ := art.SettlementReference("westgate-ford", "")
	return picture
})

func adventureIllustration(key door.Key) image.Image {
	switch key {
	case 'W':
		return pumpHousePlate()
	case 'E':
		return orchardPlate()
	case 'O', 'C':
		return adventurePlates()["quest-completed"]
	case 'R':
		return adventureInn()
	case 'P', 'H':
		return adventurePlates()["hero-recruited"]
	case 'Q':
		picture, _ := art.FoundingItemReference("sword")
		return picture
	case 'Y':
		picture, _ := art.FoundingItemReference("prayer-book")
		return picture
	case 'F':
		return duelIllustration()
	case 'D':
		return adventurePlates()["city-under-siege"]
	case 'N', 'Z', 'U':
		return adventureTown()
	default:
		return founderLandscape()
	}
}

func paintAdventureIllustration(p *founderPainter, box image.Rectangle, picture image.Image) {
	if box.Empty() {
		return
	}
	if picture == nil {
		picture = founderLandscape()
	}
	if picture != nil {
		if opaque, ok := picture.(interface{ Opaque() bool }); ok && opaque.Opaque() {
			rulerCrop(p.NRGBA, box, picture)
		} else {
			if backdrop := founderLandscape(); backdrop != nil {
				rulerCrop(p.NRGBA, box, backdrop)
			}
			p.fill(box, color.NRGBA{10, 18, 25, 108})
			p.illustration(box.Inset(p.u(5)), picture, imagescale.ApproxBiLinear)
		}
	}
	paintFounderEdge(p, box, founderBrass)
}
