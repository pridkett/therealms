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

// signatureBriefingArt is the picture a site's pack chose for its briefing.
func signatureBriefingArt(site expedition.SignatureSite) image.Image {
	if site.Briefing == "" {
		return nil
	}
	picture, _ := art.FoundingItemReference(site.Briefing)
	return picture
}
