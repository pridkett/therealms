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
			for _, d := range steps {
				if stepCost(s, a.At, add(a.At, d)) > 0 {
					free++
				}
			}
			if free > 0 {
				total += count + 1 + min(free, 2)
			}
		}
		return total
	}
	current := score()
	for i := count - 1; i >= 0 && current < count*(count+3); i-- {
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
