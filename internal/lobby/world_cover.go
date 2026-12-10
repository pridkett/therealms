package lobby

import (
	"image"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/world"
)

var riverWorldCover = sync.OnceValue(func() image.Image {
	picture, _ := art.SettlementReference("westgate-ford", "")
	return picture
})

var uplandWorldCover = sync.OnceValue(func() image.Image {
	picture, _ := art.SettlementReference("stoneford-rise", "")
	return picture
})

func worldCover(id string) image.Image {
	switch id {
	case world.RiverWorldCover:
		return riverWorldCover()
	case world.UplandWorldCover:
		return uplandWorldCover()
	default:
		return founderLandscape()
	}
}

func worldCoverLabel(id string) string {
	switch id {
	case world.RiverWorldCover:
		return "Riverside"
	case world.UplandWorldCover:
		return "Stoneford Uplands"
	default:
		return "The Realms Valley"
	}
}
