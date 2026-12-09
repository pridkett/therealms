package expedition

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/content"
)

//go:embed pump-house.json
var pumpHouseData []byte

var pumpHouse = sync.OnceValues(func() (content.Pack, error) {
	return ValidateContent(pumpHouseData)
})

// ValidateContent checks candidate data against the registered assets and the
// current expedition rules. It does not change the pack used by the worker.
func ValidateContent(data []byte) (content.Pack, error) {
	pack, err := content.Load(data, art.WestgateAssets, content.Rules{
		Version: "1.0.0", Width: Width, Height: Height,
		Actions: map[string]bool{string(Move): true, string(Attack): true, string(Defend): true, "shove": true, string(OfferSafePassage): true},
		Interactions: map[string]string{
			string(WedgeChain): ChainID, string(FreePin): PinID,
			string(TurnWinch): WinchID, string(OpenLocker): LockerID,
		},
		Cues: map[string]bool{"locking-pin": true, "gate-rush": true},
	})
	if err != nil {
		return content.Pack{}, err
	}
	for _, id := range []string{ChainID, PinID, WinchID, LockerID} {
		if pack.Features[id].Target != id {
			return content.Pack{}, fmt.Errorf("pump-house encounter is missing required interaction %q", id)
		}
	}
	for _, id := range []string{"mooring-drake", "reed-slinger", "engineer", "toll-collector"} {
		if pack.Creatures[id].Name == "" {
			return content.Pack{}, fmt.Errorf("pump-house encounter is missing required creature %q", id)
		}
	}
	if pack.Encounters["pump-house"].Name == "" {
		return content.Pack{}, fmt.Errorf("pack is missing encounter %q", "pump-house")
	}
	return pack, nil
}

// BuiltInContent returns validated metadata without exposing the active data
// for mutation.
func BuiltInContent() (content.Pack, error) {
	return ValidateContent(pumpHouseData)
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
		ID: id, Name: name, Kind: kind, Team: team, At: at,
		HP: c.HP, MaxHP: c.HP, Defense: c.Defense, MaxAP: c.AP,
		Motive: c.Motive, Morale: c.Morale,
	}
}

func interaction(id string) content.Interaction {
	pack, _ := pumpHouse()
	return pack.Features[id]
}

func (b *battle) interactEvent(event, actorID, id string) {
	feature := interaction(id)
	b.emit(event, actorID, feature.Target, point(feature.At), 0, feature.Text, feature.Sound)
}
