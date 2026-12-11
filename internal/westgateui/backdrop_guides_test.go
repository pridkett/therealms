package westgateui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// TestWriteBackdropGuides writes, when BACKDROP_GUIDES names a folder, the
// layout of each battle map as a flat colour plan and a character map: the
// guides the painted backdrops are painted over. They are plans, not art.
func TestWriteBackdropGuides(t *testing.T) {
	dir := os.Getenv("BACKDROP_GUIDES")
	if dir == "" {
		t.Skip("BACKDROP_GUIDES is not set")
	}
	for name, scene := range guideScenes(t) {
		writeGuide(t, dir, name, scene)
	}
}

// guideScenes is every battle map with painted art, at its start.
func guideScenes(t *testing.T) map[string]world.WestgateScene {
	t.Helper()
	scenes := map[string]world.WestgateScene{}
	pump, err := expedition.New(expedition.ApproachToll, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	scenes["pump-house"] = wholeScene(pump)
	pack, err := expedition.BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	orchard, err := expedition.NewOrchard(pack, expedition.ApproachOrchardLower, nil, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	scenes["drowned-orchard"] = wholeScene(orchard)
	for _, site := range expedition.SignatureSites() {
		s, err := expedition.NewSignature(site.ID, expedition.SignatureNorth, nil, 1, 3)
		if err != nil {
			t.Fatal(err)
		}
		if site.ID != expedition.AmbushSite {
			scenes[site.ID] = wholeScene(s)
		}
	}
	return scenes
}

func writeGuide(t *testing.T, dir, name string, scene world.WestgateScene) {
	{
		var text strings.Builder
		plan := image.NewRGBA(image.Rect(0, 0, expedition.Width*sheetCell, expedition.Height*sheetCell))
		for y, row := range scene.Tiles {
			for x, tile := range row {
				mark, fill := guideMark(tile)
				text.WriteByte(mark)
				cell := image.Rect(x*sheetCell, y*sheetCell, (x+1)*sheetCell, (y+1)*sheetCell)
				draw.Draw(plan, cell, image.NewUniform(fill), image.Point{}, draw.Src)
				if tile.Object != "" || tile.Exit {
					draw.Draw(plan, cell.Inset(40), image.NewUniform(color.RGBA{230, 40, 200, 255}), image.Point{}, draw.Src)
				}
				for i := 0; i < sheetCell; i++ { // grid lines
					plan.Set(cell.Min.X+i, cell.Min.Y, color.RGBA{0, 0, 0, 255})
					plan.Set(cell.Min.X, cell.Min.Y+i, color.RGBA{0, 0, 0, 255})
				}
			}
			text.WriteByte('\n')
		}
		if err := os.MkdirAll(dir+"/"+name, 0o755); err != nil {
			t.Fatal(err)
		}
		writePNG(t, dir+"/"+name+"/guide.png", plan)
		var objects []string
		for y, row := range scene.Tiles {
			for x, tile := range row {
				if tile.Object != "" {
					objects = append(objects, fmt.Sprintf("%s at column %d, row %d", tile.Object, x+1, y+1))
				}
			}
		}
		text.WriteString(strings.Join(objects, "\n"))
		if err := os.WriteFile(dir+"/"+name+"/guide.txt", []byte(text.String()+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// guideMark is a tile's character and plan colour in a backdrop guide.
func guideMark(tile expedition.Tile) (byte, color.RGBA) {
	switch {
	case tile.Exit:
		return 'E', color.RGBA{240, 200, 60, 255}
	case tile.Kind == expedition.Wall && tile.Object == "":
		return '#', color.RGBA{60, 60, 66, 255}
	case tile.Kind == expedition.Wall, tile.Kind == expedition.Fixture:
		return 'O', color.RGBA{150, 110, 70, 255}
	case tile.Kind == expedition.Water:
		return '~', color.RGBA{50, 100, 190, 255}
	case tile.Kind == expedition.Bridge:
		return '=', color.RGBA{150, 100, 50, 255}
	case tile.Kind == expedition.Crossing:
		return 'x', color.RGBA{120, 140, 150, 255}
	case tile.Kind == expedition.Stair:
		return 's', color.RGBA{180, 160, 120, 255}
	case tile.Kind == expedition.Door:
		return 'D', color.RGBA{200, 120, 40, 255}
	case tile.Kind == expedition.Rail, tile.Kind == expedition.Bollard, tile.Kind == expedition.Bin:
		return 'c', color.RGBA{120, 160, 90, 255}
	case tile.Cover:
		return ',', color.RGBA{170, 190, 130, 255}
	case tile.Object != "":
		return 'O', color.RGBA{220, 215, 200, 255}
	}
	return '.', color.RGBA{220, 215, 200, 255}
}

func TestEveryBattleMapHasItsPaintedBackdrop(t *testing.T) {
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	for name, scene := range guideScenes(t) {
		assets := base
		switch {
		case name == "drowned-orchard":
			assets, err = loadOrchardArt(base)
		case name != "pump-house":
			assets, err = loadSignatureArt(base, scene.Site)
		}
		if err != nil {
			t.Fatal(err)
		}
		if assets.backdropFor(scene) == nil {
			t.Errorf("%s should be drawn from its painted backdrop", name)
			continue
		}
		camera := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
		img := assets.sceneAt(scene, camera, nil, 64)
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			writePNG(t, dir+"/backdrop-"+name+".png", img)
		}
	}
}
