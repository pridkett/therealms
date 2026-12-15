// Package doorsound plays optional, caller-visible sound on a door session:
// short effect cues on the effects bus and looping music on the music bus.
// AUDIO-DIRECTION.md describes when each plays.
//
// Tracks and cues with variants in score.json rotate. Each time an effect
// plays, or a track starts, the player picks a different take than last time.
// A music take then loops to itself until the scene asks for another track.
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
	// playing take and the one that replaces it. A three-minute stereo
	// take decodes to about 66 MiB on the terminal.
	maxResidentTracks = 2
	muteFade          = 600 * time.Millisecond
	// tickEvery is how often ForSession checks the clock while waiting.
	tickEvery = time.Second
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

	last     map[string]int // take of each track and cue heard last
	resumeID string         // track to resume with take resume after a mute
	resume   int
}

// The score and clips, replaceable in tests.
var (
	loadScore  = audio.LoadScore
	musicClips = audio.MusicClips
	cueTake    = audio.CueTake
)

// takeKey names one take of a track or cue among the resident clips.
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
		p.keepTake()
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
		p.keepTake()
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
	n := 0
	if cue, ok := loadScore().CueSpec(name); ok {
		n = p.pick(name, len(cue.Files()))
	}
	key := takeKey(name, n)
	if i := slices.Index(p.cues, key); i >= 0 {
		p.cues = append(slices.Delete(p.cues, i, i+1), key)
	} else {
		if r, ok := p.port.(Releaser); ok && len(p.cues) >= maxResidentCues {
			if err := r.ReleaseCue(p.cues[0]); err != nil {
				p.failed = true
				return
			}
			p.cues = p.cues[1:]
		}
		clips := cueTake(name, n)
		if len(clips) == 0 {
			return
		}
		if err := p.port.PreloadCue(key, clips...); err != nil {
			p.failed = true
			return
		}
		p.cues = append(p.cues, key)
	}
	p.failed = p.port.PlayCue(key) != nil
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
	n := p.resume
	if p.resumeID != track.ID {
		n = p.pick(track.ID, len(track.Files()))
	}
	p.resumeID = ""
	p.start(track, n, time.Duration(track.FadeMS)*time.Millisecond)
}

// keepTake makes sound that is switched back on resume with the same take.
func (p *Player) keepTake() {
	if p.playing != "" {
		p.resumeID, p.resume = p.playing, p.last[p.playing]
	}
}

func (p *Player) stopMusic(fade time.Duration) {
	if p.playID == 0 || p.music == nil || !p.music.MusicEnabled() {
		p.playing, p.playKey, p.playID = "", "", 0
		return
	}
	if err := p.music.WriteAudio(tap.Stop(p.playID, fade)); err != nil {
		p.failed = true
	}
	p.playing, p.playKey, p.playID = "", "", 0
	p.pending = p.wanted != ""
}

// Tick applies a music change that is still pending, so a screen that only
// waits for a key gets its music too.
func (p *Player) Tick() {
	if p != nil && p.musicLive() {
		p.Settle()
	}
}

// pick chooses a take from a pool of count: never the one heard last, and
// somewhere new at first, so sessions do not all open alike.
func (p *Player) pick(id string, count int) int {
	if count < 2 {
		return 0
	}
	if p.last == nil {
		p.last = map[string]int{}
	}
	n, heard := p.last[id]
	if heard {
		n = (n + 1 + mrand.IntN(count-1)) % count
	} else {
		n = mrand.IntN(count)
	}
	p.last[id] = n
	return n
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
}

func loops(track audio.Track) int {
	if track.Loop {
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
