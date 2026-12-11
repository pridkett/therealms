package expedition

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/content"
)

//go:embed pump-house.json
var pumpHouseData []byte

const (
	WestgateNamespace    = "westgate"
	LegacyWestgatePack   = "1.0.0"
	BuiltinWestgatePack  = "1.1.0"
	WestgateRulesVersion = "1.0.0"
)

var legacyPumpHouse = sync.OnceValues(func() (content.Pack, error) {
	return compileWestgatePack(pumpHouseData)
})

var pumpHouse = sync.OnceValues(func() (content.Pack, error) {
	return BuiltInContent()
})

// ValidateContent checks candidate data against the registered assets and the
// current expedition rules. It does not change the pack used by the worker.
func ValidateContent(data []byte) (content.Pack, error) {
	pack, err := compileWestgatePack(data)
	if err != nil {
		return content.Pack{}, err
	}
	legacy, err := legacyPumpHouse()
	if err != nil {
		return content.Pack{}, err
	}
	if pack.Namespace != WestgateNamespace {
		return content.Pack{}, fmt.Errorf("pack %q must use the %q namespace", pack.Namespace, WestgateNamespace)
	}
	for _, id := range []string{ChainID, PinID, WinchID, LockerID} {
		feature, found := pack.Features[id]
		if !found || feature.Target != id {
			return content.Pack{}, fmt.Errorf("pump-house encounter is missing required interaction %q", id)
		}
		if feature.At != legacy.Features[id].At || feature.Action != legacy.Features[id].Action {
			return content.Pack{}, fmt.Errorf("interaction %q changes the pump-house position or action binding", id)
		}
		if pack.Assets[feature.Asset] != legacy.Assets[legacy.Features[id].Asset] {
			return content.Pack{}, fmt.Errorf("interaction %q changes its art binding", id)
		}
	}
	for _, id := range []string{"mooring-drake", "reed-slinger", "silt-runner", "engineer", "toll-collector"} {
		creature := pack.Creatures[id]
		original := legacy.Creatures[id]
		if creature.Name == "" {
			return content.Pack{}, fmt.Errorf("pump-house encounter is missing required creature %q", id)
		}
		if pack.Assets[creature.Pieces] != legacy.Assets[original.Pieces] || pack.Assets[creature.Portrait] != legacy.Assets[original.Portrait] {
			return content.Pack{}, fmt.Errorf("creature %q changes its art binding", id)
		}
		if !slices.Equal(creature.Actions, original.Actions) {
			return content.Pack{}, fmt.Errorf("creature %q changes its engine action bindings", id)
		}
	}
	encounter, known := pack.Encounters["pump-house"]
	if !known {
		return content.Pack{}, fmt.Errorf("pack is missing encounter %q", "pump-house")
	}
	if pack.Assets[encounter.Map] != legacy.Assets[legacy.Encounters["pump-house"].Map] {
		return content.Pack{}, fmt.Errorf("pump-house replacement changes the map asset binding")
	}
	original := legacy.Encounters["pump-house"]
	if !slices.Equal(encounter.Approaches, original.Approaches) || !slices.Equal(encounter.Creatures, original.Creatures) ||
		!slices.Equal(encounter.Features, original.Features) {
		return content.Pack{}, fmt.Errorf("pump-house replacement changes its approaches, creatures or fixtures")
	}
	return pack, nil
}

func compileWestgatePack(data []byte) (content.Pack, error) {
	return content.Load(data, art.WestgateAssets, content.Rules{
		Version: WestgateRulesVersion, Width: Width, Height: Height, Figure: CheckFigure,
		Actions: map[string]bool{string(Move): true, string(Attack): true, string(Defend): true, "shove": true, string(OfferSafePassage): true},
		Interactions: map[string]string{
			string(WedgeChain): ChainID, string(FreePin): PinID,
			string(TurnWinch): WinchID, string(OpenLocker): LockerID,
		},
		Cues: map[string]bool{"locking-pin": true, "gate-rush": true},
	})
}

// BuiltInContent returns validated metadata without exposing the active data
// for mutation.
func BuiltInContent() (content.Pack, error) {
	var pack content.Pack
	if err := json.Unmarshal(pumpHouseData, &pack); err != nil {
		return content.Pack{}, err
	}
	pack.Version = BuiltinWestgatePack
	collector := pack.Creatures["toll-collector"]
	collector.Name, collector.Script = "Alda the toll collector", "alda-escape"
	pack.Creatures["toll-collector"] = collector
	pack.Scripts = map[string]string{"alda-escape": `def resolve(scene):
    if scene["hp"] <= 3:
        return {"effect": "escape", "message": "Alda drops the toll staff and flees."}
    return None
`}
	data, err := json.Marshal(pack)
	if err != nil {
		return content.Pack{}, err
	}
	return ValidateContent(data)
}

func IsBuiltinContent(namespace, version string) bool {
	return namespace == "" && version == "" || namespace == WestgateNamespace &&
		(version == LegacyWestgatePack || version == BuiltinWestgatePack)
}

// WithContent binds the immutable stored version to a decoded encounter. The
// pointer is transient. The namespace and version in State remain durable.
func (s State) WithContent(pack content.Pack) (State, error) {
	if s.PackNamespace != pack.Namespace || s.PackVersion != pack.Version {
		return s, fmt.Errorf("content for saved expedition %s@%s is unavailable", s.PackNamespace, s.PackVersion)
	}
	s.content = &pack
	return s, nil
}

func (s State) contentPack() (content.Pack, error) {
	if s.Orchard != nil {
		pack := s.Orchard.Pack.Manifest
		if s.PackNamespace == OrchardSite && pack.Namespace == s.PackNamespace && pack.Version == s.PackVersion {
			return pack, nil
		}
		return content.Pack{}, fmt.Errorf("content for saved orchard %s@%s is unavailable", s.PackNamespace, s.PackVersion)
	}
	if s.content != nil {
		return *s.content, nil
	}
	switch {
	case s.PackNamespace == "" && s.PackVersion == "", s.PackNamespace == WestgateNamespace && s.PackVersion == LegacyWestgatePack:
		return legacyPumpHouse()
	case s.PackNamespace == WestgateNamespace && s.PackVersion == BuiltinWestgatePack:
		return pumpHouse()
	default:
		return content.Pack{}, fmt.Errorf("content for saved expedition %s@%s is unavailable", s.PackNamespace, s.PackVersion)
	}
}

func point(raw [2]int) Point {
	return Point{X: raw[0], Y: raw[1]}
}

func wildActor(pack content.Pack, definition, id, name, kind string, team Team, at Point) Actor {
	c := pack.Creatures[definition]
	if name == "" {
		name = c.Name
	}
	return Actor{
		ID: id, Name: name, Kind: kind, Team: team, At: at, Definition: definition,
		HP: c.HP, MaxHP: c.HP, Defense: c.Defense, MaxAP: c.AP,
		Motive: c.Motive, Morale: c.Morale, Figure: c.Figure,
	}
}

func interaction(id string) content.Interaction {
	pack, _ := legacyPumpHouse()
	return pack.Features[id]
}

func (b *battle) interactEvent(event, actorID, id, message string) {
	pack, _ := b.state.contentPack()
	feature := pack.Features[id]
	if message == "" {
		message = feature.Text
	}
	b.emit(event, actorID, feature.Target, point(feature.At), 0, message, feature.Sound)
}
