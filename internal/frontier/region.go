// Package frontier generates the shared founding valley from a stable seed.
package frontier

import (
	"fmt"
	"math"
	"slices"

	"github.com/pridkett/therealms/internal/travel"
)

type Tile struct {
	At        travel.Hex `json:"at"`
	Terrain   string     `json:"terrain"`
	Passable  bool       `json:"passable"`
	Water     bool       `json:"fresh_water,omitempty"`
	Road      bool       `json:"road,omitempty"`
	Service   string     `json:"service,omitempty"`
	Resource  string     `json:"resource,omitempty"`
	Landmark  string     `json:"landmark,omitempty"`
	Memo      string     `json:"memo,omitempty"`
	Region    string     `json:"region,omitempty"`
	Landscape *Landscape `json:"landscape,omitempty"`
}

type Offer struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	At       travel.Hex `json:"at"`
	Terrain  string     `json:"terrain"`
	Resource string     `json:"resource"`
	Lead     string     `json:"lead"`
	Market   int        `json:"market_distance"`
}

type Region struct {
	Seed uint64
}

// HubSpacing is how far apart the market hubs on the east road stand. Hub n
// (n >= 2) is March Market n at (HubSpacing*(n-1), 0), with its temple at
// r = HubTempleR, six hexes north, at the end of a short spur.
const (
	HubSpacing = 48
	HubTempleR = -6
)

// IsHub reports whether q is the column of a road hub past the Old March
// Market.
func IsHub(q int) bool { return q >= HubSpacing && q%HubSpacing == 0 }

var (
	Market    = travel.Hex{Q: 18, R: -4}
	Temple    = travel.Hex{Q: -10, R: 18}
	Westgate  = travel.Hex{}
	Stoneford = travel.Hex{Q: 6, R: 14}
	signposts = map[travel.Hex]Tile{
		Market:           {Service: "market", Landmark: "Old March Market", Road: true, Terrain: "farmland"},
		Temple:           {Service: "temple", Landmark: "Lantern Abbey", Road: true, Terrain: "farmland"},
		Westgate:         {Landmark: "Westgate Ford", Road: true, Terrain: "farmland", Resource: "stone", Water: true},
		Stoneford:        {Landmark: "Stoneford Rise", Road: true, Terrain: "farmland", Resource: "grain", Water: true},
		travel.PumpHouse: {Landmark: "Westgate Pump House", Road: true, Terrain: "wetland", Memo: "The stopped winch has flooded the crossing."},
	}
	steps = [...]travel.Hex{{Q: 1}, {Q: 1, R: -1}, {R: -1}, {Q: -1}, {Q: -1, R: 1}, {R: 1}}
)

func (r Region) At(at travel.Hex) Tile {
	if place, ok := signposts[at]; ok {
		place.At, place.Passable, place.Region = at, true, March.Area(at)
		return place
	}
	// The east road grows a chain of market and temple hubs on fixed coordinates.
	if IsHub(at.Q) && (at.R == 0 || at.R == HubTempleR) {
		if at.R == 0 {
			return Tile{At: at, Terrain: "farmland", Passable: true, Road: true, Service: "market",
				Landmark: fmt.Sprintf("March Market %d", at.Q/HubSpacing+1), Region: March.Area(at)}
		}
		return Tile{At: at, Terrain: "farmland", Passable: true, Road: true, Service: "temple",
			Landmark: fmt.Sprintf("March Temple %d", at.Q/HubSpacing+1), Region: March.Area(at)}
	}
	if known, ok := travel.At(at); ok {
		terrain := known.Terrain
		if terrain == "road" || terrain == "river" {
			terrain = "plains"
		}
		return Tile{At: at, Passable: true, Terrain: terrain, Road: true, Landmark: known.Name,
			Water: March.River(at) != 0, Region: March.Area(at)}
	}
	tile, authored := March.tile(at)
	if !authored {
		tile = r.wilds(at)
	}
	if establishedRoad(at) {
		// Roads keep their hexes walkable wherever the ground would block them.
		tile.Road = true
		if !tile.Passable {
			tile.Terrain, tile.Passable, tile.Resource = "plains", true, ""
		}
	}
	return tile
}

// Roads inside the region map are drawn by hand. Past its eastern edge the
// March road carries on along r = 0, and every road hub has a spur to its
// temple.
func establishedRoad(at travel.Hex) bool {
	if IsHub(at.Q) && at.R*HubTempleR > 0 && abs(at.R) < abs(HubTempleR) {
		return true
	}
	if March.Contains(at) {
		return March.Road(at)
	}
	return at.R == 0 && at.Q > 0
}

func (r Region) value(at travel.Hex) uint64 {
	value := r.Seed ^ uint64(int64(at.Q))*0x9e3779b97f4a7c15 ^ uint64(int64(at.R))*0xd1b54a32d192ed03
	value = (value ^ (value >> 30)) * 0xbf58476d1ce4e5b9
	value = (value ^ (value >> 27)) * 0x94d049bb133111eb
	return value ^ (value >> 31)
}

// Neighborhood returns the facing order used by the regional atlas.
func Neighborhood(at travel.Hex) []travel.Hex {
	out := make([]travel.Hex, 0, len(steps))
	for _, direction := range steps {
		out = append(out, travel.Hex{Q: at.Q + direction.Q, R: at.R + direction.R})
	}
	return out
}

func (r Region) Adjacent(from, to travel.Hex) bool {
	return slices.Contains(Neighborhood(from), to) && r.At(to).Passable
}

// Distances walks the generated road and terrain graph to a bounded radius.
func (r Region) Distances(from travel.Hex, limit int) map[travel.Hex]int {
	distance := map[travel.Hex]int{from: 0}
	queue := []travel.Hex{from}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if distance[at] == limit {
			continue
		}
		for _, next := range Neighborhood(at) {
			if _, seen := distance[next]; !seen && r.At(next).Passable {
				distance[next] = distance[at] + 1
				queue = append(queue, next)
			}
		}
	}
	return distance
}

func (r Region) validOffer(at travel.Hex, marketDistance int, claimed []travel.Hex) (Offer, bool) {
	tile := r.At(at)
	if tile.Service != "" || tile.Terrain != "farmland" || at == travel.PumpHouse ||
		(!tile.Water && !slices.ContainsFunc(Neighborhood(at), func(near travel.Hex) bool { return r.At(near).Water })) {
		return Offer{}, false
	}
	nearby := r.Distances(at, 3)
	for _, occupied := range claimed {
		if _, tooClose := nearby[occupied]; tooClose {
			return Offer{}, false
		}
	}
	resource := tile.Resource
	if resource == "" || resource == "grain" && at != Westgate && at != Stoneford {
		resource = ""
		for _, near := range Neighborhood(at) {
			found := r.At(near).Resource
			if found == "stone" || found == "timber" {
				resource = found
				break
			}
		}
	}
	if resource == "" {
		return Offer{}, false
	}
	offer := Offer{
		ID: fmt.Sprintf("frontier-%d-%d", at.Q, at.R), Name: fmt.Sprintf("Marchstead (%d,%d)", at.Q, at.R), At: at,
		Terrain: tile.Terrain, Resource: resource, Market: marketDistance,
		Lead: "The old road carries tracks east toward the market.",
	}
	switch at {
	case Westgate:
		offer.ID, offer.Name = "westgate-ford", "Westgate Ford"
		offer.Lead = "Laid-up wagons point toward the old pump house."
	case Stoneford:
		offer.ID, offer.Name = "stoneford-rise", "Stoneford Rise"
		offer.Lead = "The river road passes a disused quarry."
	}
	return offer, true
}

// OutpostOffer tests generation and spacing independently of discovery.
func (r Region) OutpostOffer(at travel.Hex, claimed []travel.Hex) (Offer, bool) {
	return r.validOffer(at, 0, claimed)
}

func (r Region) Offers(claimed []travel.Hex) []Offer {
	var top []Offer
	seen := make(map[travel.Hex]bool)
	// Each committed town can close a finite neighborhood. Search adjoining
	// road hubs in order and keep their seeds and coordinates stable.
	for index := 0; len(top) < 2 && index <= len(claimed)+4; index++ {
		hub := Market
		if index > 0 {
			hub = travel.Hex{Q: index * HubSpacing}
		}
		var offers []Offer
		for at, marketDistance := range r.Distances(hub, 32) {
			if !seen[at] {
				if candidate, ok := r.validOffer(at, marketDistance, claimed); ok {
					offers = append(offers, candidate)
				}
			}
		}
		slices.SortFunc(offers, func(a, b Offer) int {
			rank := func(offer Offer) int {
				switch offer.At {
				case Westgate:
					return 0
				case Stoneford:
					return 1
				default:
					return offer.Market + 2
				}
			}
			if rank(a) != rank(b) {
				return rank(a) - rank(b)
			}
			if a.At.Q != b.At.Q {
				return a.At.Q - b.At.Q
			}
			return a.At.R - b.At.R
		})
		for _, offer := range offers {
			if len(top) == 2 {
				break
			}
			top = append(top, offer)
			seen[offer.At] = true
		}
	}
	return top
}

// Distance counts the hexes between two places.
func Distance(a, b travel.Hex) int {
	dq, dr := a.Q-b.Q, a.R-b.R
	return (abs(dq) + abs(dr) + abs(dq+dr)) / 2
}

// Bearing is the compass direction from one hex to another, as a word such
// as "east" or "south-west". Axial q runs east and r runs south-east.
func Bearing(from, to travel.Hex) string {
	dq, dr := float64(to.Q-from.Q), float64(to.R-from.R)
	x, y := dq+dr/2, dr*0.8660254
	if x == 0 && y == 0 {
		return ""
	}
	names := [...]string{"east", "south-east", "south", "south-west", "west", "north-west", "north", "north-east"}
	angle := math.Atan2(y, x)
	index := int(math.Round(angle/(math.Pi/4))+8) % 8
	return names[index]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
