package audio

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/bbs-common/tap"
)

// Every name the score refers to must exist, fit the TAP bus it plays on and
// have a generation prompt, so the score and the prompts never drift apart.
func TestScoreIsComplete(t *testing.T) {
	t.Setenv(OverrideEnvironment, "")
	data, err := embedded.ReadFile("score.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseScore(data)
	if err != nil {
		t.Fatal(err)
	}
	suno, _ := os.ReadFile("prompts/SUNO.md")
	prompts := studioPrompts(t)
	tracks := map[string]bool{}
	for _, track := range s.Music {
		tracks[track.ID] = true
		clips := MusicClips(track.ID)
		if len(clips) != len(track.Files()) {
			t.Errorf("music %s: %d of %d files readable", track.ID, len(clips), len(track.Files()))
		}
		for i, clip := range clips {
			if !clip.ValidMusic() {
				t.Errorf("music %s %s: does not fit the music bus", track.ID, track.Files()[i])
				continue
			}
			if _, length, err := tap.OpusInfo(clip.Data); err != nil || length > tap.MaxMusicSeconds*time.Second {
				t.Errorf("music %s %s: %v long (%v)", track.ID, track.Files()[i], length, err)
			}
		}
		if !strings.Contains(string(suno), "## "+track.ID+"\n") {
			t.Errorf("music %s has no Suno prompt", track.ID)
		}
		if !prompts["music/"+track.ID] {
			t.Errorf("music %s has no request in studio.json", track.ID)
		}
	}
	cues := map[string]bool{}
	for _, cue := range s.Cues {
		cues[cue.ID] = true
		clips := Cue(cue.ID)
		if len(clips) == 0 {
			t.Errorf("cue %s has no clip", cue.ID)
		}
		for n, file := range cue.Files()[1:] {
			if _, err := embedded.ReadFile(file); err != nil {
				t.Errorf("cue %s: %v", cue.ID, err)
			}
			clips = append(clips, CueTake(cue.ID, n+1)...)
		}
		for _, clip := range clips {
			if !clip.Valid() {
				t.Errorf("cue %s %s is not a valid TAP clip", cue.ID, clip.Format)
			}
			if clip.Format == tap.Opus {
				if _, length, err := tap.OpusInfo(clip.Data); err != nil || length > tap.MaxCueLength {
					t.Errorf("cue %s: %v long (%v)", cue.ID, length, err)
				}
			}
		}
		if cue.Status == "placeholder" && !prompts["sfx/"+cue.ID] {
			t.Errorf("cue %s has no request in studio.json", cue.ID)
		}
	}
	for scene, track := range s.Scenes {
		if !tracks[track] {
			t.Errorf("scene %s names unknown track %s", scene, track)
		}
	}
	for id, site := range s.Sites {
		for _, track := range []string{site.Explore, site.Battle} {
			if track != "" && !tracks[track] {
				t.Errorf("site %s names unknown track %s", id, track)
			}
		}
		if site.Step != "" && !cues[site.Step] {
			t.Errorf("site %s names unknown step %s", id, site.Step)
		}
	}
	for kind, e := range s.Events {
		for _, cue := range append([]string{e.Cue}, values(e.ByActor, e.BySite)...) {
			if !cues[cue] {
				t.Errorf("event %s names unknown cue %s", kind, cue)
			}
		}
	}
}

// studioPrompts reads the entries mediagen can generate, as "kind/id".
func studioPrompts(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile("studio.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Groups []struct {
			Kind    string
			Entries []struct {
				ID      string
				Request struct{ Prompt, Text string }
			}
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	prompts := map[string]bool{}
	for _, group := range manifest.Groups {
		for _, entry := range group.Entries {
			if entry.Request.Prompt != "" || entry.Request.Text != "" {
				prompts[group.Kind+"/"+entry.ID] = true
			}
		}
	}
	return prompts
}

func values(maps ...map[string]string) []string {
	var out []string
	for _, m := range maps {
		for _, v := range m {
			out = append(out, v)
		}
	}
	return out
}

func TestOverrideDirectoryReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/sfx", 0o755); err != nil {
		t.Fatal(err)
	}
	built, _ := embedded.ReadFile("sfx/ui-move.opus")
	if err := os.WriteFile(dir+"/sfx/ui-move.opus", append([]byte(nil), built...), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(OverrideEnvironment, dir)
	if data, err := readFile("sfx/ui-move.opus"); err != nil || len(data) != len(built) {
		t.Fatal("override not read")
	}
	if _, err := readFile("../score.json"); err == nil {
		t.Fatal("a path outside the override directory was read")
	}
}

// Each generated file must still be the one its record in takes.json describes.
func TestTakesRecord(t *testing.T) {
	data, err := os.ReadFile("takes.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Clips []struct{ File, SHA256 string }
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	for _, clip := range record.Clips {
		audio, err := os.ReadFile(clip.File)
		if err != nil {
			t.Error(err)
		} else if sum := sha256.Sum256(audio); hex.EncodeToString(sum[:]) != clip.SHA256 {
			t.Errorf("%s is not the file takes.json describes; run `mediagen plan sync`", clip.File)
		}
	}
}
