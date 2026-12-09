package art

import (
	"embed"
	"fmt"
	"image"
	"image/png"
)

//go:embed references/halfling-thief-v1.png references/heroes/human-female-v1.png references/heroes/dwarf-female-v1.png references/heroes/tiefling-female-v1.png references/heroes/elf-female-v1.png
//go:embed references/heroes/half-elf-female-v1.png references/heroes/monk-v1.png references/heroes/druid-v1.png
var classReferences embed.FS

// ClassReference opens the published full-body reference for a starting class.
func ClassReference(class string) (image.Image, error) {
	paths := map[string]string{
		"fighter": "heroes/human-female-v1.png", "thief": "halfling-thief-v1.png",
		"cleric": "heroes/dwarf-female-v1.png", "wizard": "heroes/tiefling-female-v1.png",
		"ranger": "heroes/elf-female-v1.png",
		"bard":   "heroes/half-elf-female-v1.png", "monk": "heroes/monk-v1.png", "druid": "heroes/druid-v1.png",
	}
	path, found := paths[class]
	if !found {
		return nil, fmt.Errorf("no reference artwork for class %q", class)
	}
	file, err := classReferences.Open("references/" + path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return png.Decode(file)
}
