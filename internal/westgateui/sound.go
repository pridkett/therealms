package westgateui

import (
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
)

type effects struct {
	player   *doorsound.Player
	revision int64
	played   map[string]bool // cues already heard from this revision
}

// play sounds each cue of a receipt once. A receipt's cues may arrive in
// several calls as its playback reaches them; the revision the board opened
// on is treated as already heard.
func (s *effects) play(revision int64, events []expedition.Event) {
	if revision < s.revision || revision == s.revision && s.played == nil {
		return
	}
	if revision > s.revision {
		s.revision, s.played = revision, make(map[string]bool)
	}
	for _, event := range events {
		name := event.Cue
		if name == "" || s.played[name] {
			continue
		}
		s.played[name] = true
		s.player.Play(name)
	}
}
