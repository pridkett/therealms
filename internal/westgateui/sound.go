package westgateui

import (
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
)

type effects struct {
	player   *doorsound.Player
	revision int64
}

func (s *effects) play(revision int64, events []expedition.Event) {
	if revision <= s.revision {
		return
	}
	s.revision = revision
	played := make(map[string]bool)
	for _, event := range events {
		name := event.Cue
		if name == "" || played[name] {
			continue
		}
		played[name] = true
		s.player.Play(name)
	}
}
