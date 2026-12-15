package audio

import (
	"bytes"
	"encoding/json"
	"sync"
)

// ScoreFormat is the format tag at the top of score.json.
const ScoreFormat = "realms.audio-score.v1"

// Track is one music loop or stinger on the music bus. It may have a pool of
// variants: other takes of the same piece. The player picks one each time the
// track starts, and a looping take then loops to itself.
type Track struct {
	ID       string   `json:"id"`
	File     string   `json:"file"`
	Variants []string `json:"variants,omitempty"`
	Loop     bool     `json:"loop"`
	Volume   int      `json:"volume"`
	FadeMS   int      `json:"fade_ms"`
	BPM      int      `json:"bpm"`
	Bars     int      `json:"bars"`
	Key      string   `json:"key"`
	Status   string   `json:"status"`
	UsedFor  string   `json:"used_for"`
	Mood     string   `json:"mood"`
}

// CueSpec is one short effect on the effects bus. Variants are other takes of
// the same effect; the player picks one each time it plays.
type CueSpec struct {
	ID         string   `json:"id"`
	File       string   `json:"file"`
	Variants   []string `json:"variants,omitempty"`
	Category   string   `json:"category"`
	DurationMS int      `json:"duration_ms"`
	Status     string   `json:"status"`
	Trigger    string   `json:"trigger"`
	Sound      string   `json:"sound"`
}

// Site adjusts the score for one expedition site.
type Site struct {
	Explore string `json:"explore,omitempty"`
	Battle  string `json:"battle,omitempty"`
	Step    string `json:"step,omitempty"`
}

// EventCue picks the effect for an expedition event kind, optionally by the
// acting figure's kind or by site.
type EventCue struct {
	Cue     string            `json:"cue"`
	ByActor map[string]string `json:"by_actor,omitempty"`
	BySite  map[string]string `json:"by_site,omitempty"`
}

// Score is the parsed score.json.
type Score struct {
	Format string              `json:"format"`
	Notes  string              `json:"notes,omitempty"`
	Music  []Track             `json:"music"`
	Cues   []CueSpec           `json:"cues"`
	Scenes map[string]string   `json:"scenes"`
	Sites  map[string]Site     `json:"sites"`
	Bosses []string            `json:"bosses"`
	Events map[string]EventCue `json:"events"`
}

var (
	scoreOnce sync.Once
	score     *Score
)

// LoadScore returns the score, read once per process. An unreadable override
// falls back to the built-in score, and a broken built-in score is empty, so
// optional sound can never stop the door.
func LoadScore() *Score {
	scoreOnce.Do(func() {
		score = &Score{}
		for _, read := range []func(string) ([]byte, error){readFile, embedded.ReadFile} {
			data, err := read("score.json")
			if err != nil {
				continue
			}
			parsed, err := ParseScore(data)
			if err == nil {
				score = parsed
				return
			}
		}
	})
	return score
}

// ParseScore decodes and checks a score.
func ParseScore(data []byte) (*Score, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var s Score
	if err := d.Decode(&s); err != nil {
		return nil, err
	}
	if s.Format != ScoreFormat {
		return nil, &json.UnsupportedValueError{Str: s.Format}
	}
	return &s, nil
}

// Track finds a music track by ID.
func (s *Score) Track(id string) (Track, bool) {
	for _, t := range s.Music {
		if t.ID == id {
			return t, true
		}
	}
	return Track{}, false
}

// Files lists the track's pool: its main file first, then any variants.
func (t Track) Files() []string { return append([]string{t.File}, t.Variants...) }

// Files lists the cue's pool: its main file first, then any variants.
func (c CueSpec) Files() []string { return append([]string{c.File}, c.Variants...) }

// CueSpec finds an effect cue by ID.
func (s *Score) CueSpec(id string) (CueSpec, bool) {
	for _, c := range s.Cues {
		if c.ID == id {
			return c, true
		}
	}
	return CueSpec{}, false
}

// SceneTrack names the track for a scene, or "".
func (s *Score) SceneTrack(scene string) string { return s.Scenes[scene] }

// EventCue resolves the effect for an event kind given the acting figure's
// kind and the site, falling back to fallback (the event's own cue).
func (s *Score) EventCue(kind, actorKind, site, fallback string) string {
	e, ok := s.Events[kind]
	if !ok {
		return fallback
	}
	if cue := e.BySite[site]; cue != "" {
		return cue
	}
	if cue := e.ByActor[actorKind]; cue != "" {
		return cue
	}
	if e.Cue != "" {
		return e.Cue
	}
	return fallback
}
