package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestWestgateLastDungeonMoveStartsBattleAndDoesNotCamp(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 41, World: config.WorldID, Grant: "explorer", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Mara")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	view, err := client.Travel(ctx, scope)
	if err != nil || view.ThresholdCost < 1 {
		t.Fatalf("travel to the grounds unavailable: %+v, %v", view, err)
	}
	_, err = client.SpendMovement(ctx, world.SpendMovement{
		Scope: scope, CommandID: "leave-one-dungeon-move", Amount: view.Remaining - view.ThresholdCost - 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var control world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &control, false)
	var entry world.WestgateReceipt
	callRulerMCP(t, ctx, agent, "start_expedition", map[string]any{
		"session_id": control.SessionID, "command_id": "explore-gallery", "approach": expedition.ApproachGallery,
		"confirmed_entry_cost": view.ThresholdCost, "party_size": 1, "explore": true, "full_scene": true,
	}, &entry, false)
	if !entry.Scene.Exploring || entry.Scene.Remaining != 1 || len(entry.Scene.Initiative) != 0 {
		t.Fatalf("expected one pre-contact move, got %+v", entry.Scene)
	}
	if len(entry.Scene.Actors) != 1 || entry.Scene.Tiles[7][2].Kind != "" {
		t.Fatal("entry exposed unseen actors or the far side of the room")
	}
	at := expedition.Point{X: 10, Y: 3}
	toggle := func(id string, from world.WestgateReceipt) world.WestgateReceipt {
		t.Helper()
		var next world.WestgateReceipt
		callRulerMCP(t, ctx, agent, "act", map[string]any{"session_id": control.SessionID,
			"command_id": id, "expected_revision": from.Scene.Revision,
			"order": expedition.Command{Kind: expedition.SearchMode}}, &next, false)
		return next
	}
	entry = toggle("search-on-last-move", entry)
	if !entry.Scene.Searching || entry.Scene.Remaining != 1 || slices.ContainsFunc(entry.Scene.Actions, func(cmd expedition.Command) bool {
		return cmd.Kind == expedition.Move
	}) {
		t.Fatalf("the unaffordable search step appeared legal: %+v", entry.Scene.Actions)
	}
	entry = toggle("search-off-last-move", entry)
	var quote expedition.MovePreview
	callRulerMCP(t, ctx, agent, "preview_move", map[string]any{
		"session_id": control.SessionID, "expected_revision": entry.Scene.Revision, "at": at,
	}, &quote, false)
	if quote.Cost != 1 || !slices.Equal(quote.Steps, []expedition.Point{at}) {
		t.Fatalf("MCP dungeon movement preview = %+v", quote)
	}
	order := map[string]any{
		"session_id": control.SessionID, "expected_revision": entry.Scene.Revision, "full_scene": true, "command_id": "last-move",
		"order": expedition.Command{Kind: expedition.Move, At: at},
	}
	var contact, again mcpReceipt
	callRulerMCP(t, ctx, agent, "act", order, &contact, false)
	callRulerMCP(t, ctx, agent, "act", order, &again, false)
	if contact.Scene.Exploring || contact.Scene.Remaining != 0 || len(contact.Scene.Initiative) == 0 {
		t.Fatalf("last move failed to start combat: %+v", contact.Scene)
	}
	if !reflect.DeepEqual(again, contact) {
		t.Fatalf("replaying the last move changed the encounter: %+v", again)
	}
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": control.SessionID}, nil, false)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := client.Westgate(ctx, scope)
	if err != nil || !reflect.DeepEqual(projectScene(scene), contact.Scene) {
		t.Fatalf("the door did not resume the exact scene placed by MCP: %v", err)
	}
	move := expedition.Point{X: 11, Y: 2}
	for _, kind := range []expedition.Action{expedition.Move, expedition.Retreat} {
		idx := slices.IndexFunc(scene.Actions, func(cmd expedition.Command) bool {
			return cmd.Kind == kind && (kind == expedition.Retreat || cmd.At == move)
		})
		if idx < 0 {
			t.Fatalf("%s unavailable at zero movement: %+v", kind, scene.Actions)
		}
		receipt, err := client.OrderWestgate(ctx, world.WestgateOrder{
			Scope: scope, CommandID: "finish-with-" + string(kind), Revision: scene.Revision, Order: scene.Actions[idx],
		})
		if err != nil || receipt.Scene.Remaining != 0 {
			t.Fatalf("tactical order %s changed or required dungeon movement: %+v, %v", kind, receipt, err)
		}
		scene = receipt.Scene
	}
	outside, err := client.Travel(ctx, scope)
	if err != nil || outside.Remaining != 0 || outside.Location.Interior != "" || outside.Location.Hex.At != travel.PumpHouse {
		t.Fatalf("retreat moved the party on the overworld: %+v, %v", outside, err)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{
		Scope: scope, CommandID: "continue-while-exhausted", Revision: outside.Location.Revision, To: travel.Hex{Q: 2},
	})
	checkRemoteError(t, err, "travel_budget")
	player, err := client.Snapshot(ctx, scope)
	if err != nil || player.ExpeditionSeconds != 0 {
		t.Fatalf("spending the last dungeon move advanced time: %+v, %v", player, err)
	}
}
