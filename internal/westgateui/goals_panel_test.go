package westgateui

import (
	"image"
	"os"
	"testing"

	"golang.org/x/image/font"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// orchardBoard is the Drowned Orchard part way through: the spillway open,
// one pruner safe and one waiting.
func orchardBoard(t *testing.T) *board {
	t.Helper()
	pack, err := expedition.BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	state, err := expedition.NewOrchard(pack, expedition.ApproachOrchardLower, nil, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	state.CrossingOpen = true
	for i := range state.Actors {
		if state.Actors[i].Team == expedition.Crew {
			state.Actors[i].Crew, state.Actors[i].Escaped = expedition.Safe, true
			break
		}
	}
	scene := world.WestgateScene{Site: world.OrchardSite, Title: "Drowned Orchard", Actors: state.VisibleActors(),
		Active: state.Active, Round: state.Round, Initiative: state.VisibleInitiative(), Goals: state.Goals()}
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			row = append(row, state.ObservedTile(expedition.Point{X: x, Y: y}))
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	assets, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	if assets, err = loadOrchardArt(assets); err != nil {
		t.Fatal(err)
	}
	focus := sceneFocus(scene)
	pixels := image.Pt(2400, 1400)
	geom := door.Geometry{Cells: image.Pt(pixels.X/10, pixels.Y/20), Pixels: pixels, Measured: true}
	view := arrangeTactical(geom, image.Rectangle{}, focus, false)
	view.camera = fitCamera(view.camera, siteBounds(scene), focus)
	b := &board{data: scene, layout: view, focus: focus, assets: assets}
	b.background = b.assets.sceneAt(scene, view.camera, nil, view.tilePixels)
	return b
}

func TestObjectivesShowUnderTheCombatants(t *testing.T) {
	b := orchardBoard(t)
	if len(b.data.Goals) != 2 || !b.data.Goals[0].Done {
		t.Fatalf("the orchard should have its spillway done and pruners left: %+v", b.data.Goals)
	}
	p := dashboardPainter{RGBA: image.NewRGBA(image.Rectangle{Max: b.layout.geometry.Pixels}), faces: make(map[[2]int]font.Face)}
	roster, goals := b.splitRoster(&p, b.layout.chrome.roster)
	if goals.Empty() || roster.Max.Y >= goals.Min.Y || goals.Max.Y != b.layout.chrome.roster.Max.Y {
		t.Fatalf("the objectives should sit below the combatants: %v %v", roster, goals)
	}
	img := b.paintDashboard(b.renderTactical(), b.readout())
	if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
		writePNG(t, dir+"/orchard-objectives.png", img.(*image.RGBA))
	}
	// Some gold ink in the panel: the title and the current goal's marker.
	gold := 0
	for y := goals.Min.Y; y < goals.Max.Y; y++ {
		for x := goals.Min.X; x < goals.Max.X; x++ {
			if c := img.(*image.RGBA).RGBAAt(x, y); c.R > 200 && c.G > 150 && c.B < 120 {
				gold++
			}
		}
	}
	if gold < 50 {
		t.Fatalf("the objectives panel looks empty (%d gold pixels)", gold)
	}
	for _, a := range b.data.Actors {
		if a.Team == expedition.Crew && a.Crew == expedition.Waiting {
			if s := combatantStatus(a); s != "Waiting for an escort" {
				t.Fatalf("a waiting pruner should say so: %q", s)
			}
		}
	}
}
