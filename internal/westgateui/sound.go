package westgateui

import (
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/assets/audio"
	"github.com/pridkett/therealms/internal/expedition"
)

type cuePort interface {
	AudioEnabled() bool
	PreloadCue(string, ...door.AudioClip) error
	PlayCue(string) error
}

type effects struct {
	port     cuePort
	revision int64
	muted    bool
	failed   bool
}

func (s *effects) play(revision int64, events []expedition.Event) {
	if revision <= s.revision {
		return
	}
	s.revision = revision
	if s.muted || s.failed || !s.port.AudioEnabled() {
		return
	}
	played := make(map[string]bool)
	for _, event := range events {
		name := event.Cue
		if name == "" || played[name] {
			continue
		}
		played[name] = true
		if err := s.port.PreloadCue(name, audio.Cue(name)...); err != nil {
			s.failed = true
			return
		}
		if err := s.port.PlayCue(name); err != nil {
			s.failed = true
			return
		}
	}
}
