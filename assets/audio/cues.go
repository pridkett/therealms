// Package audio supplies The Realms' built-in terminal sound: effect cues,
// music loops and the score that says which plays when. AUDIO-DIRECTION.md
// at the repository root explains the design language behind score.json.
package audio

import (
	"embed"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/pridkett/bbs-common/tap"
	"github.com/pridkett/doorgames-common/door"
)

//go:embed *.opus *.s16le score.json sfx music
var embedded embed.FS

// OverrideEnvironment names a directory whose files replace built-in ones at
// the same relative path, such as music/town.opus or score.json. A sysop can
// drop in reviewed recordings without rebuilding the door.
const OverrideEnvironment = "REALMS_AUDIO_DIR"

// readFile prefers the override directory, then the embedded copy.
func readFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	if dir := os.Getenv(OverrideEnvironment); dir != "" {
		if root, err := os.OpenRoot(dir); err == nil {
			data, err := fs.ReadFile(root.FS(), name)
			root.Close()
			if err == nil {
				return data, nil
			}
		}
	}
	return embedded.ReadFile(name)
}

// Cue returns the supported 48 kHz mono representations of an effect cue's
// main take.
func Cue(id string) []door.AudioClip { return CueTake(id, 0) }

// CueTake is Cue for take n of the cue's pool, or the main take when that one
// is missing or unreadable.
func CueTake(id string, n int) []door.AudioClip {
	base := id
	if cue, ok := LoadScore().CueSpec(id); ok && cue.File != "" {
		file := cue.File
		if files := cue.Files(); n > 0 && n < len(files) {
			file = files[n]
		}
		base = strings.TrimSuffix(file, path.Ext(file))
	}
	var out []door.AudioClip
	for _, encoding := range []struct{ suffix, format string }{
		{".opus", door.AudioOpus},
		{".s16le", door.AudioPCM},
	} {
		if data, err := readFile(base + encoding.suffix); err == nil {
			out = append(out, door.AudioClip{Format: encoding.format, SampleRate: 48000, Channels: 1, Data: data})
		}
	}
	if len(out) == 0 && n > 0 {
		return CueTake(id, 0)
	}
	return out
}

// MusicClip returns a track's main Ogg Opus clip, or false when it has none.
func MusicClip(id string) (door.AudioClip, bool) {
	clips := MusicClips(id)
	if len(clips) == 0 {
		return door.AudioClip{}, false
	}
	return clips[0], true
}

// MusicClips returns every readable clip in a track's pool, main file first.
func MusicClips(id string) []door.AudioClip {
	track, ok := LoadScore().Track(id)
	if !ok {
		return nil
	}
	var out []door.AudioClip
	for _, file := range track.Files() {
		data, err := readFile(file)
		if err != nil {
			continue
		}
		channels := 1
		if c, _, err := tap.OpusInfo(data); err == nil {
			channels = c
		}
		out = append(out, door.AudioClip{Format: door.AudioOpus, SampleRate: 48000, Channels: channels, Data: data})
	}
	return out
}
