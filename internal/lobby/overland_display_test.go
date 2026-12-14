package lobby

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestChartTilesReuseVisitedTerrain(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	v := screen.CanvasViewport{Cells: image.Pt(80, 25), Pixels: image.Pt(800, 500)}
	term := kittytest.New(80, 25, image.Pt(10, 20))
	var tiles chartTiles
	show := func(q, left int) string {
		t.Helper()
		at := travel.Hex{Q: q}
		view := world.TravelView{
			Location: world.Location{Hex: travel.Landmark{At: at, Name: "Causeway"}},
			Rules:    world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}, Remaining: left,
		}
		chart := newOverlandMap(view, screen.Menu{Title: "Westgate overland map"}, []frontier.Tile{
			{At: travel.Home, Terrain: "farmland", Road: true, Passable: true},
			{At: travel.Hex{Q: 1}, Terrain: "plains", Road: true, Passable: true},
			{At: travel.Hex{Q: 2}, Terrain: "plains", Road: true, Passable: true},
		}, "")
		frame := paintOverland(v.Pixels, atlas, chart, overlandCursor{hex: at, focused: true})
		// A text-mode update clears a row of otherwise unchanged artwork.
		wire, err := tiles.present(v, frame, "\x1b[2;1H\x1b[KCauseway")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(wire, "a=p,") != len(tiles.visible) || strings.LastIndex(wire, "a=d,") > strings.Index(wire, "a=p,") {
			t.Fatal("fractional CSS cells need all placements after removals")
		}
		term.Write(wire)
		checkChartPixels(t, term, frame)
		return wire
	}
	cold := show(1, 96)
	next := show(2, 94)
	back := show(1, 92)
	if len(next) >= len(cold) || len(back) > len(cold)/5 {
		t.Fatalf("chart bytes: cold %d, next %d, return %d", len(cold), len(next), len(back))
	}
	repeat := show(1, 92)
	if strings.Contains(repeat, "a=t,") || !strings.Contains(repeat, "a=p,") {
		t.Fatal("a text refresh must restore the affected placements without uploading art")
	}
	term.Write(tiles.reset())
	if tiles.bank.Stored() != 0 || !kittytest.Uploaded(show(1, 92)) {
		t.Fatal("redraw must discard the previous bank and send a fresh chart")
	}
}

func TestChartTilesEvictOnlyHiddenArt(t *testing.T) {
	v := screen.CanvasViewport{Cells: image.Pt(80, 25), Pixels: image.Pt(800, 500)}
	term := kittytest.New(80, 25, image.Pt(10, 20))
	var tiles chartTiles
	evicted := false
	for i := range 14 {
		art := image.NewNRGBA(image.Rectangle{Max: v.Pixels})
		// Change most of each frame while leaving one strip pinned.
		for y := 0; y < v.Pixels.Y; y++ {
			for x := 0; x < v.Pixels.X; x++ {
				off := art.PixOffset(x, y)
				art.Pix[off] = byte(x / 8)
				art.Pix[off+1] = byte(y / 8)
				if y >= 80 {
					art.Pix[off+2] = byte(i)
				}
				art.Pix[off+3] = 255
			}
		}
		frame := overlandFrame{founderFrame: founderFrame{Image: art}, chart: image.Rect(20, 60, 500, 430)}
		wire, err := tiles.present(v, frame, "")
		if err != nil {
			t.Fatal(err)
		}
		if tiles.bank.Stored() > tiles.bank.Limit {
			t.Fatalf("bank holds %d bytes", tiles.bank.Stored())
		}
		evicted = evicted || strings.Contains(wire, "d=I")
		term.Write(wire)
		checkChartPixels(t, term, frame)
	}
	if !evicted {
		t.Fatal("test did not exhaust bank")
	}
}

func checkChartPixels(t *testing.T, term *kittytest.Screen, frame overlandFrame) {
	t.Helper()
	if term.Errors() != 0 {
		t.Fatalf("terminal rejected %d commands", term.Errors())
	}
	// The chart is fully opaque, so the premultiplied and straight-alpha
	// representations have identical bytes.
	if !bytes.Equal(term.Image().Pix, frame.Image.(*image.NRGBA).Pix) {
		t.Fatal("terminal differs from the composited chart")
	}
}
