// Package audio supplies original built-in terminal sound effects.
package audio

import (
	"embed"

	"github.com/pridkett/doorgames-common/door"
)

//go:embed *.opus *.s16le
var clips embed.FS

// Cue returns the supported 48 kHz mono representations for a visible event.
func Cue(id string) []door.AudioClip {
	var out []door.AudioClip
	for _, encoding := range []struct{ suffix, format string }{
		{".opus", door.AudioOpus},
		{".s16le", door.AudioPCM},
	} {
		if data, err := clips.ReadFile(id + encoding.suffix); err == nil {
			out = append(out, door.AudioClip{Format: encoding.format, SampleRate: 48000, Channels: 1, Data: data})
		}
	}
	return out
}
