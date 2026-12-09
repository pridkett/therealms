package expedition

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/content"
)

func TestWestgateNamedTollCollectorEscapesOnItsTurn(t *testing.T) {
	scene, err := New(ApproachToll, 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	scene.ParleyClosed = true
	for i := range scene.Actors {
		if actor := &scene.Actors[i]; actor.ID == "toll-collector" {
			actor.HP, actor.At = 3, Point{11, 3}
		}
	}
	finished, events, err := Apply(scene, Command{Kind: EndTurn})
	if err != nil {
		t.Fatal(err)
	}
	collector, exists := finished.Actor("toll-collector")
	if !exists || !collector.Escaped || !TileAt(finished, collector.At).Exit || finished.CombatXP != 0 {
		t.Fatalf("scripted departure did not use an available physical exit: %+v", collector)
	}
	if !slices.ContainsFunc(events, func(event Event) bool {
		return event.Kind == "enemy_fled" && event.Actor == collector.ID && strings.Contains(event.Text, "Alda")
	}) {
		t.Fatalf("the named escape was not observable: %+v", events)
	}
}

func TestScriptRejectionDoesNotAdvanceOrSpendActionPoints(t *testing.T) {
	for _, trial := range []struct {
		name, source, reason string
		npc                  bool
	}{
		{"bad scene field", "def resolve(scene):\n    if scene[\"invalid\"]:\n        return {\"effect\":\"allow\"}", "govern-winch", false},
		{"visible condition", "def resolve(scene):\n    return {\"effect\":\"deny\",\"message\":\"Wait for the millwright.\"}", "Wait for the millwright.", false},
		{"fault on next NPC turn", "def resolve(scene):\n    if scene[\"invalid\"]:\n        return {\"effect\":\"escape\"}", "govern-winch", true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			pack, err := BuiltInContent()
			if err != nil {
				t.Fatal(err)
			}
			pack.Version = "1.2.0"
			pack.Scripts["govern-winch"] = trial.source
			approach, command := ApproachGallery, Command{Kind: TurnWinch, Target: WinchID}
			if trial.npc {
				def := pack.Creatures["toll-collector"]
				def.Script = "govern-winch"
				pack.Creatures["toll-collector"] = def
				approach, command = ApproachToll, Command{Kind: EndTurn}
			} else {
				def := pack.Features[WinchID]
				def.Script = "govern-winch"
				pack.Features[WinchID] = def
			}
			pinned := testScriptPack(t, pack)
			before, err := New(approach, 1, 13, pinned)
			if err != nil {
				t.Fatal(err)
			}
			before.PinFreed, before.ParleyClosed = true, true
			actor, _ := before.Actor(before.Active)
			after, events, err := Apply(before, command)
			if !errors.Is(err, ErrIllegal) || !strings.Contains(err.Error(), trial.reason) ||
				!reflect.DeepEqual(before, after) || len(events) != 0 || actor.AP == 0 {
				t.Fatalf("failed script changed the scene or concealed its reason: %v, AP=%d, events=%+v", err, actor.AP, events)
			}
		})
	}
}

func testScriptPack(t *testing.T, pack content.Pack) content.Pack {
	t.Helper()
	data, err := json.Marshal(pack)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := ValidateContent(data)
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}
