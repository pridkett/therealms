package westgateui

import (
	"slices"

	"github.com/pridkett/therealms/assets/audio"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// effects turns the board's visible state into sound: the scene picks the
// music, and each new batch of visible events picks one effect.
type effects struct {
	player   *doorsound.Player
	revision int64
	heard    map[string]bool // cues of this revision already played or passed over

	scored   int64 // scene revision the music last followed; -1 before the first
	site     string
	outdoors bool
	kinds    map[string]string // actor ID to actor kind
}

// categoryRank orders effects when several events arrive together. The
// effects bus plays one stream at a time, so the most consequential event
// speaks and the rest stay quiet (AUDIO-DIRECTION.md, One voice per beat).
var categoryRank = map[string]int{"ui": 0, "movement": 1, "economy": 2, "combat": 3, "magic": 4, "world": 5, "creature": 6}

// play sounds the most consequential cue of a beat. A receipt's playback
// hands its events over beat by beat as the board shows them, so one
// revision may call play several times; a cue already heard, or passed over
// for a louder one, does not sound again. The revision the board opened on
// counts as heard.
func (s *effects) play(revision int64, events []expedition.Event) {
	if revision < s.revision || revision == s.revision && s.heard == nil {
		return
	}
	if revision > s.revision {
		s.revision, s.heard = revision, make(map[string]bool)
	}
	score := audio.LoadScore()
	best, bestRank := "", -1
	var beat []string
	for _, event := range events {
		name := s.cueFor(score, event)
		if name == "" || s.heard[name] {
			continue
		}
		beat = append(beat, name)
		rank := 0
		if spec, ok := score.CueSpec(name); ok {
			rank = categoryRank[spec.Category]
		}
		if rank >= bestRank {
			best, bestRank = name, rank
		}
	}
	for _, name := range beat {
		s.heard[name] = true
	}
	if best != "" {
		s.player.Play(best)
	}
}

func (s *effects) cueFor(score *audio.Score, event expedition.Event) string {
	if event.Kind == "move" || event.Kind == "explore_step" {
		if step := score.Sites[s.site].Step; step != "" {
			return step
		}
		if s.outdoors {
			return "step-grass"
		}
	}
	return score.EventCue(event.Kind, s.kinds[event.Actor], s.site, event.Cue)
}

// score follows the scene with music and remembers who is who for the next
// batch of events. Call it after a frame is visible.
func (s *effects) score(scene world.WestgateScene) {
	if s.player == nil {
		return
	}
	if s.kinds == nil || scene.Revision != s.scored {
		s.scored = scene.Revision
		s.site, s.outdoors = scene.Site, scene.Outdoors
		s.kinds = make(map[string]string, len(scene.Actors))
		for _, actor := range scene.Actors {
			s.kinds[actor.ID] = actor.Kind
		}
		s.player.Track(sceneTrack(audio.LoadScore(), scene))
	}
	s.player.Settle()
}

// sceneTrack chooses the music for a board scene from score.json.
func sceneTrack(score *audio.Score, scene world.WestgateScene) string {
	site := score.Sites[scene.Site]
	switch {
	case scene.Result != nil && scene.Result.Outcome == expedition.Departed:
		return score.SceneTrack("victory")
	case scene.Result != nil:
		return score.SceneTrack("defeat")
	case scene.Exploring && site.Explore != "":
		return site.Explore
	case scene.Exploring:
		return score.SceneTrack("explore")
	}
	for _, actor := range scene.Actors {
		if actor.Team == expedition.Foes && actor.HP > 0 && !actor.Escaped && !actor.Concealed &&
			(slices.Contains(score.Bosses, actor.Kind) || slices.Contains(score.Bosses, actor.Definition)) {
			return score.SceneTrack("boss")
		}
	}
	if site.Battle != "" {
		return site.Battle
	}
	return score.SceneTrack("battle")
}
