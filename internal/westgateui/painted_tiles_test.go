package westgateui

import (
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// wholeScene shows a state's whole room, every square seen.
func wholeScene(s expedition.State) world.WestgateScene {
	scene := world.WestgateScene{Site: s.SiteID(), Actors: s.Actors, Threat: s.EncounterThreat()}
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			row = append(row, expedition.TileAt(s, expedition.Point{X: x, Y: y}))
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	return scene
}

func TestSitesArePaintedFromTheBestiarySheets(t *testing.T) {
	for _, site := range []string{"pump-house", "drowned-orchard", "signature"} {
		tiles, err := paintedTiles(site)
		if err != nil || len(tiles) == 0 {
			t.Fatalf("%s: painted tiles did not load: %v", site, err)
		}
	}
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	pump, err := expedition.New(expedition.ApproachToll, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	scenes := map[string]world.WestgateScene{"pump-house": wholeScene(pump)}
	arts := map[string]artwork{"pump-house": base}
	for _, site := range expedition.SignatureSites() {
		s, err := expedition.NewSignature(site.ID, expedition.SignatureNorth, nil, 1, 3)
		if err != nil {
			t.Fatal(err)
		}
		scene := wholeScene(s)
		assets, err := loadSignatureArt(base, scene.Site)
		if err != nil {
			t.Fatal(err)
		}
		scenes[site.ID], arts[site.ID] = scene, assets
	}
	for name, scene := range scenes {
		assets := arts[name]
		if res := assets.groundRes(scene); res != sheetCell {
			t.Errorf("%s ground should be painted at %d pixels a square, not %d", name, sheetCell, res)
		}
		img := assets.sceneAt(scene, image.Rect(1, 1, expedition.Width+1, expedition.Height+1), nil, 64)
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			f, _ := os.Create(dir + "/site-" + name + ".png")
			_ = png.Encode(f, img)
			f.Close()
		}
	}
}
