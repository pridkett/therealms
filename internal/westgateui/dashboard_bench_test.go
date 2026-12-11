package westgateui

import (
	"image"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func BenchmarkTacticalHover(b *testing.B) {
	assets, err := loadAmbushArt(artwork{})
	if err != nil {
		b.Fatal(err)
	}
	state, err := expedition.NewSignature(expedition.AmbushSite, expedition.SignatureNorth, nil, 1, 20)
	if err != nil {
		b.Fatal(err)
	}
	scene := world.WestgateScene{Site: expedition.AmbushSite, Title: "Roadside ambush", Actors: state.VisibleActors(),
		Active: state.Active, Round: state.Round, Initiative: state.VisibleInitiative()}
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			row = append(row, state.ObservedTile(expedition.Point{X: x, Y: y}))
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	focus := sceneFocus(scene)
	pixels := image.Pt(2400, 1400)
	geom := door.Geometry{Cells: image.Pt(pixels.X/10, pixels.Y/20), Pixels: pixels}
	view := arrangeTactical(geom, image.Rectangle{}, focus, false)
	board := &board{data: scene, layout: view, focus: focus, assets: assets}
	board.background = board.assets.sceneAt(scene, view.camera, nil, view.tilePixels)
	for b.Loop() {
		frame := board.renderTactical()
		board.paintDashboard(frame, board.readout())
	}
}
