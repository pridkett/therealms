package doorsound

import (
	"errors"
	"strings"
	"testing"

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

// pooled swaps in a score with a three-take "hub" track, a one-take "camp"
// track and a three-take "step" effect.
func pooled(t *testing.T) (*fakePort, *Player) {
	t.Helper()
	score := &audio.Score{Format: audio.ScoreFormat, Scenes: map[string]string{"hub": "hub", "camp": "camp"},
		Music: []audio.Track{
			{ID: "hub", File: "a", Variants: []string{"b", "c"}, Loop: true, Volume: 40, FadeMS: 2000},
			{ID: "camp", File: "d", Loop: true},
		},
		Cues: []audio.CueSpec{{ID: "step", File: "e", Variants: []string{"f", "g"}}}}
	take, step := audio.MusicClips("hub")[0], audio.Cue("step-stone")
	clips := map[string][]door.AudioClip{"hub": {take, take, take}, "camp": {take}}
	oldScore, oldClips, oldCue := loadScore, musicClips, cueTake
	loadScore = func() *audio.Score { return score }
	musicClips = func(id string) []door.AudioClip { return clips[id] }
	cueTake = func(string, int) []door.AudioClip { return step }
	t.Cleanup(func() { loadScore, musicClips, cueTake = oldScore, oldClips, oldCue })
	port := &fakePort{audio: true, mix: true}
	return port, New(port)
}

func TestATakeLoopsToItself(t *testing.T) {
	port, p := pooled(t)
	p.Scene("hub")
	p.Settle()
	if len(port.writes) != 1 || !strings.Contains(port.writes[0], "L=4294967295") {
		t.Fatalf("the take does not loop: %d writes", len(port.writes))
	}
	for range 1000 {
		p.Tick()
	}
	if len(port.writes) != 1 {
		t.Fatal("the music changed while the scene stayed the same")
	}
}

func TestMusicPicksAnotherTakeEachVisit(t *testing.T) {
	_, p := pooled(t)
	seen, last := map[string]bool{}, ""
	for range 60 {
		p.Scene("hub")
		p.Settle()
		if p.playKey == last {
			t.Fatalf("%s played on two visits in a row", last)
		}
		last = p.playKey
		seen[last] = true
		if _, ok := p.tracks[last]; !ok || len(p.tracks) > maxResidentTracks {
			t.Fatalf("resident takes: %v, playing %s", p.tracks, last)
		}
		p.Scene("camp")
		p.Settle()
	}
	if len(seen) != 3 {
		t.Fatalf("only heard %v", seen)
	}
}

func TestUnmuteKeepsTheTake(t *testing.T) {
	_, p := pooled(t)
	for range 20 {
		p.Scene("hub")
		p.Settle()
		was := p.playKey
		p.ToggleMute()
		p.ToggleMute()
		if p.playKey != was {
			t.Fatalf("unmuting changed %s to %s", was, p.playKey)
		}
		p.ToggleMusic()
		p.ToggleMusic()
		if p.playKey != was {
			t.Fatalf("music on changed %s to %s", was, p.playKey)
		}
		p.Scene("camp")
		p.Settle()
	}
}

func TestEffectsRotate(t *testing.T) {
	port, p := pooled(t)
	for range 60 {
		p.Play("step")
	}
	seen := map[string]bool{}
	for i, name := range port.played {
		if i > 0 && name == port.played[i-1] {
			t.Fatalf("%s played twice in a row", name)
		}
		seen[name] = true
	}
	if len(seen) != 3 || len(port.loaded) != 3 {
		t.Fatalf("heard %v, uploaded %v", seen, port.loaded)
	}
}

func TestTickAppliesAPendingScene(t *testing.T) {
	port, p := pooled(t)
	p.Scene("camp")
	p.Tick()
	if p.playing != "camp" || len(port.writes) != 1 {
		t.Fatalf("tick left the scene change pending: %q", p.playing)
	}
}
