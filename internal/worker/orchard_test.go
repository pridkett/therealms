package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestOrchardUpgradePreservesBothLiveSitesAndReceipts(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	parked := testSession(t, ctx, client, config.WorldID)
	newRuler := func(owner string) world.Scope {
		t.Helper()
		ref := world.OwnerRef{WorldID: config.WorldID, OwnerID: owner}
		ruler := createTestRuler(t, ctx, client, ref, owner)
		scope, err := client.StartSession(ctx, world.RulerRef{WorldID: config.WorldID, OwnerID: owner, RulerID: ruler.ID})
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	orchard := newRuler("orchard-older")
	startedWestgate, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: parked, CommandID: "older-pump-house", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	startedOrchard, err := client.StartOrchard(ctx, world.WestgateStart{
		Scope: orchard, CommandID: "older-orchard", Approach: expedition.ApproachOrchardLower,
	})
	if err != nil || startedOrchard.Scene.Title != "Drowned Orchard" || startedOrchard.Scene.PackVersion != "1.0.0" ||
		startedOrchard.Scene.Remaining != 91 {
		t.Fatalf("starting orchard = %q %s with %d movement, %v", startedOrchard.Scene.Title,
			startedOrchard.Scene.PackVersion, startedOrchard.Scene.Remaining, err)
	}
	square := expedition.Point{X: 6, Y: 7}
	move := world.WestgateOrder{Scope: orchard, CommandID: "old-step", Revision: startedOrchard.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Move, At: square}}
	walked, err := client.OrderOrchard(ctx, move)
	if err != nil {
		t.Fatal(err)
	}

	variant := orchardSource(t, "1.1.0", "Drowned Steps Orchard", "The new bracing holds the lower stairs clear.", []string{"rain-marks"})
	installed, err := client.InstallOrchardPack(ctx, world.OrchardPackInstall{WorldID: config.WorldID, Source: variant})
	if err != nil || installed.Version != "1.1.0" {
		t.Fatalf("install = %+v, %v", installed, err)
	}
	conflict := orchardSource(t, "1.1.0", "Conflicting Orchard", "Incorrect change", []string{"rain-marks"})
	_, err = client.InstallOrchardPack(ctx, world.OrchardPackInstall{WorldID: config.WorldID, Source: conflict})
	checkRemoteError(t, err, "westgate_illegal")
	fresh := newRuler("orchard-newer")
	newer, err := client.StartOrchard(ctx, world.WestgateStart{
		Scope: fresh, CommandID: "newer-orchard", Approach: expedition.ApproachOrchardLower,
	})
	if err != nil || newer.Scene.Title != "Drowned Steps Orchard" || newer.Scene.PackVersion != installed.Version {
		t.Fatalf("new orchard did not inherit active version: %q %s, %v", newer.Scene.Title, newer.Scene.PackVersion, err)
	}
	freshMove, err := client.OrderOrchard(ctx, world.WestgateOrder{Scope: fresh, CommandID: "new-step", Revision: newer.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Move, At: square}})
	if err != nil {
		t.Fatal(err)
	}
	freshClear, err := client.OrderOrchard(ctx, world.WestgateOrder{Scope: fresh, CommandID: "new-clear", Revision: freshMove.Scene.Revision,
		Order: expedition.Command{Kind: expedition.FreePin, Target: expedition.OrchardStair}})
	if err != nil || !slices.ContainsFunc(freshClear.Events, func(e expedition.Event) bool {
		return e.Kind == "orchard_stair_cleared" && e.Text == "The new bracing holds the lower stairs clear."
	}) {
		t.Fatalf("the new authored stair script did not run: %+v, %v", freshClear.Events, err)
	}

	stop()
	resumed, _, ctx := runTimedWorld(t, config)
	orchard = reconnectSiteRuler(t, ctx, resumed, orchard)
	parked = reconnectSiteRuler(t, ctx, resumed, parked)
	if view, err := resumed.Westgate(ctx, parked); err != nil || !reflect.DeepEqual(view, startedWestgate.Scene) {
		t.Fatalf("installing Orchard changed the parked Pump House: %v", err)
	}
	move.Scope = orchard
	if retry, err := resumed.OrderOrchard(ctx, move); err != nil || !reflect.DeepEqual(retry, walked) {
		t.Fatalf("replayed Orchard movement changed after restart and upgrade: %v", err)
	}
	clear, err := resumed.OrderOrchard(ctx, world.WestgateOrder{Scope: orchard, CommandID: "old-clear", Revision: walked.Scene.Revision,
		Order: expedition.Command{Kind: expedition.FreePin, Target: expedition.OrchardStair}})
	if err != nil || clear.Scene.PackVersion != "1.0.0" || !clear.Scene.PinFreed || !slices.ContainsFunc(clear.Events, func(e expedition.Event) bool {
		return e.Kind == "orchard_stair_cleared" && e.Text == "The last branch lifts from the maintenance stair. The lower crossing is clear."
	}) {
		t.Fatalf("the old Orchard used new feature text or rules: %+v, %v", clear.Events, err)
	}
	newWestgate, err := resumed.OrderWestgate(ctx, world.WestgateOrder{Scope: parked, CommandID: "freed-after-upgrade", Revision: startedWestgate.Scene.Revision,
		Order: expedition.Command{Kind: expedition.FreePin, Target: expedition.PinID}})
	if err != nil || !newWestgate.Scene.PinFreed || !slices.ContainsFunc(newWestgate.Events, func(e expedition.Event) bool { return e.Kind == "pin_freed" }) {
		t.Fatalf("Pump House action after the Orchard switch: %+v, %v", newWestgate.Events, err)
	}
}

func reconnectSiteRuler(t *testing.T, ctx context.Context, client *world.Client, old world.Scope) world.Scope {
	t.Helper()
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: old.WorldID, OwnerID: old.OwnerID, RulerID: old.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func orchardSource(t *testing.T, version, title, stair string, complications []string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../internal/expedition/drowned-orchard.json")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	manifest := root["manifest"].(map[string]any)
	manifest["version"] = version
	manifest["encounters"].(map[string]any)["drowned-orchard"].(map[string]any)["name"] = title
	manifest["interactions"].(map[string]any)["maintenance-stair"].(map[string]any)["script"] = "bracing"
	manifest["scripts"] = map[string]string{"bracing": fmt.Sprintf("def resolve(scene):\n    return {\"effect\": \"allow\", \"message\": %q}\n", stair)}
	root["layout"].(map[string]any)["complications"] = complications
	data, err = json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMCPAndDoorShareTheSameOrchard(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 73, World: config.WorldID, Grant: "orchard", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Halwen")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := client.StartOrchard(ctx, world.WestgateStart{Scope: scope, CommandID: "door-arrival", Approach: expedition.ApproachOrchardLower})
	if err != nil {
		t.Fatal(err)
	}

	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var control world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &control, false)
	var scene mcpScene
	args := map[string]any{"session_id": control.SessionID, "site": world.OrchardSite}
	args["full_scene"] = true
	callRulerMCP(t, ctx, agent, "get_scene", args, &scene, false)
	delete(args, "full_scene")
	if !reflect.DeepEqual(scene, projectScene(entry.Scene)) {
		t.Fatal("MCP did not recover the Orchard as seen by the door")
	}
	var compact mcpMap
	callRulerMCP(t, ctx, agent, "inspect_map", args, &compact, false)
	if len(compact.Rows) != len(scene.Tiles) || compact.Tiles != nil {
		t.Fatal("expected compact map")
	}
	for y, row := range scene.Tiles {
		for x, tile := range row {
			if compact.Legend[compact.Rows[y][x]] != tile {
				t.Fatal("map changed")
			}
		}
	}
	var mapView world.ObservedMap
	args["full_tiles"] = true
	callRulerMCP(t, ctx, agent, "inspect_map", args, &mapView, false)
	delete(args, "full_tiles")
	if mapView.Site != scene.Site || !reflect.DeepEqual(mapView.Tiles, scene.Tiles) {
		t.Fatal("the Orchard map did not use the visible scene")
	}
	args["at"] = expedition.Point{X: 6, Y: 7}
	args["expected_revision"] = scene.Revision
	var path expedition.MovePreview
	callRulerMCP(t, ctx, agent, "preview_move", args, &path, false)
	if path.Cost != 3 || len(path.Steps) != 3 {
		t.Fatalf("orchard preview = %+v", path)
	}
	delete(args, "at")
	args["full_scene"] = true
	args["command_id"] = "agent-step"
	args["order"] = expedition.Command{Kind: expedition.Move, At: expedition.Point{X: 6, Y: 7}}
	var receipt mcpReceipt
	callRulerMCP(t, ctx, agent, "act", args, &receipt, false)
	var mcpJournal world.ObservedEvents
	callRulerMCP(t, ctx, agent, "read_events", map[string]any{"session_id": control.SessionID,
		"site": world.OrchardSite, "after_cursor": entry.Scene.Revision}, &mcpJournal, false)
	if mcpJournal.Site != world.OrchardSite || mcpJournal.Next != receipt.Scene.Revision ||
		len(mcpJournal.Batches) != 1 || !sameObservations(mcpJournal.Batches[0].Events, receipt.Events) {
		t.Fatalf("Orchard MCP stream did not include the committed action: %+v", mcpJournal)
	}
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": control.SessionID}, nil, false)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	nativeJournal, err := client.OrchardEvents(ctx, world.WestgateEventRequest{Scope: scope, Cursor: entry.Scene.Revision})
	if err != nil || !reflect.DeepEqual(projectJournal(nativeJournal), mcpJournal) {
		t.Fatalf("Orchard event cursors disagreed after controller handoff: %+v, %v", nativeJournal, err)
	}
	if fromDoor, err := client.Orchard(ctx, scope); err != nil || !reflect.DeepEqual(projectScene(fromDoor), receipt.Scene) {
		t.Fatalf("the door did not recover the agent's new Orchard turn: %v", err)
	}
}
