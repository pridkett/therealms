// Package doorsound plays optional, caller-visible sound on a door session:
// short effect cues on the effects bus and looping music on the music bus.
// AUDIO-DIRECTION.md describes when each plays.
//
// A looping track with variants in score.json rotates: when the playing take
// nears its end, the player crossfades to the next take in the pool. Tick
// drives that from the clock; ForSession runs it while the caller sits at a
// prompt, and each Settle runs it too. Without ticks a take simply loops.
package doorsound

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"time"

	"github.com/pridkett/bbs-common/tap"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/assets/audio"
)

// Port plays effect cues through the shared session helpers.
type Port interface {
	AudioEnabled() bool
	PreloadCue(string, ...door.AudioClip) error
	PlayCue(string) error
}

// Releaser lets the player keep the terminal's cue table small.
type Releaser interface {
	ReleaseCue(string) error
}

// MusicPort writes raw TAP mix-extension sequences. Only a terminal that
// negotiated the extension has a music bus; without it music stays silent
// and effects play exactly as before.
type MusicPort interface {
	MusicEnabled() bool
	WriteAudio(sequence string) error
}

const (
	// maxResidentCues stays under the shared session's 16-cue ceiling.
	maxResidentCues = 12
	// maxResidentTracks bounds the music a terminal is asked to hold: the
	// playing take and the one it crossfades into. A three-minute stereo
	// take decodes to about 66 MiB on the terminal.
	maxResidentTracks = 2
	muteFade          = 600 * time.Millisecond
	// tickEvery is how often ForSession checks the clock while waiting.
	tickEvery = time.Second
	// minCrossfade is the shortest crossfade between two takes of a pool.
	minCrossfade = 3 * time.Second
)

type Player struct {
	port   Port
	music  MusicPort
	muted  bool
	failed bool

	cues []string // resident effect cues, least recently used first

	tracks   map[string]uint32 // resident music by take key (see takeKey)
	order    []string          // resident takes, least recently used first
	playing  string            // track the terminal is playing
	playKey  string            // take of that track
	playID   uint32
	wanted   string // track the visible scene asks for
	pending  bool   // wanted has not been applied yet
	musicOff bool

	take      map[string]int // take of each track to play next
	startedAt time.Time      // when the playing take started
	length    time.Duration  // length of the playing take; 0 if unknown
	now       func() time.Time
}

// The score and clips, replaceable in tests.
var (
	loadScore  = audio.LoadScore
	musicClips = audio.MusicClips
)

// takeKey names one take of a track among the resident clips.
func takeKey(id string, n int) string {
	if n == 0 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, n)
}

// New wraps a port. Music plays when the port also implements MusicPort.
func New(port Port) *Player {
	p := &Player{port: port}
	if m, ok := port.(MusicPort); ok {
		p.music = m
	}
	return p
}

// ForSession plays on a door session, with music when its caller negotiated
// the TAP mix extension.
// It also rotates pooled music while the caller sits at a prompt.
func ForSession(s *door.Session) *Player {
	p := New(sessionPort{s})
	s.WhileWaiting(tickEvery, p.Tick)
	return p
}

type sessionPort struct{ *door.Session }

func (s sessionPort) MusicEnabled() bool { return s.Ctx.Audio.Mix() }
func (s sessionPort) WriteAudio(sequence string) error {
	if sequence == "" {
		return nil
	}
	s.Print(sequence)
	if err := s.Flush(); err != nil {
		return errors.Join(door.ErrHangup, err)
	}
	return nil
}

func (p *Player) live() bool {
	return p != nil && !p.muted && !p.failed && p.port.AudioEnabled()
}

func (p *Player) musicLive() bool {
	return p.live() && !p.musicOff && p.music != nil && p.music.MusicEnabled()
}

// ToggleMute switches all sound for this connection and returns a status
// line for the screen.
func (p *Player) ToggleMute() string {
	if !p.port.AudioEnabled() {
		return "This terminal did not negotiate sound."
	}
	if p.failed {
		return "Sound is unavailable for this connection."
	}
	if !p.muted {
		p.stopMusic(muteFade)
		p.muted = true
		return "Sound off."
	}
	p.muted = false
	p.pending = true
	p.Settle()
	return "Sound on."
}

// ToggleMusic switches only the music bus and returns a status line.
func (p *Player) ToggleMusic() string {
	if p.music == nil || !p.port.AudioEnabled() || !p.music.MusicEnabled() {
		return "This terminal has no music channel."
	}
	if !p.musicOff {
		p.stopMusic(muteFade)
		p.musicOff = true
		return "Music off."
	}
	p.musicOff = false
	p.pending = true
	p.Settle()
	return "Music on."
}

// Play follows the visible frame. A cue failure silences the rest of the door
// connection so optional sound cannot interrupt play or keep retrying.
func (p *Player) Play(name string) {
	if !p.live() || name == "" {
		return
	}
	p.Settle()
	if p.failed {
		return
	}
	if i := slices.Index(p.cues, name); i >= 0 {
		p.cues = append(slices.Delete(p.cues, i, i+1), name)
	} else {
		if r, ok := p.port.(Releaser); ok && len(p.cues) >= maxResidentCues {
			if err := r.ReleaseCue(p.cues[0]); err != nil {
				p.failed = true
				return
			}
			p.cues = p.cues[1:]
		}
		clips := audio.Cue(name)
		if len(clips) == 0 {
			return
		}
		if err := p.port.PreloadCue(name, clips...); err != nil {
			p.failed = true
			return
		}
		p.cues = append(p.cues, name)
	}
	p.failed = p.port.PlayCue(name) != nil
}

// Scene asks for the music of a named scene from score.json. The change waits
// for Settle, which the screens call once a frame is visible.
func (p *Player) Scene(scene string) {
	if p == nil {
		return
	}
	p.Track(loadScore().SceneTrack(scene))
}

// Track asks for a music track by ID; "" asks for silence.
func (p *Player) Track(id string) {
	if p == nil || id == p.wanted && !p.pending {
		return
	}
	p.wanted, p.pending = id, true
}

// Wanted reports the track the visible scene last asked for.
func (p *Player) Wanted() string { return p.wanted }

// Settle applies a pending music change. Call it after a frame is visible,
// so a large upload never delays the picture it accompanies.
func (p *Player) Settle() {
	if p == nil || !p.pending {
		return
	}
	if !p.musicLive() {
		return
	}
	p.pending = false
	if p.wanted == p.playing {
		return
	}
	if p.wanted == "" {
		p.stopMusic(time.Second)
		return
	}
	track, ok := loadScore().Track(p.wanted)
	if !ok {
		p.stopMusic(time.Second)
		return
	}
	if p.take == nil {
		p.take = map[string]int{}
	}
	n, seen := p.take[track.ID]
	if !seen {
		// Start each pool somewhere new, so sessions do not all open alike.
		n = mrand.IntN(len(track.Files()))
	}
	p.take[track.ID] = (n + 1) % len(track.Files())
	p.start(track, n, time.Duration(track.FadeMS)*time.Millisecond)
}

func (p *Player) stopMusic(fade time.Duration) {
	if p.playID == 0 || p.music == nil || !p.music.MusicEnabled() {
		p.playing, p.playKey, p.playID, p.length = "", "", 0, 0
		return
	}
	if err := p.music.WriteAudio(tap.Stop(p.playID, fade)); err != nil {
		p.failed = true
	}
	p.playing, p.playKey, p.playID, p.length = "", "", 0, 0
	p.pending = p.wanted != ""
}

func (p *Player) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// Tick follows the clock: it applies a pending change and, when the playing
// take of a pooled track nears its end, crossfades into the next take.
func (p *Player) Tick() {
	if p == nil || !p.musicLive() {
		return
	}
	if p.pending {
		p.Settle()
		return
	}
	if p.playing == "" || p.length <= 0 {
		return
	}
	track, ok := loadScore().Track(p.playing)
	if !ok || !track.Loop || len(track.Variants) == 0 {
		return
	}
	fade := crossfade(track)
	if p.clock().Sub(p.startedAt) < p.length-fade {
		return
	}
	n := p.take[track.ID]
	p.take[track.ID] = (n + 1) % len(track.Files())
	p.start(track, n, fade)
}

func crossfade(track audio.Track) time.Duration {
	return min(max(time.Duration(track.FadeMS)*time.Millisecond, minCrossfade), tap.MaxFade)
}

// start plays take n of track, uploading it first when the terminal does not
// hold it, and fades out whatever played before.
func (p *Player) start(track audio.Track, n int, fade time.Duration) {
	clips := musicClips(track.ID)
	if len(clips) == 0 {
		p.stopMusic(time.Second)
		return
	}
	n %= len(clips)
	clip := clips[n]
	if !clip.ValidMusic() {
		p.stopMusic(time.Second)
		return
	}
	key := takeKey(track.ID, n)
	id, resident := p.tracks[key]
	var sequence string
	if !resident {
		for len(p.order) >= maxResidentTracks {
			oldest := p.order[0]
			if oldest == p.playKey {
				// Never evict what is still audible; the crossfade needs it.
				oldest = p.order[min(1, len(p.order)-1)]
			}
			if oldest == p.playKey {
				break
			}
			sequence += tap.Delete(p.tracks[oldest])
			delete(p.tracks, oldest)
			p.order = slices.DeleteFunc(p.order, func(s string) bool { return s == oldest })
		}
		id = p.newID()
		if p.tracks == nil {
			p.tracks = map[string]uint32{}
		}
		p.tracks[key] = id
		sequence += tap.UploadTo(id, clip, tap.Music)
	} else {
		p.order = slices.DeleteFunc(p.order, func(s string) bool { return s == key })
	}
	p.order = append(p.order, key)
	options := tap.PlayWith(id, tap.PlayOptions{Volume: track.Volume, Fade: fade, Loops: loops(track)})
	if err := p.music.WriteAudio(sequence + options); err != nil {
		p.failed = true
		return
	}
	p.playing, p.playKey, p.playID = track.ID, key, id
	p.startedAt, p.length = p.clock(), 0
	if _, length, err := tap.OpusInfo(clip.Data); err == nil {
		p.length = length
	}
}

func loops(track audio.Track) int {
	if track.Loop {
		// Even a pooled take loops, in case no tick comes to move it on.
		return tap.Forever
	}
	return 0
}

func (p *Player) newID() uint32 {
	for {
		var b [4]byte
		_, _ = rand.Read(b[:])
		id := binary.LittleEndian.Uint32(b[:])
		used := id == 0
		for _, other := range p.tracks {
			used = used || other == id
		}
		if !used {
			return id
		}
	}
}
