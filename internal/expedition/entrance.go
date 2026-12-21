package expedition

// Keep the pack's formation when it leaves room to move. In a crowded
// entrance, shift a blocking hero one legal step to open a lane. Score
// each hero separately so an open front rank cannot mask a trapped rear.
func spaceEntrance(s State, count int) {
	if count < 3 {
		return
	}
	score := func() int {
		total := 0
		for _, a := range s.Actors[:count] {
			free := 0
			lane := false
			for _, d := range steps {
				next := add(a.At, d)
				if stepCost(s, a.At, next) == 0 {
					continue
				}
				free++
				if !lane && entranceLane(s, a.At, next) {
					lane = true
				}
			}
			// First avoid trapping anyone, then prefer two adjacent
			// options per hero, then open as many lanes as possible.
			if free == 0 {
				total -= (count + 1) * (count + 1)
			} else if free == 1 {
				total -= count + 1
			}
			if !lane {
				total--
			}
		}
		return total
	}
	current := score()
	for i := count - 1; i >= 0 && current < 0; i-- {
		actor := &s.Actors[i]
		from, best := actor.At, actor.At
		for _, d := range steps {
			to := add(from, d)
			tile := TileAt(s, to)
			if tile.Exit || tile.Object != "" || stepCost(s, from, to) == 0 {
				continue
			}
			actor.At = to
			if value := score(); value > current {
				best, current = to, value
			}
			actor.At = from
		}
		actor.At = best
	}
}

// Two empty squares can still form a pocket behind the front rank.
// A lane leads past the adjacent ring without using an exit.
func entranceLane(s State, from, next Point) bool {
	if TileAt(s, next).Exit {
		return false
	}
	for _, d := range steps {
		to := add(next, d)
		if distance(from, to) > 1 && !TileAt(s, to).Exit && stepCost(s, next, to) > 0 {
			return true
		}
	}
	return false
}
