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

// Cue returns the supported 48 kHz mono representations for an effect cue.
func Cue(id string) []door.AudioClip {
	base := id
	if cue, ok := LoadScore().CueSpec(id); ok && cue.File != "" {
		base = strings.TrimSuffix(cue.File, path.Ext(cue.File))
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
	return out
}

// MusicClip returns a track's Ogg Opus loop, or false when it has none.
func MusicClip(id string) (door.AudioClip, bool) {
	track, ok := LoadScore().Track(id)
	if !ok {
		return door.AudioClip{}, false
	}
	data, err := readFile(track.File)
	if err != nil {
		return door.AudioClip{}, false
	}
	channels := 1
	if c, _, err := tap.OpusInfo(data); err == nil {
		channels = c
	}
	return door.AudioClip{Format: door.AudioOpus, SampleRate: 48000, Channels: channels, Data: data}, true
}
