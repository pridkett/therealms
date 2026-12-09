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
