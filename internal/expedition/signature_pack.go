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

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/content"
)

// SignatureSchema identifies a pack of signature encounter sites. A pack
// holds each site: where it sits on the overland map, its room, the people
// in it, how its foes behave, its look, and every word it says. The program
// supplies the behaviours a pack can choose from and the art it can draw.
const (
	SignatureSchema = "realms.signature-pack.v2"
	// signatureSchemaV1 packs named a fixed set of sites. They still load.
	signatureSchemaV1 = "realms.signature-pack.v1"
)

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
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Objective string    `json:"objective"`
	Arrival   string    `json:"arrival"`
	Routes    [2]string `json:"routes,omitempty"`
	// Hex places the site on the overland map, as axial q and r.
	Hex [2]int `json:"hex"`
	// Look chooses the room's tiles; Outdoors gives the first-person view
	// open sky; Briefing names the picture on the site's briefing.
	Look      string            `json:"look"`
	Outdoors  bool              `json:"outdoors,omitempty"`
	Briefing  string            `json:"briefing,omitempty"`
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
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind chooses a foe's picture and weapon from the program's bestiary.
	Kind    string `json:"kind,omitempty"`
	At      Point  `json:"at"`
	HP      int    `json:"hp"`
	Defense int    `json:"defense,omitempty"`
	AP      int    `json:"ap,omitempty"`
	// XP is the combat experience the company earns for defeating the foe.
	XP int `json:"xp,omitempty"`
	// Traits give a foe a behaviour: see signatureTraits.
	Traits []string `json:"traits,omitempty"`
	// Figure draws a person from the heroes' parts.
	Figure *content.Figure `json:"figure,omitempty"`
}

// SignatureFixture is something in the room the company can work: a
// bookcase that rolls aside to open a square, or a portcullis that drops to
// close one.
type SignatureFixture struct {
	At      Point  `json:"at"`
	Feature Action `json:"feature"`
	Object  string `json:"object"`
	Toggle  Point  `json:"toggle"`
}

const (
	// RisesOnce: the first time the foe falls it gets up again on its next
	// turn. The company is not told in advance.
	RisesOnce = "rises-once"
	// Breath: the foe signals a band of fire one turn, then burns everyone
	// still in it. Window recesses shelter from it.
	Breath = "breath"
)

// signatureTraits are the behaviours a pack can give a foe, and the lines
// each needs.
var signatureTraits = map[string][]string{
	RisesOnce: {"rise_fell", "rise", "rise_title", "risen_name", "rise_heard", "rise_heard_title"},
	Breath:    {"breath_windup", "breath_hit", "breath_missed"},
}

// signatureKinds are the foes the program can draw and arm in a rescue
// room; ambushKinds those it can draw on the road.
var (
	signatureKinds = []string{"vat-troll", "apparition", "bellwater-watch", "sunbreak-dragon"}
	ambushKinds    = []string{"runner"}
)

// signatureLooks are the room tile sets the program can draw.
var signatureLooks = []string{"tannery", "archive", "ferry", "castle"}

// signatureFixtures are the fixtures the program can work, and their objects.
var signatureFixtures = map[Action]string{MoveBookcase: "rolling-bookcase", LowerPortcullis: "portcullis-lever"}

// reservedSites name encounters that are not signature sites.
var reservedSites = []string{"westgate-pump-house", "drowned-orchard", "duel"}

var (
	rescueText  = []string{"crew_safe", "crew_safe_clear", "escaped"}
	rescueStory = []string{"slain", "fled", "partial", "withdrew", "defeated", "lost"}
	placeholder = regexp.MustCompile(`\{[^{}]*\}`)
	versionText = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	siteID      = regexp.MustCompile(`^[a-z][a-z0-9-]{2,39}$`)
)

// LoadSignaturePack reads and checks a pack. Every map must let the company
// reach everyone in it, and every line a site's behaviours speak must be
// written.
func LoadSignaturePack(data []byte) (SignaturePack, error) {
	var pack SignaturePack
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&pack); err != nil {
		return SignaturePack{}, fmt.Errorf("decode signature pack: %w", err)
	}
	if d.Decode(new(any)) != io.EOF || pack.Schema != SignatureSchema && pack.Schema != signatureSchemaV1 {
		return SignaturePack{}, fmt.Errorf("expected one %s pack", SignatureSchema)
	}
	if pack.Schema == signatureSchemaV1 {
		upgradeV1(&pack)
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
		if !siteID.MatchString(site.ID) || slices.Contains(reservedSites, site.ID) {
			return SignaturePack{}, fmt.Errorf("site ID %q must be 3 to 40 lowercase letters, digits and dashes, and not another encounter's", site.ID)
		}
		if seen[site.ID] {
			return SignaturePack{}, fmt.Errorf("site %q appears twice", site.ID)
		}
		seen[site.ID] = true
		if err := site.validate(); err != nil {
			return SignaturePack{}, fmt.Errorf("%s: %w", site.ID, err)
		}
	}
	if !seen[AmbushSite] {
		return SignaturePack{}, fmt.Errorf("the pack is missing site %q, which overland travel uses", AmbushSite)
	}
	if len(pack.Sites) < 2 {
		return SignaturePack{}, fmt.Errorf("the pack needs at least one rescue site")
	}
	return pack, nil
}

// upgradeV1 fills in what version 1 packs left to the program: each of the
// four original sites' place, look and behaviours.
func upgradeV1(pack *SignaturePack) {
	type original struct {
		hex      [2]int
		look     string
		outdoors bool
		briefing string
		traits   map[string][]string
		xp       map[string]int
	}
	known := map[string]original{
		TannerySite: {hex: [2]int{1, 0}, look: "tannery", briefing: "leather",
			traits: map[string][]string{"vat-troll": {RisesOnce}}, xp: map[string]int{"vat-troll": 60}},
		LibrarySite: {hex: [2]int{1, -1}, look: "archive", briefing: "prayer-book", xp: map[string]int{"apparition": 40}},
		FerrySite: {hex: [2]int{2, 0}, look: "ferry", outdoors: true, briefing: "shield",
			xp: map[string]int{"bellwater-watch": 40}},
		CastleSite: {hex: [2]int{3, 0}, look: "castle", briefing: "sword",
			traits: map[string][]string{"sunbreak-dragon": {Breath}}, xp: map[string]int{"sunbreak-dragon": 120}},
		AmbushSite: {xp: map[string]int{"runner": 15}},
	}
	renamed := map[string]string{
		"troll_fell": "rise_fell", "troll_rose": "rise", "troll_rose_title": "rise_title", "troll_risen_name": "risen_name",
		"troll_stirs": "rise_heard", "troll_stirs_title": "rise_heard_title", "dragon_breath_windup": "breath_windup",
		"dragon_breath_hit": "breath_hit", "dragon_breath_missed": "breath_missed",
		"bookcase_moved": "fixture_used", "portcullis_lowered": "fixture_used",
	}
	pack.Schema = SignatureSchema
	for i := range pack.Sites {
		site := &pack.Sites[i]
		o := known[site.ID]
		site.Hex, site.Look, site.Outdoors, site.Briefing = o.hex, o.look, o.outdoors, o.briefing
		text := make(map[string]string, len(site.Text))
		for key, line := range site.Text {
			if to, ok := renamed[key]; ok {
				key = to
			}
			text[key] = line
		}
		site.Text = text
		for j := range site.Foes {
			foe := &site.Foes[j]
			foe.Traits, foe.XP = o.traits[foe.Kind], o.xp[foe.Kind]
		}
	}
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
	ambush := l.ID == AmbushSite
	for name, text := range map[string]string{"name": l.Name, "objective": l.Objective, "arrival": l.Arrival} {
		if err := checkLine(name, text); err != nil {
			return err
		}
	}
	if !ambush {
		for _, route := range l.Routes {
			if err := checkLine("route", route); err != nil {
				return err
			}
		}
		if !slices.Contains(signatureLooks, l.Look) {
			return fmt.Errorf("look %q must be one of %s", l.Look, strings.Join(signatureLooks, ", "))
		}
		if _, err := art.FoundingItemReference(l.Briefing); err != nil {
			return fmt.Errorf("briefing picture: %w", err)
		}
		if abs(l.Hex[0]) > 30 || abs(l.Hex[1]) > 30 || abs(l.Hex[0]+l.Hex[1]) > 30 {
			return fmt.Errorf("hex %v is too far from the region's centre", l.Hex)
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
	if len(l.Foes) == 0 || !ambush && len(l.Crew) == 0 {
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
	needText := []string{"escaped"}
	if !ambush {
		needText = rescueText
	}
	for _, f := range append(slices.Clone(l.Foes), l.Crew...) {
		if f.Figure != nil {
			if err := CheckFigure(*f.Figure); err != nil {
				return fmt.Errorf("%s: %w", f.ID, err)
			}
		}
	}
	for _, f := range l.Foes {
		kinds := signatureKinds
		if ambush {
			kinds = ambushKinds
		}
		if !slices.Contains(kinds, f.Kind) {
			return fmt.Errorf("foe %s has kind %q; it must be one of %s", f.ID, f.Kind, strings.Join(kinds, ", "))
		}
		if f.Defense < 1 || f.Defense > 30 || f.AP < 1 || f.AP > 12 || f.XP < 0 || f.XP > 500 {
			return fmt.Errorf("foe %s needs a defense of 1 to 30, 1 to 12 action points and 0 to 500 xp", f.ID)
		}
		for _, trait := range f.Traits {
			lines, ok := signatureTraits[trait]
			if !ok {
				return fmt.Errorf("foe %s has unknown trait %q", f.ID, trait)
			}
			needText = append(needText, lines...)
		}
	}
	for _, f := range l.Crew {
		if f.Kind != "" || len(f.Traits) > 0 || f.XP != 0 {
			return fmt.Errorf("%s is someone to rescue and takes only a name, a square and hit points", f.ID)
		}
	}
	if f := l.Fixture; f != nil {
		object, ok := signatureFixtures[f.Feature]
		if !ok || f.Object != object {
			return fmt.Errorf("a fixture is a move_bookcase with a rolling-bookcase or a lower_portcullis with a portcullis-lever")
		}
		if !TileAt(state, f.At).Passable || f.Toggle == f.At || f.Toggle.X < 2 || f.Toggle.X >= Width || f.Toggle.Y < 2 || f.Toggle.Y >= Height {
			return fmt.Errorf("the fixture must stand on an open square and work another square inside the room")
		}
		needText = append(needText, "fixture_used")
	}
	if l.Ledger != nil {
		if !TileAt(state, *l.Ledger).Passable || used[*l.Ledger] != "" {
			return fmt.Errorf("the ledger must lie on an open, empty square")
		}
		needText = append(needText, "ledger_recovered")
	}
	needStory := []string{"slain", "withdrew", "defeated"}
	if !ambush {
		needStory = rescueStory
	}
	for _, key := range needText {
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
		if l.Ledger != nil {
			targets = append(targets, *l.Ledger)
		}
		for _, at := range targets {
			if _, ok := reachable.to(at); !ok {
				return fmt.Errorf("%+v cannot be reached from the %s entrance", at, approach)
			}
		}
	}
	return nil
}

// foe finds a foe's entry, for its behaviours. Behaviours stay on the
// server: a player sees the figure, not what it will do.
func (l SignatureLayout) foe(id string) SignatureFigure {
	i := slices.IndexFunc(l.Foes, func(f SignatureFigure) bool { return f.ID == id })
	if i < 0 {
		return SignatureFigure{}
	}
	return l.Foes[i]
}

func (l SignatureLayout) has(id, trait string) bool {
	return slices.Contains(l.foe(id).Traits, trait)
}

func (l SignatureLayout) objective() string {
	if l.ID == TannerySite {
		return l.Objective + " Defeat all foes and surviving civilians reach safety automatically."
	}
	return l.Objective
}

func (l SignatureLayout) site() SignatureSite {
	return SignatureSite{ID: l.ID, Name: l.Name, Objective: l.objective(), Arrival: l.Arrival, Routes: l.Routes,
		Hex: l.Hex, Briefing: l.Briefing}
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
			HP: f.HP, MaxHP: max(7, f.HP), Defense: 10, MaxAP: 5, Crew: Waiting, Figure: f.Figure})
	}
	for _, f := range l.Foes {
		foes = append(foes, Actor{ID: f.ID, Name: f.Name, Kind: f.Kind, Team: Foes, At: f.At,
			HP: f.HP, MaxHP: f.HP, Defense: f.Defense, MaxAP: f.AP, Figure: f.Figure})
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
