package westgateui

import (
	"errors"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
)

type cueRecorder struct {
	enabled, fail  bool
	loaded, played []string
}

func (c *cueRecorder) AudioEnabled() bool { return c.enabled }
func (c *cueRecorder) PreloadCue(name string, clips ...door.AudioClip) error {
	c.loaded = append(c.loaded, name)
	if len(clips) != 2 || clips[0].Format != door.AudioOpus || clips[1].Format != door.AudioPCM {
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
	if !slices.Equal(port.played, []string{"gate-rush", "spell", "hit"}) {
		t.Fatalf("visible cues = %v", port.played)
	}
	port.fail = true
	sound.play(12, events)
	port.fail = false
	sound.play(13, events)
	player.Play("notification")
	if len(port.loaded) != 4 || len(port.played) != 3 {
		t.Fatal("failed playback did not quiet subsequent cues")
	}
}
