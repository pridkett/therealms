package frontier

import (
	"container/heap"
	"slices"

	"github.com/pridkett/therealms/internal/travel"
)

// TravelCost prices a single step by the terrain being entered. A road only
// discounts the step when both tiles have a road, as on the regional chart.
// The maximum is the realm's configured movement units per hex.
func TravelCost(maximum int, from, to Tile) int {
	if !to.Passable || maximum < 1 {
		return 0
	}
	percent := 100
	switch to.Terrain {
	case "plains", "grass", "meadow", "farmland", "road", "town":
		percent = 50
	case "woods", "forest":
		percent = 60
	case "hills":
		percent = 75
	}
	hundredths := maximum * percent
	units := (hundredths + 99) / 100
	if from.Road && to.Road {
		return (units + 2) / 3
	}
	return units
}

// CheapestRoute finds the lowest-cost route through the caller's bounded
// graph. A step with a nonpositive cost is unavailable. The returned path
// omits the starting hex and includes the goal.
func CheapestRoute(from, goal travel.Hex, stepCost func(from, to travel.Hex) int) ([]travel.Hex, int, bool) {
	costs := map[travel.Hex]int{from: 0}
	previous := map[travel.Hex]travel.Hex{}
	queue := routeHeap{{at: from}}
	for len(queue) > 0 {
		current := heap.Pop(&queue).(routeNode)
		if current.cost != costs[current.at] {
			continue
		}
		if current.at == goal {
			var path []travel.Hex
			for at := goal; at != from; at = previous[at] {
				path = append(path, at)
			}
			slices.Reverse(path)
			return path, current.cost, true
		}
		for _, next := range Neighborhood(current.at) {
			price := stepCost(current.at, next)
			if price <= 0 {
				continue
			}
			cost := current.cost + price
			if old, known := costs[next]; known && old <= cost {
				continue
			}
			costs[next] = cost
			previous[next] = current.at
			heap.Push(&queue, routeNode{at: next, cost: cost})
		}
	}
	return nil, 0, false
}

type routeNode struct {
	at   travel.Hex
	cost int
}

type routeHeap []routeNode

func (h routeHeap) Len() int { return len(h) }
func (h routeHeap) Less(i, j int) bool {
	a, b := h[i], h[j]
	if a.cost != b.cost {
		return a.cost < b.cost
	}
	if a.at.Q != b.at.Q {
		return a.at.Q < b.at.Q
	}
	return a.at.R < b.at.R
}
func (h routeHeap) Swap(i, j int)   { h[i], h[j] = h[j], h[i] }
func (h *routeHeap) Push(value any) { *h = append(*h, value.(routeNode)) }
func (h *routeHeap) Pop() any {
	items := *h
	last := items[len(items)-1]
	*h = items[:len(items)-1]
	return last
}

// RoadRoute follows roads from one hex to another by the fewest steps and
// returns the path without the starting hex. It searches at most limit steps.
func (r Region) RoadRoute(from, to travel.Hex, limit int) ([]travel.Hex, bool) {
	previous := map[travel.Hex]travel.Hex{from: from}
	frontier := []travel.Hex{from}
	for steps := 0; steps < limit && len(frontier) > 0; steps++ {
		var next []travel.Hex
		for _, at := range frontier {
			for _, near := range Neighborhood(at) {
				if _, seen := previous[near]; seen {
					continue
				}
				if tile := r.At(near); !tile.Road || !tile.Passable {
					continue
				}
				previous[near] = at
				if near == to {
					var path []travel.Hex
					for step := to; step != from; step = previous[step] {
						path = append(path, step)
					}
					slices.Reverse(path)
					return path, true
				}
				next = append(next, near)
			}
		}
		frontier = next
	}
	return nil, false
}
