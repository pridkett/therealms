package frontier

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
)

func TestEveryWorldSharesTheAuthoredGeography(t *testing.T) {
	a, b := Region{Seed: 1}, Region{Seed: 99}
	for _, at := range March.Hexes() {
		if a.At(at) != b.At(at) {
			t.Fatalf("seeds disagree inside the map at %v: %+v vs %+v", at, a.At(at), b.At(at))
		}
	}
	var bridge travel.Hex
	for _, place := range March.Places {
		if place.Name == "Harl's Bridge" {
			bridge = travel.Hex{Q: place.At[0], R: place.At[1]}
		}
	}
	if tile := a.At(bridge); tile.Landmark != "Harl's Bridge" || !tile.Road || March.River(tile.At) == 0 {
		t.Fatalf("the March road should cross the Brannock at Harl's Bridge: %+v", tile)
	}
	if got := a.At(travel.Hex{Q: -14, R: 4}).Region; got != "Ashenholt" {
		t.Fatalf("west of Westgate should be Ashenholt, got %q", got)
	}
}

func TestWildsCarryOnFromTheMapEdge(t *testing.T) {
	// Just north of the map the Whitecrown is still mountainous; just past
	// the Southmark shore it is still mostly land.
	region := Region{Seed: 7}
	high, wet := 0, 0
	for q := -20; q <= 36; q++ {
		north := travel.Hex{Q: q, R: March.Origin.Row - 1 - floorHalf(q)}
		south := travel.Hex{Q: q, R: March.Origin.Row + len(March.Terrain) - floorHalf(q)}
		if March.Contains(north) || March.Contains(south) {
			t.Fatalf("edge probe landed inside the map: %v %v", north, south)
		}
		if terrain := region.At(north).Terrain; terrain == "mountain" || terrain == "hills" {
			high++
		}
		if region.At(south).Terrain != "water" {
			wet++
		}
	}
	if high < 40 || wet < 30 {
		t.Fatalf("the wilds broke from the map edge: %d of 57 high in the north, %d land in the south", high, wet)
	}
	// Far from the map the seed decides, so two worlds differ.
	differ := 0
	for q := 300; q < 340; q++ {
		if (Region{Seed: 1}).At(travel.Hex{Q: q, R: -40}).Terrain != (Region{Seed: 2}).At(travel.Hex{Q: q, R: -40}).Terrain {
			differ++
		}
	}
	if differ == 0 {
		t.Fatal("distant wilds ignore the world seed")
	}
}

func TestParseRegionMapExplainsBadFiles(t *testing.T) {
	base := `{"schema":"realms.region-map.v1","id":"t","origin":{"q":0,"row":0},
		"terrain_key":{".":"plains"},"area_key":{},"terrain":[".."],"areas":[".."]%s}`
	for name, tc := range map[string]struct{ body, want string }{
		"river gap":    {`,"rivers":[{"name":"Gap","course":[[0,0],[1,1]]}]`, "not neighbors"},
		"unknown":      {`,"terrain":["x."]`, "unknown terrain"},
		"wrong schema": {`,"schema":"other"`, "schema"},
		"ragged areas": {`,"areas":["."]`, "not 2 columns"},
	} {
		_, err := ParseRegionMap([]byte(strings.Replace(base, "%s", tc.body, 1)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error about %q", name, err, tc.want)
		}
	}
}
