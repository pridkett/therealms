package doorsound

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/bbs-common/tap"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/assets/audio"
)

type fakePort struct {
	audio, mix bool
	loaded     []string
	played     []string
	released   []string
	writes     []string
	fail       bool
}

func (f *fakePort) AudioEnabled() bool { return f.audio }
func (f *fakePort) PreloadCue(name string, _ ...door.AudioClip) error {
	f.loaded = append(f.loaded, name)
	return nil
}
func (f *fakePort) PlayCue(name string) error {
	f.played = append(f.played, name)
	return nil
}
func (f *fakePort) ReleaseCue(name string) error {
	f.released = append(f.released, name)
	return nil
}
func (f *fakePort) MusicEnabled() bool { return f.mix }
func (f *fakePort) WriteAudio(s string) error {
	if f.fail {
		return errors.New("hangup")
	}
	f.writes = append(f.writes, s)
	return nil
}

func TestMusicWaitsForSettleAndLoops(t *testing.T) {
	port := &fakePort{audio: true, mix: true}
	p := New(port)
	p.Scene("town")
	if len(port.writes) != 0 {
		t.Fatal("music started before a frame was visible")
	}
	p.Settle()
	if len(port.writes) != 1 || !strings.Contains(port.writes[0], ",b=1") || !strings.Contains(port.writes[0], "L=4294967295") {
		t.Fatalf("first track: %q", port.writes)
	}
	p.Track("building") // the town scene's own track: keeps playing
	p.Settle()
	if len(port.writes) != 1 {
		t.Fatal("the same track restarted")
	}
	p.Scene("temple")
	p.Settle()
	p.Scene("town")
	p.Settle()
	last := port.writes[len(port.writes)-1]
	if strings.Contains(last, "a=t") || !strings.Contains(last, "a=p") {
		t.Fatalf("a resident track was uploaded again: %.60q", last)
	}
}

func TestMusicEvictsButNeverThePlayingTrack(t *testing.T) {
	port := &fakePort{audio: true, mix: true}
	p := New(port)
	for _, scene := range []string{"town", "temple", "camp", "travel", "camp"} {
		p.Scene(scene)
		p.Settle()
	}
	if len(p.tracks) > maxResidentTracks {
		t.Fatalf("%d tracks resident", len(p.tracks))
	}
	if _, ok := p.tracks["camp"]; !ok || p.playing != "camp" {
		t.Fatal("the playing track was evicted")
	}
}

func TestNoMixMeansNoMusic(t *testing.T) {
	port := &fakePort{audio: true}
	p := New(port)
	p.Scene("battle")
	p.Settle()
	p.Play("ui-select")
	if len(port.writes) != 0 || len(port.played) != 1 {
		t.Fatalf("writes %d, played %v", len(port.writes), port.played)
	}
}

func TestMuteStopsAndResumesMusic(t *testing.T) {
	port := &fakePort{audio: true, mix: true}
	p := New(port)
	p.Scene("camp")
	p.Settle()
	if p.ToggleMute() != "Sound off." || !strings.Contains(port.writes[len(port.writes)-1], "p=3") {
		t.Fatal("mute did not stop the music")
	}
	p.Scene("temple")
	p.Settle()
	n := len(port.writes)
	if p.ToggleMute() != "Sound on." || len(port.writes) != n+1 || p.playing != "temple" {
		t.Fatalf("unmute did not resume the wanted track: %q", p.playing)
	}
	if p.ToggleMusic() != "Music off." || p.playing != "" {
		t.Fatal("music toggle")
	}
	p.Play("ui-move")
	if port.played[len(port.played)-1] != "ui-move" {
		t.Fatal("effects stopped with the music")
	}
}

func TestEffectsStayUnderTheSessionCueCeiling(t *testing.T) {
	port := &fakePort{audio: true}
	p := New(port)
	cues := []string{"ui-move", "ui-select", "ui-back", "ui-error", "ui-page", "step-stone", "step-wet", "step-grass",
		"step-wood", "march", "door-creak", "blade-swing", "blade-hit", "blunt-hit", "arrow-hit"}
	for _, c := range cues {
		p.Play(c)
	}
	p.Play("ui-move") // released earlier, so it uploads again
	if len(p.cues) > maxResidentCues || len(port.released) != len(cues)+1-maxResidentCues {
		t.Fatalf("resident %d, released %v", len(p.cues), port.released)
	}
}

func TestHelpersAreSilentWithoutAPlayer(t *testing.T) {
	SetCurrent(nil)
	Cue("ui-move")
	Scene("battle")
	Settle()
	Result(errors.New("refused"), "build")
}

func TestWriteFailureSilencesTheConnection(t *testing.T) {
	port := &fakePort{audio: true, mix: true, fail: true}
	p := New(port)
	p.Scene("battle")
	p.Settle()
	p.Play("ui-move")
	if len(port.played) != 0 {
		t.Fatal("sound kept playing after a failed write")
	}
}

// pooled swaps in a score whose "hub" scene has a three-take pool of 30 s
// takes, and a clock the test moves by hand.
func pooled(t *testing.T) (*fakePort, *Player, *time.Time) {
	t.Helper()
	score := &audio.Score{Format: audio.ScoreFormat, Scenes: map[string]string{"hub": "hub", "camp": "camp"},
		Music: []audio.Track{
			{ID: "hub", File: "a", Variants: []string{"b", "c"}, Loop: true, Volume: 40, FadeMS: 2000},
			{ID: "camp", File: "d", Loop: true},
		}}
	take := audio.MusicClips("hub")[0] // any valid clip; its length is what matters
	_, length, _ := tap.OpusInfo(take.Data)
	clips := map[string][]door.AudioClip{"hub": {take, take, take}, "camp": {take}}
	oldScore, oldClips := loadScore, musicClips
	loadScore = func() *audio.Score { return score }
	musicClips = func(id string) []door.AudioClip { return clips[id] }
	t.Cleanup(func() { loadScore, musicClips = oldScore, oldClips })
	port := &fakePort{audio: true, mix: true}
	p := New(port)
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }
	if length <= minCrossfade {
		t.Fatalf("test clip is %v, too short to rotate", length)
	}
	return port, p, &now
}

func TestPooledMusicRotatesBeforeItRepeats(t *testing.T) {
	port, p, now := pooled(t)
	p.Scene("hub")
	p.Settle()
	first := p.playKey
	length := p.length
	*now = now.Add(length - minCrossfade - time.Second)
	p.Tick()
	if p.playKey != first {
		t.Fatal("rotated before the take neared its end")
	}
	seen := map[string]bool{first: true}
	for range 2 {
		*now = now.Add(length)
		p.Tick()
		if seen[p.playKey] {
			t.Fatalf("take %s repeated before the pool was heard", p.playKey)
		}
		seen[p.playKey] = true
		last := port.writes[len(port.writes)-1]
		if !strings.Contains(last, "F=3000") || !strings.Contains(last, "a=p") {
			t.Fatalf("no crossfade into the next take: %.80q", last)
		}
	}
	if len(p.tracks) > maxResidentTracks {
		t.Fatalf("%d takes resident", len(p.tracks))
	}
	if _, ok := p.tracks[p.playKey]; !ok {
		t.Fatal("the playing take was evicted")
	}
	*now = now.Add(length)
	p.Tick()
	if p.playKey != first {
		t.Fatalf("after the whole pool, %s plays instead of %s", p.playKey, first)
	}
}

func TestSingleTakeTracksJustLoop(t *testing.T) {
	port, p, now := pooled(t)
	p.Scene("camp")
	p.Settle()
	n := len(port.writes)
	*now = now.Add(time.Hour)
	p.Tick()
	if len(port.writes) != n {
		t.Fatal("a one-take track was restarted")
	}
}

func TestTickAppliesAPendingScene(t *testing.T) {
	port, p, _ := pooled(t)
	p.Scene("camp")
	p.Tick()
	if p.playing != "camp" || len(port.writes) != 1 {
		t.Fatalf("tick left the scene change pending: %q", p.playing)
	}
}
