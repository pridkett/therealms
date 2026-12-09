package westgateui

import (
	"image"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestViewportPansAndMapsMouseThroughLayout(t *testing.T) {
	worldPoint := expedition.Point{X: 14, Y: 11}
	for _, size := range []image.Point{image.Pt(80, 24), image.Pt(132, 43), image.Pt(36, 14)} {
		g := door.Geometry{Cells: size, Pixels: image.Pt(size.X*8, size.Y*16)}
		v := arrange(g, image.Rectangle{}, worldPoint)
		if !image.Pt(worldPoint.X, worldPoint.Y).In(v.camera) || v.panel.Row+v.panel.Rows > size.Y-2 {
			t.Fatalf("%v viewport = %+v", size, v)
		}
		if m, ok := v.hit(v.panel.Col, v.panel.Row); !ok || m.X != v.camera.Min.X || m.Y != v.camera.Min.Y {
			t.Fatalf("top-left hit = %+v, %v", m, ok)
		}
		if m, ok := v.hit(v.panel.Col+v.panel.Cols-1, v.panel.Row+v.panel.Rows-1); !ok || m.X != v.camera.Max.X-1 || m.Y != v.camera.Max.Y-1 {
			t.Fatalf("bottom-right hit = %+v, %v", m, ok)
		}
	}
}

func TestDrawVisibleRoomAndShove(t *testing.T) {
	assets, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	state, err := expedition.New(expedition.ApproachLoading, 4, 26)
	if err != nil {
		t.Fatal(err)
	}
	scene := world.WestgateScene{Actors: state.VisibleActors(), Tiles: make([][]expedition.Tile, expedition.Height)}
	for y := range scene.Tiles {
		for x := 1; x <= expedition.Width; x++ {
			scene.Tiles[y] = append(scene.Tiles[y], expedition.TileAt(state, expedition.Point{X: x, Y: y + 1}))
		}
	}
	whole := image.Rect(1, 1, 17, 13)
	base := assets.scene(scene, whole, nil)
	scene.Threat = &expedition.Threat{Actor: "mooring-drake", At: expedition.Point{X: 7, Y: 7}}
	warning := assets.scene(scene, whole, nil)
	if base.Bounds() != image.Rect(0, 0, 512, 384) || len(warning.Pix) != len(base.Pix) {
		t.Fatal("tactical scene did not render at the native tile scale")
	}
	var changed int
	for y := 192; y < 224; y++ {
		for x := 192; x < 224; x++ {
			if base.RGBAAt(x, y) != warning.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 || base.RGBAAt(208, 208) != warning.RGBAAt(208, 208) {
		t.Fatal("threat shape was not painted on the threatened tile")
	}
}
