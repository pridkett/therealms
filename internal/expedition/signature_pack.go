package expedition

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// SignatureSchema identifies a pack of signature encounter sites. A pack
// holds each site's map, figures and words. The rules that make a site
// special (a troll that rises, a dragon's breath, a portcullis) stay in Go
// and are bound to the site and creature IDs below.
const SignatureSchema = "realms.signature-pack.v1"

//go:embed signature-encounters.json
var signatureData []byte

var builtin struct {
	once    sync.Once
	pack    SignaturePack
	layouts map[string]SignatureLayout
	err     error
}

// BuiltinSignatures is the pack shipped with the program.
func BuiltinSignatures() (SignaturePack, error) {
	builtin.once.Do(func() {
		builtin.pack, builtin.err = LoadSignaturePack(signatureData)
		builtin.layouts = make(map[string]SignatureLayout)
		for _, site := range builtin.pack.Sites {
			builtin.layouts[site.ID], _ = builtin.pack.layout(site.ID)
		}
	})
	return builtin.pack, builtin.err
}

type SignaturePack struct {
	Schema    string            `json:"schema"`
	Version   string            `json:"version"`
	Origin    string            `json:"origin,omitempty"`
	Headlines map[string]string `json:"headlines"`
	Sites     []SignatureLayout `json:"sites"`
}

// SignatureLayout is one site as a pack describes it. A started encounter
// keeps a copy, so installing a new pack never changes a fight in progress.
type SignatureLayout struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Objective string            `json:"objective"`
	Arrival   string            `json:"arrival"`
	Routes    [2]string         `json:"routes,omitempty"`
	Terrain   [Height]string    `json:"terrain"`
	Exits     [2]Point          `json:"exits"`
	Crew      []SignatureFigure `json:"crew,omitempty"`
	Foes      []SignatureFigure `json:"foes"`
	Fixture   *SignatureFixture `json:"fixture,omitempty"`
	Ledger    *Point            `json:"ledger,omitempty"`
	Text      map[string]string `json:"text"`
	Story     map[string]string `json:"story"`
	Headlines map[string]string `json:"headlines,omitempty"`
}

type SignatureFigure struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind,omitempty"`
	At      Point  `json:"at"`
	HP      int    `json:"hp"`
	Defense int    `json:"defense,omitempty"`
	AP      int    `json:"ap,omitempty"`
}

type SignatureFixture struct {
	At      Point  `json:"at"`
	Feature Action `json:"feature"`
	Object  string `json:"object"`
	Toggle  Point  `json:"toggle"`
}

// signatureHexes places each site on the overland map. Geography belongs to
// the world, not to a pack.
var signatureHexes = map[string][2]int{
	TannerySite: {1, 0}, LibrarySite: {1, -1}, FerrySite: {2, 0}, CastleSite: {3, 0},
}

// signatureRules lists, for each site, what its Go rules need from a pack.
var signatureRules = map[string]struct {
	foeKinds []string
	feature  Action
	ledger   bool
	text     []string
	story    []string
}{
	TannerySite: {foeKinds: []string{"vat-troll"},
		text: []string{"troll_fell", "troll_rose", "troll_rose_title", "troll_risen_name", "troll_stirs", "troll_stirs_title"}},
	LibrarySite: {feature: MoveBookcase, ledger: true, text: []string{"bookcase_moved", "ledger_recovered"}},
	FerrySite:   {feature: LowerPortcullis, text: []string{"portcullis_lowered"}},
	CastleSite: {foeKinds: []string{"sunbreak-dragon"},
		text: []string{"dragon_breath_windup", "dragon_breath_hit", "dragon_breath_missed"}},
	AmbushSite: {story: []string{"slain", "withdrew", "defeated"}},
}

var (
	rescueText  = []string{"crew_safe", "crew_safe_clear", "escaped"}
	rescueStory = []string{"slain", "fled", "partial", "withdrew", "defeated", "lost"}
	placeholder = regexp.MustCompile(`\{[^{}]*\}`)
	versionText = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

// LoadSignaturePack reads and checks a pack. Every site the rules know must
// be present, every map must let the company reach everyone in it, and every
// line the rules speak must be written.
func LoadSignaturePack(data []byte) (SignaturePack, error) {
	var pack SignaturePack
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&pack); err != nil {
		return SignaturePack{}, fmt.Errorf("decode signature pack: %w", err)
	}
	if d.Decode(new(any)) != io.EOF || pack.Schema != SignatureSchema {
		return SignaturePack{}, fmt.Errorf("expected one %s pack", SignatureSchema)
	}
	if !versionText.MatchString(pack.Version) {
		return SignaturePack{}, fmt.Errorf("version %q must look like 1.2.3", pack.Version)
	}
	for _, outcome := range []Outcome{Departed, Withdrew, Defeated} {
		if err := checkLine("headline "+string(outcome), pack.Headlines[string(outcome)], "{site}"); err != nil {
			return SignaturePack{}, err
		}
	}
	seen := make(map[string]bool)
	for _, site := range pack.Sites {
		if _, known := signatureRules[site.ID]; !known {
			return SignaturePack{}, fmt.Errorf("unknown site %q: a new site needs rules and art in the program", site.ID)
		}
		if seen[site.ID] {
			return SignaturePack{}, fmt.Errorf("site %q appears twice", site.ID)
		}
		seen[site.ID] = true
		if err := site.validate(); err != nil {
			return SignaturePack{}, fmt.Errorf("%s: %w", site.ID, err)
		}
	}
	for id := range signatureRules {
		if !seen[id] {
			return SignaturePack{}, fmt.Errorf("the pack is missing site %q", id)
		}
	}
	return pack, nil
}

func checkLine(name, text string, allowed ...string) error {
	if !orchardText(text) {
		return fmt.Errorf("%s must be written on one line", name)
	}
	for _, found := range placeholder.FindAllString(text, -1) {
		if !slices.Contains(allowed, found) {
			return fmt.Errorf("%s uses %s; it may use %s", name, found, strings.Join(allowed, ", "))
		}
	}
	return nil
}

func (l SignatureLayout) validate() error {
	rules := signatureRules[l.ID]
	for name, text := range map[string]string{"name": l.Name, "objective": l.Objective, "arrival": l.Arrival} {
		if err := checkLine(name, text); err != nil {
			return err
		}
	}
	if l.ID != AmbushSite {
		for _, route := range l.Routes {
			if err := checkLine("route", route); err != nil {
				return err
			}
		}
	}
	for y, row := range l.Terrain {
		if len(row) != Width {
			return fmt.Errorf("terrain row %d must be %d squares wide", y+1, Width)
		}
		for _, tile := range row {
			if !strings.ContainsRune("#.,r", tile) {
				return fmt.Errorf("terrain row %d has unknown square %q", y+1, tile)
			}
		}
	}
	state := State{Signature: &SignatureState{Site: l.ID, Layout: &l}}
	for _, exit := range l.Exits {
		if exit.X != 1 || exit.Y < 2 || exit.Y >= Height || l.Terrain[exit.Y-1][0] == '#' {
			return fmt.Errorf("exit %+v must be an open square on the west wall", exit)
		}
	}
	used := make(map[Point]string)
	ids := make(map[string]bool)
	figures := append(slices.Clone(l.Crew), l.Foes...)
	if len(l.Foes) == 0 || l.ID != AmbushSite && len(l.Crew) == 0 {
		return fmt.Errorf("a site needs foes, and a rescue needs someone to rescue")
	}
	for _, f := range figures {
		if f.ID == "" || ids[f.ID] {
			return fmt.Errorf("figure IDs must be present and different: %q", f.ID)
		}
		ids[f.ID] = true
		if err := checkLine("figure name", f.Name); err != nil {
			return err
		}
		if !TileAt(state, f.At).Passable || used[f.At] != "" {
			return fmt.Errorf("%s must stand on an open square of its own", f.ID)
		}
		used[f.At] = f.ID
		if f.HP < 1 || f.HP > 99 {
			return fmt.Errorf("%s needs between 1 and 99 hit points", f.ID)
		}
	}
	for _, f := range l.Foes {
		if f.Kind == "" || f.Defense < 1 || f.Defense > 30 || f.AP < 1 || f.AP > 12 {
			return fmt.Errorf("foe %s needs a kind, a defense of 1 to 30 and 1 to 12 action points", f.ID)
		}
	}
	for _, kind := range rules.foeKinds {
		if !slices.ContainsFunc(l.Foes, func(f SignatureFigure) bool { return f.Kind == kind }) {
			return fmt.Errorf("the site's rules need a %s", kind)
		}
	}
	if rules.feature != "" {
		f := l.Fixture
		if f == nil || f.Feature != rules.feature || f.Object == "" || !TileAt(state, f.At).Passable || f.Toggle == f.At {
			return fmt.Errorf("the site needs its %s fixture", rules.feature)
		}
	} else if l.Fixture != nil {
		return fmt.Errorf("the site has no fixture rules")
	}
	if rules.ledger != (l.Ledger != nil) {
		return fmt.Errorf("only the Lantern Archive keeps a ledger")
	}
	needText := rules.text
	needStory := rules.story
	if l.ID != AmbushSite {
		needText = append(slices.Clone(rescueText), needText...)
		needStory = rescueStory
	}
	for _, key := range append(needText, "escaped") {
		if err := checkLine("text "+key, l.Text[key], "{name}"); err != nil {
			return err
		}
	}
	for _, key := range needStory {
		if err := checkLine("story "+key, l.Story[key], "{who}"); err != nil {
			return err
		}
	}
	for outcome, line := range l.Headlines {
		if err := checkLine("headline "+outcome, line, "{site}"); err != nil {
			return err
		}
	}
	for _, approach := range []Approach{SignatureNorth, SignatureSouth} {
		for _, slot := range signaturePositions(approach) {
			if !TileAt(state, slot).Passable || used[slot] != "" {
				return fmt.Errorf("the %s entrance is blocked at %+v", approach, slot)
			}
		}
		reachable := findPaths(state, signaturePositions(approach)[0], roomCostLimit)
		targets := []Point{l.Exits[0], l.Exits[1]}
		for _, f := range figures {
			targets = append(targets, f.At)
		}
		for _, at := range targets {
			if _, ok := reachable.to(at); !ok {
				return fmt.Errorf("%+v cannot be reached from the %s entrance", at, approach)
			}
		}
	}
	return nil
}

func (l SignatureLayout) site() SignatureSite {
	return SignatureSite{ID: l.ID, Name: l.Name, Objective: l.Objective, Arrival: l.Arrival, Routes: l.Routes,
		Hex: signatureHexes[l.ID]}
}

// RescueSites lists the sites a ruler can visit, without the roadside ambush.
func (p SignaturePack) RescueSites() []SignatureSite {
	var sites []SignatureSite
	for _, layout := range p.Sites {
		if layout.ID != AmbushSite {
			sites = append(sites, layout.site())
		}
	}
	return sites
}

func (p SignaturePack) layout(id string) (SignatureLayout, bool) {
	i := slices.IndexFunc(p.Sites, func(l SignatureLayout) bool { return l.ID == id })
	if i < 0 {
		return SignatureLayout{}, false
	}
	layout := p.Sites[i]
	headlines := make(map[string]string, len(p.Headlines))
	for outcome, line := range p.Headlines {
		headlines[outcome] = line
	}
	for outcome, line := range layout.Headlines {
		headlines[outcome] = line
	}
	layout.Headlines = headlines
	return layout, true
}

// line fills a pack line's {name}, {who} or {site}.
func (l SignatureLayout) line(key string, kind map[string]string, values map[string]string) string {
	text := kind[key]
	for name, value := range values {
		text = strings.ReplaceAll(text, "{"+name+"}", value)
	}
	return text
}

func (l SignatureLayout) say(key, name string) string {
	return l.line(key, l.Text, map[string]string{"name": name})
}

func (l SignatureLayout) actors() (crew, foes []Actor) {
	for _, f := range l.Crew {
		crew = append(crew, Actor{ID: f.ID, Name: f.Name, Kind: "engineer", Team: Crew, At: f.At,
			HP: f.HP, MaxHP: max(7, f.HP), Defense: 10, MaxAP: 5, Crew: Waiting})
	}
	for _, f := range l.Foes {
		foes = append(foes, Actor{ID: f.ID, Name: f.Name, Kind: f.Kind, Team: Foes, At: f.At,
			HP: f.HP, MaxHP: f.HP, Defense: f.Defense, MaxAP: f.AP})
	}
	return crew, foes
}

// ending tells how the encounter ended, by name, in the pack's words.
func (l SignatureLayout) ending(result Result, actors []Actor) (string, []string) {
	headline := l.line(string(result.Outcome), l.Headlines, map[string]string{"site": l.Name})
	tell := func(key string, names []string) string {
		return l.line(key, l.Story, map[string]string{"who": nameList(names)})
	}
	if l.ID == AmbushSite {
		key := map[Outcome]string{Departed: "slain", Defeated: "defeated"}[result.Outcome]
		if key == "" {
			key = "withdrew"
		}
		return headline, []string{tell(key, nil)}
	}
	var waiting []string
	for _, a := range actors {
		if a.Team == Crew && a.Crew != Safe && a.Condition() == Conscious {
			waiting = append(waiting, a.Name)
		}
	}
	if len(waiting) == 0 {
		waiting = []string{"the one you came for"}
	}
	var story []string
	switch {
	case result.Outcome == Departed && len(result.Rescued) > 0:
		if result.FoesSlain {
			story = append(story, tell("slain", result.Rescued))
		} else {
			story = append(story, tell("fled", result.Rescued))
		}
	case len(result.Rescued) > 0:
		story = append(story, tell("partial", result.Rescued))
	case len(result.Lost) > 0:
	case result.Outcome == Defeated:
		story = append(story, tell("defeated", waiting))
	default:
		story = append(story, tell("withdrew", waiting))
	}
	if len(result.Lost) > 0 {
		story = append(story, tell("lost", result.Lost))
	}
	return headline, story
}

func nameList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
}
