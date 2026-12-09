package art

import (
	"embed"
	"fmt"
	"image"
	"image/png"
)

//go:embed references/halfling-thief-v1.png references/heroes/human-female-v1.png references/heroes/human-male-v1.png references/heroes/dwarf-*-v1.png references/heroes/elf-*-v1.png references/heroes/tiefling-*-v1.png references/heroes/half-elf-*-v1.png references/heroes/half-orc-*-v1.png
//go:embed references/heroes/halfling-male-v1.png references/heroes/gnome-*-v1.png
var heroPortraits embed.FS

// HeroPortraitReference opens an ancestry and gender master from the hero library.
func HeroPortraitReference(ancestry, gender string) (image.Image, error) {
	path := "references/heroes/" + ancestry + "-" + gender + "-v1.png"
	if ancestry == "halfling" && gender == "female" {
		path = "references/halfling-thief-v1.png"
	}
	file, err := heroPortraits.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open hero reference for %s %s: %w", ancestry, gender, err)
	}
	defer file.Close()
	return png.Decode(file)
}
