// Package travel defines world coordinates and the authored Westgate landmarks.
package travel

import "errors"

type Hex struct {
	Q int `json:"q"`
	R int `json:"r"`
}

type Landmark struct {
	At      Hex    `json:"at"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Terrain string `json:"terrain"`
	Cost    int    `json:"cost,omitempty"` // Present in adjacent travel quotes.
}

var (
	Home       = Hex{}
	PumpHouse  = Hex{Q: 3}
	ErrBlocked = errors.New("that hex does not connect by passable ground")
)

var nearby = [...]Landmark{
	{At: Home, ID: "home", Name: "Home town", Terrain: "town"},
	{At: Hex{Q: 1}, ID: "causeway", Name: "Old causeway", Terrain: "road"},
	{At: Hex{Q: 2}, ID: "river-bend", Name: "River bend", Terrain: "river"},
	{At: PumpHouse, ID: "pump-house-grounds", Name: "Westgate grounds", Terrain: "road"},
	{At: Hex{Q: 1, R: -1}, ID: "meadow", Name: "Upper meadow", Terrain: "grass"},
	{At: Hex{Q: 2, R: -1}, ID: "reedbank", Name: "Reedbank", Terrain: "wetland"},
}

func At(at Hex) (Landmark, bool) {
	for _, landmark := range nearby {
		if landmark.At == at {
			return landmark, true
		}
	}
	return Landmark{}, false
}

// Nearby lists the authored landmarks around Westgate.
func Nearby() []Landmark { return nearby[:] }
