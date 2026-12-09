// Package travel defines the passable world hexes around the first expedition.
package travel

import (
	"errors"
	"slices"
)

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

var directions = [...]Hex{{Q: 1}, {Q: 1, R: -1}, {R: -1}, {Q: -1}, {Q: -1, R: 1}, {R: 1}}

func Landmarks() []Landmark {
	return slices.Clone(nearby[:])
}

func At(at Hex) (Landmark, bool) {
	for _, landmark := range nearby {
		if landmark.At == at {
			return landmark, true
		}
	}
	return Landmark{}, false
}

func Neighbors(at Hex) []Landmark {
	var routes []Landmark
	for _, dir := range directions {
		if tile, ok := At(Hex{Q: at.Q + dir.Q, R: at.R + dir.R}); ok {
			routes = append(routes, tile)
		}
	}
	return routes
}

func CanMove(from, to Hex) bool {
	return slices.ContainsFunc(Neighbors(from), func(near Landmark) bool { return near.At == to })
}

// Distance quotes the shortest passable path across the known starting region.
func Distance(from, to Hex) (int, error) {
	if _, ok := At(from); !ok {
		return 0, ErrBlocked
	}
	queue := []Hex{from}
	distance := map[Hex]int{from: 0}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == to {
			return distance[current], nil
		}
		for _, near := range Neighbors(current) {
			if _, seen := distance[near.At]; !seen {
				distance[near.At] = distance[current] + 1
				queue = append(queue, near.At)
			}
		}
	}
	return 0, ErrBlocked
}
