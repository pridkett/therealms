package westgateui

import (
	"image"
	"image/draw"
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

func TestOverlaysFollowTheirRules(t *testing.T) {
	shadow := overlayRule{Tile: "shadow", On: []string{"*-floor"}, North: []string{"*-wall", "*-wall-top"}, Blend: "multiply"}
	if err := shadow.check(); err != nil {
		t.Fatal(err)
	}
	under := neighbours{"tannery-wall", "tannery-floor", "tannery-floor", "tannery-floor"}
	open := neighbours{"tannery-floor", "tannery-floor", "tannery-floor", "tannery-floor"}
	if !shadow.applies("tannery-floor", under, expedition.Point{X: 3, Y: 2}) {
		t.Error("a floor under a wall should take the wall's shadow")
	}
	if shadow.applies("tannery-floor", open, expedition.Point{X: 3, Y: 4}) || shadow.applies("tannery-wall", under, expedition.Point{X: 3, Y: 2}) {
		t.Error("the shadow should lie only on floor under a wall")
	}
	stains := overlayRule{Tile: "stain", On: []string{"stone"}, Chance: 0.25, seed: 7}
	hits := 0
	for y := 1; y <= 40; y++ {
		for x := 1; x <= 40; x++ {
			if stains.applies("stone", open, expedition.Point{X: x, Y: y}) {
				hits++
			}
		}
	}
	if hits < 300 || hits > 500 {
		t.Errorf("a quarter chance should stain about 400 of 1600 squares, stained %d", hits)
	}
	for _, bad := range []overlayRule{{Tile: "x"}, {Tile: "x", On: []string{"a"}, Chance: 2}, {Tile: "x", On: []string{"a"}, Blend: "glow"}} {
		if bad.check() == nil {
			t.Errorf("%+v should be refused", bad)
		}
	}
	_, overlays, err := paintedSite("signature")
	if err != nil || len(overlays) == 0 {
		t.Fatalf("the signature sites should load their overlays: %v", err)
	}
}

func TestPaintedVariantsDoNotRepeatInLines(t *testing.T) {
	variants := make([]image.Image, 4)
	for i := range variants {
		variants[i] = image.NewRGBA(image.Rect(0, 0, i+1, 1))
	}
	seen := map[image.Image]int{}
	for y := 1; y <= 12; y++ {
		for x := 1; x <= 16; x++ {
			pick := paintedVariant(variants, expedition.Point{X: x, Y: y})
			seen[pick]++
			if raw := variants[squareHash(expedition.Point{X: x - 1, Y: y})%4]; pick == raw {
				t.Fatalf("square %d,%d repeats the variant to its west", x, y)
			}
		}
	}
	for i, v := range variants {
		if seen[v] < 25 {
			t.Errorf("variant %d is used only %d times of 192", i, seen[v])
		}
	}
}

func TestSoftGroundFraysAcrossTheEdge(t *testing.T) {
	dry := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
	moss := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
	for i := 0; i < len(dry.Pix); i += 4 {
		copy(dry.Pix[i:], []uint8{200, 200, 200, 255})
		copy(moss.Pix[i:], []uint8{40, 120, 40, 255})
	}
	a := atlas{painted: map[string][]image.Image{"stone": {dry}, "moss": {moss}}}
	a.overlays = []overlayRule{{On: []string{"stone", "moss"}, soft: []string{"stone", "moss"}}}
	dst := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
	draw.Draw(dst, dst.Bounds(), dry, image.Point{}, draw.Src)
	a.drawOverlays(dst, image.Point{}, sheetCell, expedition.Point{X: 2, Y: 2}, "stone", neighbours{"moss", "stone", "stone", "stone"})
	if g := dst.RGBAAt(64, 1); g.G < 100 || g.R > 120 {
		t.Errorf("moss to the north should spill over the top edge, got %v", g)
	}
	if g := dst.RGBAAt(64, 120); g.R != 200 {
		t.Errorf("the far side should stay stone, got %v", g)
	}
	before := image.NewRGBA(dst.Bounds())
	draw.Draw(before, dst.Bounds(), moss, image.Point{}, draw.Src)
	a.drawOverlays(before, image.Point{}, sheetCell, expedition.Point{X: 2, Y: 1}, "moss", neighbours{"stone", "stone", "stone", "stone"})
	if g := before.RGBAAt(64, 1); g.R != 40 {
		t.Errorf("stone ranks below moss and should not spill onto it, got %v", g)
	}
}

func TestRaisedWallsStandOverTheSquareNorthOfThem(t *testing.T) {
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	s, err := expedition.NewSignature(expedition.SignatureSites()[0].ID, expedition.SignatureNorth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	scene := wholeScene(s)
	assets, err := loadSignatureArt(base, scene.Site)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := assets.raisedWalls(scene); !ok {
		t.Fatal("the signature sites should have raised walls")
	}
	camera := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
	caps := assets.wallOccluderAt(scene, camera, 32)
	// The bottom wall's cap reaches into the floor row above it, and only
	// into its lower half; the row's top half stays clear for the figure's head.
	floorRow := expedition.Point{X: 5, Y: expedition.Height - 1}
	if wallBlock(scene, floorRow) || !wallBlock(scene, expedition.Point{X: 5, Y: expedition.Height}) {
		t.Fatalf("expected open floor above the south wall at %v", floorRow)
	}
	square := occluderSquare(caps, camera, floorRow, 32)
	if square == nil || square.RGBAAt(16, 28).A == 0 {
		t.Fatal("the south wall's cap should stand over the lower half of the square north of it")
	}
	if square.RGBAAt(16, 4).A != 0 {
		t.Fatal("a cap should not reach the top half of the square north of it")
	}
	if occluderSquare(caps, camera, expedition.Point{X: 5, Y: 6}, 32) != nil {
		t.Fatal("open floor with no wall south of it should not be covered")
	}
}
