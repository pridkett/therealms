package frontier

import (
	"reflect"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
)

func TestSeedReplaysAndSettlementPressureExtendsTheRoad(t *testing.T) {
	valley := Region{Seed: 143}
	first := valley.Offers(nil)
	if len(first) != 2 || first[0].At == first[1].At || !reflect.DeepEqual(first, Region{Seed: 143}.Offers(nil)) {
		t.Fatalf("founding offers were not distinct and repeatable: %+v", first)
	}
	for _, offer := range first {
		if marketDistance, ok := valley.Distances(offer.At, 8)[Market]; !ok || marketDistance != offer.Market ||
			offer.Resource == "" || offer.Lead == "" {
			t.Fatalf("unviable founding choice: %+v", offer)
		}
	}
	if _, ok := valley.Distances(Westgate, 8)[Temple]; !ok {
		t.Fatal("the starting valley has no reachable temple")
	}
	if _, ok := valley.Distances(Westgate, 8)[travel.PumpHouse]; !ok {
		t.Fatal("the starting valley has no reachable expedition")
	}
	known := valley.At(travel.Hex{Q: 2, R: 4})
	var claimed []travel.Hex
	reachedFrontier := false
	for range 32 {
		options := valley.Offers(claimed)
		if len(options) != 2 {
			t.Fatalf("expansion stalled after %d towns", len(claimed))
		}
		next := options[0]
		for _, old := range claimed {
			if _, tooClose := valley.Distances(next.At, 3)[old]; tooClose {
				t.Fatalf("new offer was too close to a town: %+v", next)
			}
		}
		claimed = append(claimed, next.At)
		reachedFrontier = reachedFrontier || next.At.Q > 12
	}
	if !reachedFrontier || known != valley.At(travel.Hex{Q: 2, R: 4}) {
		t.Fatal("crowding failed to grow the region or regenerated old land")
	}
}

func TestRegionalRoadNetworkKeepsCorridorsAndRemovesTheGrid(t *testing.T) {
	region := Region{Seed: 143}
	for q := 0; q <= 36; q++ {
		if tile := region.At(travel.Hex{Q: q}); !tile.Road || !tile.Passable {
			t.Fatalf("the March road breaks at %+v", tile)
		}
	}
	for _, at := range []travel.Hex{{R: 1}, {R: 3}, Stoneford, {Q: 12, R: 1}, {Q: 12, R: 2}} {
		if tile := region.At(at); !tile.Road || !tile.Passable {
			t.Fatalf("a town or temple spur breaks at %+v", tile)
		}
	}
	for _, at := range []travel.Hex{{Q: 8, R: 4}, {Q: 4, R: 8}, {Q: 16, R: -4}, {Q: 9, R: 4}} {
		if tile := region.At(at); tile.Road || !tile.Passable {
			t.Fatalf("a former grid tile should be roadless and remain walkable: %+v", tile)
		}
	}
}

func TestBearingAndDistanceNameDirections(t *testing.T) {
	home := travel.Hex{}
	for at, want := range map[travel.Hex]string{{Q: 4}: "east", {Q: -3}: "west", {R: 2}: "south-east", {Q: -2, R: 2}: "south-west", {R: -2}: "north-west", {Q: 2, R: -2}: "north-east"} {
		if got := Bearing(home, at); got != want {
			t.Errorf("bearing to %v = %q, want %q", at, got, want)
		}
	}
	if Distance(home, travel.Hex{Q: 2, R: -2}) != 2 || Distance(home, travel.Hex{Q: 3, R: 1}) != 4 {
		t.Error("axial distance is wrong")
	}
}
