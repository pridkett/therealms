// Package marketpack holds the words of the valley's trade: the Routes
// screen's guidance, wagon names, the market factors who keep each neutral
// market, what each good is for, and the story of the drowned ford. The
// program supplies prices, stock and rules; a pack supplies every sentence a
// player reads about them, so wording changes without a rebuild.
package marketpack

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
)

// Schema identifies a market pack, installed with `therealms content install`.
const Schema = "realms.market-pack.v1"

//go:embed old-march.json
var builtinData []byte

var builtin = sync.OnceValues(func() (Pack, error) { return Load(builtinData) })

// Builtin is the pack shipped with the program.
func Builtin() (Pack, error) { return builtin() }

// MustBuiltin is the shipped pack; it panics only if the program was built
// with a broken pack, which the package tests rule out.
func MustBuiltin() Pack {
	pack, err := Builtin()
	if err != nil {
		panic(err)
	}
	return pack
}

type Pack struct {
	Schema  string `json:"schema"`
	Version string `json:"version"`
	Origin  string `json:"origin"`
	Routes  Routes `json:"routes"`
	// WagonNames gives each wagon a name its owner can remember. A wagon
	// keeps its name for good: it is chosen from the wagon's serial number.
	WagonNames []string          `json:"wagon_names"`
	Markets    map[string]Market `json:"markets"`
	// Hubs are the factors of the generated March Markets further east. The
	// program decides each hub's specialty; a hub takes a factor whose
	// specialty matches, in turn.
	Hubs  []Market        `json:"hubs"`
	Goods map[string]Good `json:"goods"`
	Ford  Ford            `json:"ford"`
}

// Routes is the Routes and caravans screen's guidance.
type Routes struct {
	Title string `json:"title"`
	Intro string `json:"intro"`
	// Sections name the screen's groups: wagons, markets, sites,
	// troubles, trade and watches.
	Sections map[string]string `json:"sections"`
	// Status describes a wagon by its phase. Placeholders: {place},
	// {destination}, {cargo} and {eta}. Two more entries name places:
	// open_country and site, with {distance}, {direction}, {home} and
	// {resource}.
	Status map[string]string `json:"status"`
	// Empty explains a section with nothing in it yet.
	Empty map[string]string `json:"empty"`
}

// Market is the person who keeps a neutral market and how they greet a
// ruler's agent.
type Market struct {
	Name     string `json:"name,omitempty"`
	Factor   string `json:"factor"`
	Role     string `json:"role"`
	Greeting string `json:"greeting"`
	About    string `json:"about"`
	// Specialty is the good a market hub has in plenty and sells cheaply.
	Specialty string `json:"specialty,omitempty"`
	// Portrait names existing art to show beside the factor.
	Portrait string `json:"portrait,omitempty"`
}

// Good says what a good is for. Need and Spare are templates with
// {project}, {need}, {have} and {good}.
type Good struct {
	Use   string `json:"use"`
	Need  string `json:"need"`
	Spare string `json:"spare"`
}

// Ford is the grain road quest: who reported the washed-out crossing, what
// is at stake, the ways to resolve it, and the letters it sends.
type Ford struct {
	Title    string `json:"title"`
	Reporter string `json:"reporter"`
	Report   string `json:"report"`
	Stakes   string `json:"stakes"`
	// Stages describe the quest as it stands: quiet, one_loss, disrupted,
	// repaired and escorted.
	Stages      map[string]string `json:"stages"`
	Resolutions FordResolutions   `json:"resolutions"`
	// Notices are the letters the March Trade Office sends: escort, loss,
	// disrupted and repaired.
	Notices map[string]Notice `json:"notices"`
}

type FordResolutions struct {
	Guard  string `json:"guard"`
	Repair string `json:"repair"`
	Abbey  string `json:"abbey"`
}

type Notice struct {
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

var version = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Load reads and checks a pack.
func Load(data []byte) (Pack, error) {
	var pack Pack
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&pack); err != nil {
		return Pack{}, fmt.Errorf("decode market pack: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return Pack{}, fmt.Errorf("market pack has trailing data")
	}
	if pack.Schema != Schema || !version.MatchString(pack.Version) || strings.TrimSpace(pack.Origin) == "" {
		return Pack{}, fmt.Errorf("market pack has an invalid schema, version or origin")
	}
	return pack, pack.validate()
}

func (p Pack) validate() error {
	need := func(what, text string) error {
		if strings.TrimSpace(text) == "" {
			return fmt.Errorf("market pack is missing %s", what)
		}
		return nil
	}
	checks := []struct{ what, text string }{
		{"the routes title", p.Routes.Title}, {"the routes intro", p.Routes.Intro},
		{"the ford title", p.Ford.Title}, {"the ford reporter", p.Ford.Reporter},
		{"the ford report", p.Ford.Report}, {"the ford stakes", p.Ford.Stakes},
		{"the guard resolution", p.Ford.Resolutions.Guard}, {"the repair resolution", p.Ford.Resolutions.Repair},
		{"the abbey resolution", p.Ford.Resolutions.Abbey},
	}
	for _, key := range []string{"wagons", "markets", "sites", "troubles", "trade", "watches"} {
		checks = append(checks, struct{ what, text string }{"section " + key, p.Routes.Sections[key]})
	}
	for _, key := range []string{"available", "carrying_trade", "fetching_trade", "returning", "surveying",
		"wandering", "captured", "stopped", "carrying_settlers", "delivering_supplies", "battle", "open_country", "site"} {
		checks = append(checks, struct{ what, text string }{"wagon status " + key, p.Routes.Status[key]})
	}
	for _, key := range []string{"quiet", "one_loss", "disrupted", "repaired"} {
		checks = append(checks, struct{ what, text string }{"ford stage " + key, p.Ford.Stages[key]})
	}
	for _, key := range []string{"escort", "loss", "disrupted", "repaired"} {
		n := p.Ford.Notices[key]
		checks = append(checks, struct{ what, text string }{"ford notice " + key, n.Subject},
			struct{ what, text string }{"ford notice text " + key, n.Text})
	}
	for _, good := range []string{"grain", "timber", "stone"} {
		g := p.Goods[good]
		checks = append(checks, struct{ what, text string }{good + " use", g.Use},
			struct{ what, text string }{good + " need", g.Need}, struct{ what, text string }{good + " spare", g.Spare})
	}
	for _, id := range []string{"old-march-market", "lantern-abbey"} {
		m := p.Markets[id]
		checks = append(checks, struct{ what, text string }{id + " factor", m.Factor},
			struct{ what, text string }{id + " greeting", m.Greeting}, struct{ what, text string }{id + " about", m.About})
	}
	for _, c := range checks {
		if err := need(c.what, c.text); err != nil {
			return err
		}
	}
	if len(p.WagonNames) == 0 {
		return fmt.Errorf("market pack has no wagon names")
	}
	if len(p.Hubs) == 0 {
		return fmt.Errorf("market pack has no market hub factors")
	}
	for i, hub := range p.Hubs {
		if hub.Factor == "" || hub.Greeting == "" || hub.About == "" || !isGood(hub.Specialty) {
			return fmt.Errorf("market hub %d needs a factor, greeting, about and a specialty of grain, timber or stone", i+1)
		}
	}
	for _, good := range []string{"grain", "timber", "stone"} {
		if len(p.hubs(good)) == 0 {
			return fmt.Errorf("market pack has no hub factor for a %s market", good)
		}
	}
	return nil
}

func isGood(good string) bool { return good == "grain" || good == "timber" || good == "stone" }

// WagonName is the name a wagon carries, from its serial number.
func (p Pack) WagonName(serial int64) string {
	if len(p.WagonNames) == 0 || serial < 1 {
		return ""
	}
	name := p.WagonNames[(serial-1)%int64(len(p.WagonNames))]
	if lap := (serial - 1) / int64(len(p.WagonNames)); lap > 0 {
		name += fmt.Sprintf(" %s", roman(int(lap)+1))
	}
	return name
}

// Hub is the factor of the generated March Market with this number (2 and
// up) and specialty. Hubs sharing a specialty take its factors in turn.
func (p Pack) Hub(number int, specialty string) Market {
	candidates := p.hubs(specialty)
	if len(candidates) == 0 || number < 2 {
		return Market{}
	}
	return candidates[(number-2)/3%len(candidates)]
}

func (p Pack) hubs(specialty string) []Market {
	var out []Market
	for _, hub := range p.Hubs {
		if hub.Specialty == specialty {
			out = append(out, hub)
		}
	}
	return out
}

// Fill replaces {name} placeholders with values given as name, value pairs.
func Fill(template string, pairs ...string) string {
	args := make([]string, 0, len(pairs))
	for i := 0; i+1 < len(pairs); i += 2 {
		args = append(args, "{"+pairs[i]+"}", pairs[i+1])
	}
	return strings.NewReplacer(args...).Replace(template)
}

func roman(n int) string {
	numerals := []struct {
		value  int
		symbol string
	}{{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	var b strings.Builder
	for _, numeral := range numerals {
		for n >= numeral.value {
			b.WriteString(numeral.symbol)
			n -= numeral.value
		}
	}
	return b.String()
}
