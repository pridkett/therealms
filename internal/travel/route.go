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
}

var (
	Home       = Hex{}
	PumpHouse  = Hex{Q: 3}
	ErrBlocked = errors.New("that hex does not connect by passable ground")
)

var nearby = [...]Landmark{
	{Home, "home", "Home town", "town"},
	{Hex{Q: 1}, "causeway", "Old causeway", "road"},
	{Hex{Q: 2}, "river-bend", "River bend", "river"},
	{PumpHouse, "pump-house-grounds", "Westgate grounds", "road"},
	{Hex{Q: 1, R: -1}, "meadow", "Upper meadow", "grass"},
	{Hex{Q: 2, R: -1}, "reedbank", "Reedbank", "wetland"},
}

func At(at Hex) (Landmark, bool) {
	for _, landmark := range nearby {
		if landmark.At == at {
			return landmark, true
		}
	}
	return Landmark{}, false
}
