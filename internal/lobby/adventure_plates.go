package lobby

import (
	"image"
	"image/png"
	"sync"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
)

var pumpHousePlate = sync.OnceValue(func() image.Image {
	picture, _ := png.Decode(art.PumpHouseReference())
	return picture
})

var orchardPlate = sync.OnceValue(func() image.Image {
	file, err := art.OrchardAssets.Open("tiles/drowned-orchard/arrival.png")
	if err != nil {
		return nil
	}
	defer file.Close()
	picture, _ := png.Decode(file)
	return picture
})

func chooseWestgateBriefing(terminal *door.Session, next func() (door.Key, error), menu screen.Menu) (int, error) {
	return chooseAdventureArt(terminal, next, menu, func(screen.Item) image.Image { return pumpHousePlate() })
}

func chooseOrchardBriefing(terminal *door.Session, next func() (door.Key, error), menu screen.Menu) (int, error) {
	return chooseAdventureArt(terminal, next, menu, func(screen.Item) image.Image { return orchardPlate() })
}

func signatureBriefingArt(site string) image.Image {
	var item string
	switch site {
	case expedition.TannerySite:
		item = "leather"
	case expedition.LibrarySite:
		item = "prayer-book"
	case expedition.FerrySite:
		item = "shield"
	case expedition.CastleSite:
		item = "sword"
	default:
		return nil
	}
	picture, _ := art.FoundingItemReference(item)
	return picture
}
