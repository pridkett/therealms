package westgateui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/assets/audio"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

type cueRecorder struct {
	enabled, fail  bool
	loaded, played []string
}

func (c *cueRecorder) AudioEnabled() bool { return c.enabled }
func (c *cueRecorder) PreloadCue(name string, clips ...door.AudioClip) error {
	c.loaded = append(c.loaded, name)
	if len(clips) == 0 || clips[0].Format != door.AudioOpus {
		return errors.New("missing built-in representations")
	}
	if c.fail {
		return errors.New("a terminal cue could not be sent")
	}
	return nil
}
func (c *cueRecorder) PlayCue(name string) error {
	c.played = append(c.played, name)
	return nil
}

func TestCuesHonorMuteCapabilitiesAndReconnect(t *testing.T) {
	events := []expedition.Event{{Cue: "gate-rush"}, {Cue: "gate-rush"}, {Cue: "spell"}, {Cue: "hit"}}
	var port cueRecorder
	player := doorsound.New(&port)
	sound := effects{player: player, revision: 8}
	sound.play(8, events)
	sound.play(9, events)
	if len(port.loaded) != 0 {
		t.Fatal("unsupported or replayed events produced terminal audio")
	}
	port.enabled = true
	if status := player.ToggleMute(); status != "Sound off." {
		t.Fatal(status)
	}
	player.Play("notification")
	sound.play(10, events)
	if status := player.ToggleMute(); status != "Sound on." {
		t.Fatal(status)
	}
	sound.play(10, events)
	if len(port.loaded) != 0 {
		t.Fatal("muted cues were played or replayed after unmute")
	}
	sound.play(11, events)
	// One voice per beat: the world event outranks the spell and the hit.
	if !slices.Equal(port.played, []string{"gate-rush"}) {
		t.Fatalf("visible cues = %v", port.played)
	}
	port.fail = true
	sound.play(12, []expedition.Event{{Cue: "spell"}})
	port.fail = false
	sound.play(13, events)
	player.Play("notification")
	if len(port.loaded) != 2 || len(port.played) != 1 {
		t.Fatalf("failed playback did not quiet subsequent cues: loaded %v played %v", port.loaded, port.played)
	}
}

func TestEventsChooseCuesFromTheScore(t *testing.T) {
	var port cueRecorder
	port.enabled = true
	sound := effects{player: doorsound.New(&port), scored: -1}
	sound.score(world.WestgateScene{Revision: 1, Site: "lantern-archive", Exploring: true, Actors: []expedition.Actor{
		{ID: "w", Kind: "wizard", Team: expedition.Party}, {ID: "s", Kind: "slinger", Team: expedition.Foes, HP: 3},
	}})
	cases := []struct {
		event expedition.Event
		want  string
	}{
		{expedition.Event{Kind: "spell_released", Actor: "w", Cue: "spell"}, "arcane-burst"},
		{expedition.Event{Kind: "hit", Actor: "s", Cue: "hit"}, "sling-hit"},
		{expedition.Event{Kind: "explore_step", Actor: "w"}, "step-wood"},
		{expedition.Event{Kind: "first_contact"}, "apparition"},
		{expedition.Event{Kind: "unknown_kind", Cue: "locking-pin"}, "locking-pin"},
	}
	for i, c := range cases {
		sound.play(int64(i+2), []expedition.Event{c.event})
		// The player appends #N when it picks an alternate recording.
		got, _, _ := strings.Cut(port.played[len(port.played)-1], "#")
		if got != c.want {
			t.Errorf("%s: cue %q, want %q", c.event.Kind, got, c.want)
		}
	}
}

func TestSceneTrackFollowsTheBoard(t *testing.T) {
	score := audio.LoadScore()
	troll := expedition.Actor{ID: "t", Kind: "vat-troll", Team: expedition.Foes, HP: 20}
	cases := []struct {
		scene world.WestgateScene
		want  string
	}{
		{world.WestgateScene{Exploring: true}, "dungeon"},
		{world.WestgateScene{Exploring: true, Site: "lantern-archive"}, "haunt"},
		{world.WestgateScene{Exploring: true, Site: "cinder-tannery"}, "lair"},
		{world.WestgateScene{}, "battle"},
		{world.WestgateScene{Actors: []expedition.Actor{troll}}, "battle-boss"},
		{world.WestgateScene{Result: &expedition.Result{Outcome: expedition.Departed}}, "victory"},
		{world.WestgateScene{Result: &expedition.Result{Outcome: expedition.Defeated}}, "defeat"},
	}
	for _, c := range cases {
		if got := sceneTrack(score, c.scene); got != c.want {
			t.Errorf("%+v: track %q, want %q", c.scene, got, c.want)
		}
	}
}
