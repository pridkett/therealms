// Package doorsound plays optional, caller-visible cues on a door session.
package doorsound

import (
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/assets/audio"
)

type Port interface {
	AudioEnabled() bool
	PreloadCue(string, ...door.AudioClip) error
	PlayCue(string) error
}

type Player struct {
	port   Port
	muted  bool
	failed bool
}

func New(port Port) *Player { return &Player{port: port} }

func (p *Player) ToggleMute() string {
	if !p.port.AudioEnabled() {
		return "This terminal did not negotiate sound."
	}
	if p.failed {
		return "Sound is unavailable for this connection."
	}
	p.muted = !p.muted
	if p.muted {
		return "Sound off."
	}
	return "Sound on."
}

// Play follows the visible frame. A cue failure silences the rest of the door
// connection so optional sound cannot interrupt play or keep retrying.
func (p *Player) Play(name string) {
	if p.muted || p.failed || !p.port.AudioEnabled() {
		return
	}
	if err := p.port.PreloadCue(name, audio.Cue(name)...); err != nil {
		p.failed = true
		return
	}
	p.failed = p.port.PlayCue(name) != nil
}
