// Package content compiles declarative encounter data against engine bindings.
package content

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const Format = "realms.content.v1"

var (
	identifier = regexp.MustCompile("^[a-z][a-z0-9]*(-[a-z0-9]+)*$")
	version    = regexp.MustCompile("^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)$")
)

type Pack struct {
	Schema     string                 `json:"schema"`
	Namespace  string                 `json:"namespace"`
	Version    string                 `json:"version"`
	Rules      string                 `json:"rules"`
	Origin     string                 `json:"origin"`
	Assets     map[string]Asset       `json:"assets"`
	Creatures  map[string]Creature    `json:"creatures"`
	Features   map[string]Interaction `json:"interactions"`
	Encounters map[string]Encounter   `json:"encounters"`
	Scripts    map[string]string      `json:"scripts,omitempty"`
	compiled   map[string]compiledScript
}

type Asset struct {
	Path string `json:"path"`
}

type Creature struct {
	Name         string   `json:"name"`
	Habitat      string   `json:"habitat"`
	Motive       string   `json:"motive"`
	Faction      string   `json:"faction"`
	HP           int      `json:"hp"`
	Defense      int      `json:"defense"`
	AP           int      `json:"ap"`
	Morale       string   `json:"morale"`
	Preferences  []string `json:"target_preferences"`
	Actions      []string `json:"actions"`
	Introduction string   `json:"introduction"`
	Pieces       string   `json:"pieces"`
	Portrait     string   `json:"portrait,omitempty"`
	Script       string   `json:"script,omitempty"`
	// Figure draws a person from the heroes' parts instead of Pieces.
	Figure *Figure `json:"figure,omitempty"`
}

type Interaction struct {
	Target string `json:"target"`
	Action string `json:"action"`
	At     [2]int `json:"at"`
	Asset  string `json:"asset"`
	Text   string `json:"text"`
	Sound  string `json:"sound,omitempty"`
	Script string `json:"script,omitempty"`
}

type Encounter struct {
	Name       string   `json:"name"`
	Map        string   `json:"map"`
	Approaches []string `json:"approaches"`
	Creatures  []string `json:"creatures"`
	Features   []string `json:"interactions"`
	Objectives []string `json:"objectives"`
	Reward     string   `json:"reward"`
}

type Rules struct {
	Version      string
	Actions      map[string]bool
	Interactions map[string]string
	Cues         map[string]bool
	Width        int
	Height       int
	// Figure checks a person's figure against the parts the program has.
	Figure func(Figure) error
}

func Load(data []byte, files fs.FS, rules Rules) (Pack, error) {
	var pack Pack
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&pack); err != nil {
		return Pack{}, fmt.Errorf("decode content pack: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return Pack{}, fmt.Errorf("content pack %q has trailing data", pack.Namespace)
	}
	if pack.Schema != Format || !identifier.MatchString(pack.Namespace) || !version.MatchString(pack.Version) ||
		pack.Rules != rules.Version || strings.TrimSpace(pack.Origin) == "" {
		return Pack{}, fmt.Errorf("content pack %q has invalid identity, provenance, version or unsupported rules %q", pack.Namespace, pack.Rules)
	}
	if len(pack.Encounters) == 0 {
		return Pack{}, fmt.Errorf("content pack %q has no encounters", pack.Namespace)
	}
	if err := pack.compileScripts(); err != nil {
		return Pack{}, fmt.Errorf("content pack %s@%s: %w", pack.Namespace, pack.Version, err)
	}
	if err := pack.validate(files, rules); err != nil {
		return Pack{}, fmt.Errorf("content pack %s@%s: %w", pack.Namespace, pack.Version, err)
	}
	return pack, nil
}

func (p *Pack) compileScripts() error {
	const maxScripts = 16
	if len(p.Scripts) > maxScripts {
		return fmt.Errorf("content pack exceeds %d scripts", maxScripts)
	}
	if len(p.Scripts) == 0 {
		return nil
	}
	p.compiled = make(map[string]compiledScript, len(p.Scripts))
	for _, id := range slices.Sorted(maps.Keys(p.Scripts)) {
		if !identifier.MatchString(id) {
			return fmt.Errorf("invalid script ID %q", id)
		}
		program, err := compileScript(id, p.Scripts[id])
		if err != nil {
			return fmt.Errorf("script %q: %w", id, err)
		}
		p.compiled[id] = program
	}
	return nil
}

func (p Pack) validate(files fs.FS, rules Rules) error {
	for _, id := range slices.Sorted(maps.Keys(p.Assets)) {
		path := p.Assets[id].Path
		if !identifier.MatchString(id) || !fs.ValidPath(path) || !strings.HasSuffix(path, ".png") {
			return fmt.Errorf("asset %q has an invalid ID or PNG path %q", id, path)
		}
		if err := validatePNG(files, path); err != nil {
			return fmt.Errorf("asset %q (%s): %w", id, path, err)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.Creatures)) {
		c := p.Creatures[id]
		if !identifier.MatchString(id) || c.Name == "" || c.Habitat == "" || c.Motive == "" || c.Faction == "" ||
			c.HP < 1 || c.Defense < 1 || c.AP < 1 || c.Morale == "" || c.Introduction == "" ||
			len(c.Actions) == 0 || len(c.Preferences) == 0 {
			return fmt.Errorf("creature %q has incomplete traits or statistics", id)
		}
		if c.Figure != nil {
			if rules.Figure == nil {
				return fmt.Errorf("creature %q has a figure, which these rules do not draw", id)
			}
			if err := rules.Figure(*c.Figure); err != nil {
				return fmt.Errorf("creature %q: %w", id, err)
			}
		}
		for _, action := range c.Actions {
			if !rules.Actions[action] {
				return fmt.Errorf("creature %q has unknown action %q", id, action)
			}
		}
		if p.Assets[c.Pieces].Path == "" || c.Portrait != "" && p.Assets[c.Portrait].Path == "" {
			return fmt.Errorf("creature %q references missing pieces %q or portrait %q", id, c.Pieces, c.Portrait)
		}
		if c.Script != "" {
			if err := p.checkScript(c.Script, CreatureTurn); err != nil {
				return fmt.Errorf("creature %q: %w", id, err)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.Features)) {
		f := p.Features[id]
		if !identifier.MatchString(id) || f.Text == "" ||
			f.At[0] < 1 || f.At[0] > rules.Width || f.At[1] < 1 || f.At[1] > rules.Height {
			return fmt.Errorf("interaction %q has an invalid ID, position or cue", id)
		}
		if target, ok := rules.Interactions[f.Action]; !ok || f.Target != target {
			return fmt.Errorf("interaction %q has invalid action binding %q for target %q", id, f.Action, f.Target)
		}
		if p.Assets[f.Asset].Path == "" || f.Sound != "" && !rules.Cues[f.Sound] {
			return fmt.Errorf("interaction %q references missing asset %q or sound %q", id, f.Asset, f.Sound)
		}
		if f.Script != "" {
			if err := p.checkScript(f.Script, InteractionAttempt); err != nil {
				return fmt.Errorf("interaction %q: %w", id, err)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.Encounters)) {
		e := p.Encounters[id]
		if !identifier.MatchString(id) || e.Name == "" || e.Reward == "" ||
			len(e.Approaches) == 0 || len(e.Creatures) == 0 || len(e.Features) == 0 || len(e.Objectives) == 0 {
			return fmt.Errorf("encounter %q has incomplete metadata", id)
		}
		if p.Assets[e.Map].Path == "" {
			return fmt.Errorf("encounter %q references missing map asset %q", id, e.Map)
		}
		for _, creature := range e.Creatures {
			if p.Creatures[creature].Name == "" {
				return fmt.Errorf("encounter %q references unknown creature %q", id, creature)
			}
		}
		for _, feature := range e.Features {
			if p.Features[feature].Action == "" {
				return fmt.Errorf("encounter %q references unknown interaction %q", id, feature)
			}
		}
	}
	return nil
}

func validatePNG(files fs.FS, path string) error {
	f, err := files.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = png.Decode(f)
	return err
}
