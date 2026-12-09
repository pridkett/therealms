package frontier

import (
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
)

func TestTerrainTravelCost(t *testing.T) {
	for _, tt := range []struct {
		name, terrain string
		maximum       int
		fromRoad      bool
		toRoad        bool
		passable      bool
		want          int
	}{
		{"open plains", "plains", 12, false, false, true, 6},
		{"connected plains road", "plains", 12, true, true, true, 2},
		{"road not connected", "plains", 12, false, true, true, 6},
		{"woods", "woods", 12, false, false, true, 8},
		{"hill", "hills", 12, false, false, true, 9},
		{"swamp", "wetland", 12, true, false, true, 12},
		{"mountain road", "mountain", 12, true, true, true, 4},
		{"blocked mountain", "mountain", 12, true, true, false, 0},
		{"round scaled prices up", "woods", 9, false, false, true, 6},
		{"positive minimum", "plains", 1, true, true, true, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from := Tile{Road: tt.fromRoad, Passable: true, Terrain: "plains"}
			to := Tile{Road: tt.toRoad, Passable: tt.passable, Terrain: tt.terrain}
			if got := TravelCost(tt.maximum, from, to); got != tt.want {
				t.Fatalf("price = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCheapestRoutePrefersLongerRoadToShortSwamp(t *testing.T) {
	start := travel.Hex{}
	swamp := travel.Hex{Q: 1}
	turn := travel.Hex{Q: 1, R: -1}
	road := travel.Hex{Q: 2, R: -1}
	goal := travel.Hex{Q: 2}
	tiles := map[travel.Hex]Tile{
		start: {Terrain: "plains", Passable: true, Road: true},
		swamp: {Terrain: "wetland", Passable: true},
		turn:  {Terrain: "plains", Passable: true, Road: true},
		road:  {Terrain: "plains", Passable: true, Road: true},
		goal:  {Terrain: "plains", Passable: true, Road: true},
	}
	price := func(from, to travel.Hex) int { return TravelCost(12, tiles[from], tiles[to]) }
	path, cost, ok := CheapestRoute(start, goal, price)
	if !ok || cost != 6 || !slices.Equal(path, []travel.Hex{turn, road, goal}) {
		t.Fatalf("route = %v at %d, reachable %t", path, cost, ok)
	}
	if _, _, ok := CheapestRoute(start, travel.Hex{Q: 3}, price); ok {
		t.Fatal("unsurveyed goal was reachable")
	}
	if path, cost, ok := CheapestRoute(start, start, price); !ok || cost != 0 || len(path) != 0 {
		t.Fatalf("current hex route = %v at %d, reachable %t", path, cost, ok)
	}
}
