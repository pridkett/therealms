package westgateui

import (
	"image"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
)

// The battle map must fill its well on one axis at every density. A measured
// high-density terminal once capped tiles at 64 pixels, so the map shrank
// into a wide border after the cell-size reply replaced the 8x16 estimate.
func TestTacticalMapFillsItsWellAtEveryDensity(t *testing.T) {
	focus := expedition.Point{X: 8, Y: 6}
	for _, g := range []door.Geometry{
		{Cells: image.Pt(200, 60), Pixels: image.Pt(1600, 960)},
		{Cells: image.Pt(200, 60), Pixels: image.Pt(3600, 2160), Measured: true},
		{Cells: image.Pt(240, 70), Pixels: image.Pt(5280, 3080), Measured: true},
		{Cells: image.Pt(80, 24), Pixels: image.Pt(640, 384)},
	} {
		v := arrangeTactical(g, image.Rectangle{}, focus, false)
		if !v.decorated() {
			t.Fatalf("%v did not use the tactical dashboard", g.Pixels)
		}
		room := v.chrome.mapWell.Inset(battleUnits(g.Pixels, 7))
		if !v.mapPixels.In(room) {
			t.Fatalf("map %v escaped its well %v at %v", v.mapPixels, room, g.Pixels)
		}
		across, down := v.camera.Dx(), v.camera.Dy()
		slackX, slackY := room.Dx()-v.mapPixels.Dx(), room.Dy()-v.mapPixels.Dy()
		if slackX >= across && slackY >= down {
			t.Fatalf("map %v leaves a border on both axes of %v at %v (tile %d)",
				v.mapPixels.Size(), room.Size(), g.Pixels, v.tilePixels)
		}
	}
}

func TestCompactMapFillsItsPanelAtEveryDensity(t *testing.T) {
	focus := expedition.Point{X: 8, Y: 6}
	for _, g := range []door.Geometry{
		{Cells: image.Pt(58, 30), Pixels: image.Pt(464, 480)},
		{Cells: image.Pt(58, 30), Pixels: image.Pt(2320, 2400), Measured: true},
	} {
		v := arrangeView(g, image.Rectangle{}, focus, false)
		cols, rows := g.Cells.X, g.Cells.Y-4
		if v.panel.Cols < cols-1 && v.panel.Rows < rows-1 {
			t.Fatalf("map panel %+v leaves a border on both axes of %dx%d at %v", v.panel, cols, rows, g.Pixels)
		}
	}
}
