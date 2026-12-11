package westgateui

import (
	"slices"
	"time"

	"github.com/pridkett/doorgames-common/door"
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
	effects []effect
	cues    []timedCue // in order of when they sound
	started time.Time
	length  time.Duration // when the last slot ends
}

// timedCue is a sound to play when the playback reaches at.
type timedCue struct {
	at    time.Duration
	event expedition.Event
}

func newMovePlayback(before []expedition.Actor, after world.WestgateScene, events []expedition.Event, choreograph bool) *movePlayback {
	p := &movePlayback{origin: make(map[string]expedition.Point), last: make(map[string]int),
		leaving: make(map[string]expedition.Actor)}
	at := make(map[string]expedition.Point, len(before))
	for _, a := range before {
		at[a.ID] = a.At
	}
	fiery := make(map[string]bool) // an archer who kindled the next arrow
	for _, event := range events {
		if event.Cue != "" {
			p.cues = append(p.cues, timedCue{at: p.length, event: event})
		}
		if event.Kind == "move" && event.Actor != "" {
			if p.walk(before, after, event) {
				at[event.Actor] = event.At
			}
			continue
		}
		if !choreograph {
			continue
		}
		cue := len(p.cues) - 1
		if event.Cue == "" {
			cue = -1
		}
		switch event.Kind {
		case "flaming_shot":
			fiery[event.Actor] = true
		case "hit", "miss":
			impact := effectWhiff
			if event.Kind == "hit" {
				impact = effectStar
			}
			from, known := at[event.Actor]
			if shot := projectile(event.Text); known && shot != "" && reach(from, event.At) > 1 {
				if shot == effectArrow && fiery[event.Actor] {
					shot = effectFireArrow
				}
				fiery[event.Actor] = false
				flight := max(150*time.Millisecond, time.Duration(reach(from, event.At))*45*time.Millisecond)
				p.effect(effect{kind: shot, from: from, to: event.At}, flight)
				if cue >= 0 {
					p.cues[cue].at = p.length // the sound lands with the shot
				}
				p.effect(effect{kind: impact, from: event.At, to: event.At, amount: event.Amount}, 160*time.Millisecond)
			} else {
				p.effect(effect{kind: impact, from: event.At, to: event.At, amount: event.Amount}, 220*time.Millisecond)
			}
		case "spell_released", "dragon_breath_windup", "dragon_breath_missed":
			kind := effectBurst
			if event.Kind != "spell_released" {
				kind = effectEmber
			}
			p.effect(effect{kind: kind, from: event.At, to: event.At, cells: areaCells(after, event)}, 420*time.Millisecond)
		case "cure", "stabilized", "temple_reprieve":
			p.effect(effect{kind: effectMend, from: event.At, to: event.At}, 320*time.Millisecond)
		case "binding", "entangled", "control_applied":
			p.effect(effect{kind: effectBind, from: event.At, to: event.At}, 320*time.Millisecond)
		case "shoved":
			p.effect(effect{kind: effectStar, from: event.At, to: event.At}, 160*time.Millisecond)
		}
	}
	if len(p.steps) == 0 && len(p.effects) == 0 {
		return nil
	}
	p.started = time.Now()
	return p
}

// walk adds one move event as a step, and reports whether it did.
func (p *movePlayback) walk(before []expedition.Actor, after world.WestgateScene, event expedition.Event) bool {
	known := slices.IndexFunc(before, func(a expedition.Actor) bool { return a.ID == event.Actor })
	if !slices.ContainsFunc(after.Actors, func(a expedition.Actor) bool { return a.ID == event.Actor }) {
		// A figure that walked out of the door is gone from the new
		// scene, but it should still be seen walking there.
		if known < 0 {
			return false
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
	return true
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
	if b.moves.done(time.Now()) {
		b.moves = nil
		return b.data
	}
	return b.moves.scene(b.data, n)
}

// playCues sounds the receipt's cues as its playback reaches them, or all at
// once when nothing plays.
func (b *board) playCues() {
	if len(b.cues) == 0 {
		return
	}
	if b.moves == nil {
		b.sound.play(b.data.Revision, b.cues)
		b.cues = nil
		return
	}
	elapsed := time.Since(b.moves.started)
	var due []expedition.Event
	for len(b.moves.cues) > 0 && b.moves.cues[0].at <= elapsed {
		due = append(due, b.moves.cues[0].event)
		b.moves.cues = b.moves.cues[1:]
	}
	b.sound.play(b.data.Revision, due)
}

// skipPlayback ends a playback that shows attacks or spells when the player
// presses a key or clicks, so the board never feels locked. Pointer motion
// does not count. It reports whether the key was used up.
func (b *board) skipPlayback(key door.Key) bool {
	if b.moves == nil || len(b.moves.effects) == 0 || key == door.KeyResize {
		return false
	}
	if _, _, hover := key.MouseHover(); hover {
		return false
	}
	b.moves = nil
	b.repaint, b.focusDirty = true, true
	return true
}
