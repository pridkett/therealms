package lobby

import (
	"image"

	"github.com/pridkett/therealms/art"
)

func constructionIllustration(kind string) image.Image { return art.ConstructionPlate(kind) }

func duelIllustration() image.Image { return art.DuelPlate() }
