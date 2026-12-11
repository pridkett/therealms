package expedition

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/content"
)

const (
	OrchardSchema     = "realms.orchard-pack.v1"
	OrchardSite       = "drowned-orchard"
	OrchardStair      = "maintenance-stair"
	OrchardSpillway   = "spillway"
	OrchardInspection = "inspect-lining"
	OrchardSalvage    = "salvage-basket"
	OrchardBridge     = "toll-crossing"
	OrchardShelter    = "orchard-shelter"

	ApproachOrchardUpper Approach = "orchard-upper"
	ApproachOrchardLower Approach = "orchard-lower"
)

//go:embed drowned-orchard.json
var orchardData []byte

var BuiltinOrchard = sync.OnceValues(func() (OrchardPack, error) { return LoadOrchardPack(orchardData) })

type OrchardPack struct {
	Manifest content.Pack  `json:"manifest"`
	Layout   OrchardLayout `json:"layout"`
}

type OrchardLayout struct {
	Terrain       []string              `json:"terrain"`
	Entrances     map[Approach][][2]int `json:"entrances"`
	Keeper        [2]int                `json:"keeper"`
	Boar          [2]int                `json:"boar"`
	UpperGate     [2]int                `json:"upper_gate"`
	Exit          [2]int                `json:"exit"`
	Shelter       [2]int                `json:"shelter"`
	Workers       [][2]int              `json:"workers"`
	WorkerNames   []string              `json:"worker_names"`
	ReliefNames   []string              `json:"relief_names"`
	Complications []string              `json:"complications"`
}

func LoadOrchardPack(data []byte) (OrchardPack, error) {
	var source struct {
		Schema   string          `json:"schema"`
		Manifest json.RawMessage `json:"manifest"`
		Layout   OrchardLayout   `json:"layout"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&source); err != nil {
		return OrchardPack{}, fmt.Errorf("decode orchard pack: %w", err)
	}
	if d.Decode(new(any)) != io.EOF || source.Schema != OrchardSchema {
		return OrchardPack{}, fmt.Errorf("expected one %s pack", OrchardSchema)
	}
	manifest, err := content.Load(source.Manifest, art.OrchardAssets, content.Rules{
		Version: "1.0.0", Width: Width, Height: Height, Figure: CheckFigure,
		Actions: map[string]bool{string(Move): true, string(Attack): true, string(OfferSafePassage): true},
		Interactions: map[string]string{
			string(FreePin): OrchardStair, string(TurnWinch): OrchardSpillway,
			string(TestLever): OrchardInspection, string(OpenLocker): OrchardSalvage,
		},
		Cues: map[string]bool{"locking-pin": true, "gate-rush": true},
	})
	if err != nil {
		return OrchardPack{}, err
	}
	pack := OrchardPack{Manifest: manifest, Layout: source.Layout}
	if err := pack.validate(); err != nil {
		return OrchardPack{}, fmt.Errorf("orchard %s: %w", manifest.Version, err)
	}
	return pack, nil
}

func (p OrchardPack) validate() error {
	layout := p.Layout
	if p.Manifest.Namespace != OrchardSite || !orchardText(p.Manifest.Encounters[OrchardSite].Name) {
		return fmt.Errorf("manifest must define the %s site", OrchardSite)
	}
	if p.Manifest.Assets[p.Manifest.Encounters[OrchardSite].Map].Path != "tiles/drowned-orchard/tiles.png" {
		return fmt.Errorf("the orchard map must bind the installed orchard atlas")
	}
	for _, id := range []string{"orchard-keeper", "reed-boar", "orchard-pruner"} {
		if !orchardText(p.Manifest.Creatures[id].Name) {
			return fmt.Errorf("missing creature %q", id)
		}
	}
	for _, id := range []string{OrchardStair, OrchardSpillway, OrchardInspection, OrchardSalvage} {
		if p.Manifest.Features[id].Target != id || !orchardText(p.Manifest.Features[id].Text) {
			return fmt.Errorf("missing feature %q", id)
		}
	}
	if len(layout.Terrain) < 3 || len(layout.Terrain) > Height || len(layout.Terrain[0]) < 3 || len(layout.Terrain[0]) > Width {
		return fmt.Errorf("terrain must fit the tactical board")
	}
	for _, row := range layout.Terrain {
		if len(row) != len(layout.Terrain[0]) {
			return fmt.Errorf("terrain rows have different widths")
		}
		for _, tile := range row {
			if !slices.Contains([]rune{'#', '.', ',', '~'}, tile) {
				return fmt.Errorf("unknown terrain %q", tile)
			}
		}
	}
	if len(layout.Workers) != 2 || len(layout.WorkerNames) != 2 || len(layout.ReliefNames) != 2 || len(layout.Complications) == 0 {
		return fmt.Errorf("define two workers, two relief names, and at least one complication")
	}
	if p.Manifest.Features[OrchardSpillway].At != p.Manifest.Features[OrchardInspection].At {
		return fmt.Errorf("the inspection must use the spillway square")
	}
	for _, name := range append(slices.Clone(layout.WorkerNames), layout.ReliefNames...) {
		if !orchardText(name) {
			return fmt.Errorf("pruner names must be present")
		}
	}
	for _, complication := range layout.Complications {
		if !slices.Contains([]string{"rain-marks", "toll-watch", "boar-in-brush"}, complication) {
			return fmt.Errorf("unknown complication %q", complication)
		}
	}
	return p.validateRoutes()
}

func orchardText(text string) bool {
	return strings.TrimSpace(text) != "" && strings.IndexFunc(text, func(r rune) bool {
		return !unicode.IsPrint(r) || unicode.Is(unicode.Cf, r)
	}) < 0
}
