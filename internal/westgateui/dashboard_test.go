package westgateui

import (
	"image"
	"image/color"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestTacticalDashboardKeepsActorsAndControlsOutsideMapHits(t *testing.T) {
	assets, err := loadAmbushArt(artwork{})
	if err != nil {
		t.Fatal(err)
	}
	state, err := expedition.NewSignature(expedition.AmbushSite, expedition.SignatureNorth, nil, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	actors := state.VisibleActors()
	for i := range actors {
		switch actors[i].ID {
		case state.Active:
			actors[i].AP = 0
		case "brush-runner":
			actors[i].HP = 0
		}
	}
	scene := world.WestgateScene{Site: expedition.AmbushSite, Title: "Roadside ambush", Actors: actors,
		Active: state.Active, Round: state.Round, Initiative: state.VisibleInitiative()}
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			row = append(row, state.ObservedTile(expedition.Point{X: x, Y: y}))
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	focus := sceneFocus(scene)
	for _, pixels := range []image.Point{image.Pt(640, 384), image.Pt(960, 704)} {
		geom := door.Geometry{Cells: image.Pt(pixels.X/8, pixels.Y/16), Pixels: pixels}
		view := arrangeTactical(geom, image.Rectangle{}, focus, false)
		b := &board{data: scene, layout: view, focus: focus, assets: assets}
		bitmap := b.assets.sceneAt(scene, view.camera, nil, view.tilePixels)
		frame := b.paintDashboard(bitmap, b.readout())
		if frame.Bounds().Size() != pixels || len(b.rosterRows) != len(actors) || len(actors) != 3 {
			t.Fatalf("dashboard at %v omitted visible combatants: %d of %d", pixels, len(b.rosterRows), len(actors))
		}
		if defeated, _ := b.dataActor("brush-runner"); combatantStatus(defeated) != "Defeated" {
			t.Fatal("the defeated runner was not identified in the combatant list")
		}
		if active, _ := b.dataActor(scene.Active); active.AP != 0 {
			t.Fatal("dashboard fixture did not reach zero AP")
		}
		point := view.mapPixels.Min.Add(image.Pt(focus.X-view.camera.Min.X, focus.Y-view.camera.Min.Y).Mul(view.tilePixels)).
			Add(image.Pt(view.tilePixels/2, view.tilePixels/2))
		if got, ok := view.hit(1+point.X/8, 1+point.Y/16); !ok || got != focus {
			t.Fatalf("pointer reached %v rather than the visual focus %v at %v", got, focus, pixels)
		}
		for _, control := range b.hitButtons {
			pt := control.box.Min.Add(control.box.Size().Div(2))
			if _, ok := view.hit(1+pt.X/8, 1+pt.Y/16); ok {
				t.Fatalf("control %c overlapped the battle input at %v", control.key, pixels)
			}
		}
	}
}

func TestAmbushArtDistinguishesTerrainAndDefeatedRunners(t *testing.T) {
	assets, err := loadAmbushArt(artwork{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tile := range []expedition.Tile{{Kind: expedition.Floor}, {Kind: expedition.Boards, Cover: true}, {Kind: expedition.Wall}} {
		frames := map[string]bool{}
		for y := 1; y <= expedition.Height; y++ {
			for x := 1; x <= expedition.Width; x++ {
				p := expedition.Point{X: x, Y: y}
				name := ambushTerrainFrame(p, tile)
				frames[name] = true
				if _, found := assets.signature.cells[name]; !found {
					t.Fatalf("ambush terrain frame %q is missing", name)
				}
			}
		}
		if len(frames) != 4 {
			t.Fatalf("terrain %s uses %d appearances, want 4", tile.Kind, len(frames))
		}
	}
	seen := map[image.Rectangle]bool{}
	for _, id := range []string{"brush-runner", "ridge-runner"} {
		for _, hp := range []int{6, 0} {
			actor := expedition.Actor{ID: id, Team: expedition.Foes, HP: hp, MaxHP: 6}
			sprite := ambushActorSprite(assets.runners, actor)
			if sprite == nil || seen[sprite.Bounds()] {
				t.Fatalf("%s at %d HP recycled an ambush sprite", id, hp)
			}
			seen[sprite.Bounds()] = true
		}
	}
}

func TestTacticalFogAndAmbushEdgesFollowObservedGround(t *testing.T) {
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	assets, err := loadAmbushArt(base)
	if err != nil {
		t.Fatal(err)
	}
	scene := world.WestgateScene{Site: expedition.AmbushSite, Tiles: make([][]expedition.Tile, expedition.Height)}
	for row := range scene.Tiles {
		scene.Tiles[row] = make([]expedition.Tile, expedition.Width)
	}
	scene.Tiles[0][0] = expedition.Tile{Kind: expedition.Floor}
	scene.Tiles[0][1] = expedition.Tile{Kind: expedition.Wall}
	scene.Tiles[1][0] = expedition.Tile{Kind: expedition.Boards, Cover: true, Remembered: true}
	scene.Tiles[1][1] = expedition.Tile{Kind: expedition.Floor}

	full := image.Rect(1, 1, 5, 4)
	field := assets.scene(scene, full, nil)
	shifted := assets.scene(scene, image.Rect(2, 1, 5, 4), nil)
	for y := 0; y < field.Bounds().Dy(); y++ {
		for x := 0; x < shifted.Bounds().Dx(); x++ {
			if shifted.RGBAAt(x, y) != field.RGBAAt(x+tileSize, y) {
				t.Fatalf("the tactical art shifted with the camera at %v", image.Pt(x, y))
			}
		}
	}
	for mid := 9; mid < tileSize-9; mid++ {
		if field.RGBAAt(tileSize-1, mid) != field.RGBAAt(tileSize, mid) {
			t.Fatalf("grass and woodland have a hard seam at row %d", mid)
		}
		if field.RGBAAt(mid, tileSize-1) != field.RGBAAt(mid, tileSize) {
			t.Fatalf("observed and remembered ground have a hard seam at column %d", mid)
		}
	}
	fogShades := make(map[color.RGBA]bool)
	for y := 0; y < field.Bounds().Dy(); y++ {
		for x := 2 * tileSize; x < field.Bounds().Dx(); x++ {
			c := field.RGBAAt(x, y)
			if c.A != 255 || c.R != c.G || c.R != c.B {
				t.Fatalf("unknown square exposed terrain at %v: %v", image.Pt(x, y), c)
			}
			fogShades[c] = true
		}
	}
	if len(fogShades) < 8 {
		t.Fatal("unknown squares lost their cloud texture")
	}
	knownEdge := field.RGBAAt(2*tileSize-1, 16)
	center := field.RGBAAt(tileSize+16, 16)
	if knownEdge == center {
		t.Fatal("the fog did not fade into the edge of observed woodland")
	}

	scene.Site = expedition.TannerySite
	tannery, err := loadSignatureArt(base, scene.Site)
	if err != nil {
		t.Fatal(err)
	}
	if other := tannery.scene(scene, full, nil); other.RGBAAt(2*tileSize, 16) != field.RGBAAt(2*tileSize, 16) {
		t.Fatal("the tactical fog was limited to roadside ambushes")
	}
}
