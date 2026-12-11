package lobby

import (
	"image"
	"testing"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func BenchmarkPaintOverland(b *testing.B) {
	view := world.TravelView{
		Location:  world.Location{Hex: travel.Landmark{At: travel.Home, Name: "Home"}},
		Neighbors: []travel.Landmark{{At: travel.Hex{Q: 1}, Name: "Causeway", Cost: 2}},
		Rules:     world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}, Remaining: 96,
	}
	var tiles []frontier.Tile
	for q := -8; q <= 8; q++ {
		for r := -8; r <= 8; r++ {
			tiles = append(tiles, frontier.Tile{At: travel.Hex{Q: q, R: r}, Terrain: "plains", Passable: true})
		}
	}
	chart := newOverlandMap(view, screen.Menu{Title: "Map", Items: []screen.Item{{Key: '1', Label: "Causeway"}}}, tiles, "")
	atlas, err := loadRegionalAtlas()
	if err != nil {
		b.Fatal(err)
	}
	for _, scale := range []overlandScale{overlandLocal, overlandSurveyed} {
		b.Run(map[overlandScale]string{overlandLocal: "local", overlandSurveyed: "surveyed"}[scale], func(b *testing.B) {
			for i := 0; b.Loop(); i++ {
				paintOverland(image.Pt(2400, 1400), atlas, chart, overlandCursor{hex: travel.Hex{Q: i % 3}, focused: true, scale: scale})
			}
		})
	}
}
