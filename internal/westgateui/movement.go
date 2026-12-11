package westgateui

import (
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// stepDuration is how long a figure rests on each square of its route while
// a receipt's moves play back.
const stepDuration = 110 * time.Millisecond

type moveStep struct {
	actor string
	from  expedition.Point // where the figure stands when the step begins
	at    expedition.Point
	start time.Duration // from the start of the playback
}

// glide is a step in progress: the figure is part way from one square to
// the next.
type glide struct {
	actor    string
	from, to expedition.Point
	progress float64 // 0 at from, approaching 1 at to
}

// movePlayback walks figures across the board one square at a time instead
// of showing them only at their final squares.
type movePlayback struct {
	origin  map[string]expedition.Point
	leaving map[string]expedition.Actor
	steps   []moveStep
	last    map[string]int
	started time.Time
	length  time.Duration // when the last slot ends
}

func newMovePlayback(before []expedition.Actor, after world.WestgateScene, events []expedition.Event) *movePlayback {
	p := &movePlayback{origin: make(map[string]expedition.Point), last: make(map[string]int),
		leaving: make(map[string]expedition.Actor)}
	for _, event := range events {
		if event.Kind != "move" || event.Actor == "" {
			continue
		}
		known := slices.IndexFunc(before, func(a expedition.Actor) bool { return a.ID == event.Actor })
		if !slices.ContainsFunc(after.Actors, func(a expedition.Actor) bool { return a.ID == event.Actor }) {
			// A figure that walked out of the door is gone from the new
			// scene, but it should still be seen walking there.
			if known < 0 {
				continue
			}
			p.leaving[event.Actor] = before[known]
		}
		if _, seen := p.last[event.Actor]; !seen {
			if known >= 0 {
				p.origin[event.Actor] = before[known].At
			} else {
				p.origin[event.Actor] = event.At
			}
		}
		from, walked := p.origin[event.Actor], false
		for i := len(p.steps) - 1; i >= 0 && !walked; i-- {
			if p.steps[i].actor == event.Actor {
				from, walked = p.steps[i].at, true
			}
		}
		p.last[event.Actor] = len(p.steps)
		p.steps = append(p.steps, moveStep{actor: event.Actor, from: from, at: event.At, start: p.length})
		p.length += stepDuration
	}
	if len(p.steps) == 0 {
		return nil
	}
	p.started = time.Now()
	return p
}

// step reports how many moves have played; it equals len(steps) when done.
func (p *movePlayback) step(now time.Time) int {
	elapsed := now.Sub(p.started)
	n := 0
	for n < len(p.steps) && p.steps[n].start+stepDuration <= elapsed {
		n++
	}
	return n
}

// gliding is the step under way at now, if any.
func (p *movePlayback) gliding(now time.Time) (glide, bool) {
	elapsed := now.Sub(p.started)
	n := p.step(now)
	if n >= len(p.steps) || elapsed < p.steps[n].start {
		return glide{}, false
	}
	s := p.steps[n]
	return glide{actor: s.actor, from: s.from, to: s.at, progress: float64(elapsed-s.start) / float64(stepDuration)}, true
}

// done reports whether every slot has played.
func (p *movePlayback) done(now time.Time) bool { return now.Sub(p.started) >= p.length }

// scene places every moving figure where it stands after the first n steps.
// A figure that is still walking stays on the board even if its final
// receipt says it has already left through a door.
func (p *movePlayback) scene(data world.WestgateScene, n int) world.WestgateScene {
	where := make(map[string]expedition.Point, len(p.origin))
	for id, at := range p.origin {
		where[id] = at
	}
	for _, s := range p.steps[:n] {
		where[s.actor] = s.at
	}
	data.Actors = slices.Clone(data.Actors)
	for id, actor := range p.leaving {
		if p.last[id] >= n {
			data.Actors = append(data.Actors, actor)
		}
	}
	for i := range data.Actors {
		actor := &data.Actors[i]
		at, moving := where[actor.ID]
		if !moving {
			continue
		}
		actor.At = at
		if p.last[actor.ID] >= n {
			actor.Escaped = false
			if actor.Crew == expedition.Safe {
				actor.Crew = expedition.Escorting
			}
		}
	}
	return data
}

// movingScene is the scene to paint now: the receipt's scene, with figures
// part way along their routes while a playback runs.
func (b *board) movingScene() world.WestgateScene {
	if b.moves == nil {
		return b.data
	}
	n := b.moves.step(time.Now())
	b.movesShown = n
	if n >= len(b.moves.steps) {
		b.moves = nil
		return b.data
	}
	return b.moves.scene(b.data, n)
}
