package art

import (
	"embed"
	"image"
	"image/png"
)

//go:embed references/river-ward-street-house-v1.png references/river-ward-fishers-cottage-v1.png references/upland-slate-inn-v1.png
var settlementArt embed.FS

// SettlementReference selects a regional building illustration for the picker.
func SettlementReference(settlementID, output string) (image.Image, error) {
	name := "river-ward-street-house-v1.png"
	switch {
	case settlementID == "westgate-ford":
		name = "river-ward-fishers-cottage-v1.png"
	case settlementID == "stoneford-rise" || output == "stone":
		name = "upland-slate-inn-v1.png"
	}
	file, err := settlementArt.Open("references/" + name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return png.Decode(file)
}
