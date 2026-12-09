package armybattle

import (
	"sort"
)

// Fallback executes one ordinary tactical turn using the published withdrawal
// threshold. It uses the same validation, rolls and casualty rules as a ruler.
func Fallback(state State, withdrawPercent int) (State, error) {
	owner := state.Controller()
	if state.Assault != nil && state.Assault.Withdrawn && state.Active == Defender {
		return Apply(state, owner, Order{Action: End})
	}
	hp, full := 0, 0
	for _, p := range state.Pieces {
		if p.Owner == owner {
			hp += max(0, p.HP)
			full += p.MaxHP
		}
	}
	if full > 0 && withdrawPercent > 0 && hp*100 <= full*withdrawPercent {
		return Apply(state, owner, Order{Action: Retreat})
	}
	for _, unit := range state.Pieces {
		if unit.Owner != owner || unit.HP <= 0 {
			continue
		}
		for attempt := 0; attempt < unit.MaxAP && state.Winner == ""; attempt++ {
			current, _ := state.Piece(unit.ID)
			if current.AP == 0 || current.Casting != nil {
				break
			}
			next, ok := fallbackAction(state, current)
			if !ok {
				break
			}
			state = next
		}
	}
	if state.Winner != "" {
		return state, nil
	}
	return Apply(state, owner, Order{Action: End})
}

func fallbackAction(state State, p Piece) (State, bool) {
	var targets []Piece
	for _, other := range state.Pieces {
		if other.Side != p.Side && other.HP > 0 {
			targets = append(targets, other)
		}
	}
	if state.Assault != nil && p.Side == Attacker {
		if next, err := Apply(state, p.Owner, Order{Action: OpenGate, Actor: p.ID}); err == nil {
			return next, true
		}
		objective := state.Assault.Gate
		if state.Assault.Opened {
			objective = state.Assault.Square
		}
		if len(targets) == 0 || state.Assault.Withdrawn {
			targets = []Piece{{At: objective}}
		} else {
			targets = append(targets, Piece{At: objective})
		}
	}
	if len(targets) == 0 {
		return state, false
	}
	sort.SliceStable(targets, func(i, j int) bool {
		return distance(p.At, targets[i].At) < distance(p.At, targets[j].At)
	})
	for _, other := range targets {
		next, err := Apply(state, p.Owner, Order{Action: Attack, Actor: p.ID, Target: other.ID})
		if err == nil {
			return next, true
		}
	}
	best := targets[0].At
	for _, step := range []Point{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
		to := Point{p.At.X + step.X, p.At.Y + step.Y}
		if distance(to, best) >= distance(p.At, best) {
			continue
		}
		next, err := Apply(state, p.Owner, Order{Action: Move, Actor: p.ID, To: to})
		if err == nil {
			return next, true
		}
	}
	next, err := Apply(state, p.Owner, Order{Action: Guard, Actor: p.ID})
	return next, err == nil
}
