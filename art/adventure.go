package art

import (
	"embed"
	"image"
	"image/png"
)

//go:embed references/stock-event/compact/quest-completed-v1.png references/stock-event/compact/hero-recruited-v1.png references/stock-event/compact/city-under-siege-v1.png
var adventurePlates embed.FS

// AdventurePlate opens an existing compact campaign illustration for a menu.
func AdventurePlate(id string) (image.Image, error) {
	file, err := adventurePlates.Open("references/stock-event/compact/" + id + "-v1.png")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return png.Decode(file)
}
