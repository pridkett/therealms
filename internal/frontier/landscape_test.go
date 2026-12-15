package frontier

import (
	"math/bits"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
)

func TestRiversRunUnbrokenFromSourceToWater(t *testing.T) {
	region := Region{Seed: 143}
	for _, river := range March.Rivers {
		if len(river.Course) < 3 {
			t.Fatalf("%s is too short: %v", river.Name, river.Course)
		}
		for i, at := range river.Course {
			hex := travel.Hex{Q: at[0], R: at[1]}
			edges := region.Landscape(region.At(hex)).River
			if i > 0 && i < len(river.Course)-1 && bits.OnesCount8(edges) < 2 {
				t.Fatalf("%s breaks at %v: %06b", river.Name, hex, edges)
			}
			if i < len(river.Course)-1 && river.Name != "Lowan" && !region.At(hex).Passable {
				t.Fatalf("%s runs through impassable ground at %v", river.Name, hex)
			}
		}
		end := river.Course[len(river.Course)-1]
		if tile := region.At(travel.Hex{Q: end[0], R: end[1]}); tile.Terrain != "water" {
			t.Fatalf("%s ends on %s at %v, not in a lake or the sea", river.Name, tile.Terrain, end)
		}
	}
	// The Wend keeps the course the Westgate valley has always had.
	for _, at := range []travel.Hex{{Q: 2, R: -10}, {Q: 2, R: -1}, {Q: 2}, {Q: 4, R: 1}, {Q: 16, R: 10}} {
		if March.River(at) == 0 {
			t.Fatalf("the Wend no longer passes %v", at)
		}
	}
	if tile := region.At(travel.Hex{Q: 2}); !tile.Passable || !tile.Road {
		t.Fatalf("the channel changed the traveled River Bend crossing: %+v", tile)
	}
}
