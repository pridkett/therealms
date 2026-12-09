package art

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"strings"
	"sync"
)

//go:embed references/town-work/buildings-v1.png
var constructionAtlas []byte

//go:embed references/town-work/duel-v1.png
var duelScene []byte

var constructionArt = sync.OnceValue(func() map[string]image.Image {
	atlas, err := png.Decode(bytes.NewReader(constructionAtlas))
	if err != nil {
		return nil
	}
	cutter, ok := atlas.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil
	}
	const columns, rows = 4, 3
	bounds := atlas.Bounds()
	width, height := bounds.Dx()/columns, bounds.Dy()/rows
	ids := [...]string{
		"infirmary", "barracks", "timber-landing", "guild-extension",
		"guild-academy", "guild-mastery", "school-illusionist", "school-assassin",
		"school-dark-cleric", "settler-stores", "repair-damage", "muster",
	}
	pictures := make(map[string]image.Image, len(ids))
	for index, id := range ids {
		x := bounds.Min.X + index%columns*width
		y := bounds.Min.Y + index/columns*height
		// Trim the atlas seams from the illustrations.
		pictures[id] = cutter.SubImage(image.Rect(x, y, x+width, y+height).Inset(2))
	}
	return pictures
})

// ConstructionPlate returns the illustration for a building or production job.
func ConstructionPlate(id string) image.Image {
	if strings.HasPrefix(id, "muster:") {
		id = "muster"
	}
	return constructionArt()[id]
}

var duelArt = sync.OnceValue(func() image.Image {
	picture, _ := png.Decode(bytes.NewReader(duelScene))
	return picture
})

// DuelPlate returns the practice-yard illustration used in the Duels menu.
func DuelPlate() image.Image { return duelArt() }
