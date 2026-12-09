package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWestgateObservedMapAndCursorSurviveReconnect(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 41, World: config.WorldID, Grant: "observer", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Mara")
	human, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	before, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: human, CommandID: "enter", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var scoped world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scoped, false)
	session := map[string]any{"session_id": scoped.SessionID}
	var view world.WestgateScene
	callRulerMCP(t, ctx, agent, "get_scene", session, &view, false)
	if !reflect.DeepEqual(view, before.Scene) || slices.Contains(view.Initiative, "mooring-drake") {
		t.Fatal("MCP has to match the native scene without exposing concealed initiative")
	}
	drake := map[string]any{"session_id": scoped.SessionID, "figure_id": "mooring-drake"}
	callRulerMCP(t, ctx, agent, "inspect_figure", drake, nil, true)
	channel := expedition.Point{X: 11, Y: 5}
	around := map[string]any{"session_id": scoped.SessionID, "from": channel, "to": channel}
	var flooded world.ObservedMap
	callRulerMCP(t, ctx, agent, "inspect_map", around, &flooded, false)
	if flooded.Origin != channel || flooded.Tiles[0][0] != view.Tiles[4][10] || flooded.Tiles[0][0].Passable {
		t.Fatalf("observed flooded channel = %+v", flooded)
	}
	act := func(kind expedition.Action, id string) world.WestgateReceipt {
		t.Helper()
		index := slices.IndexFunc(view.Actions, func(a expedition.Command) bool { return a.Kind == kind })
		if index < 0 {
			t.Fatalf("missing %q at revision %d", kind, view.Revision)
		}
		var result world.WestgateReceipt
		callRulerMCP(t, ctx, agent, "act", map[string]any{
			"session_id": scoped.SessionID, "expected_revision": view.Revision, "command_id": id, "order": view.Actions[index],
		}, &result, false)
		view = result.Scene
		return result
	}
	pin := act(expedition.FreePin, "pin")
	winch := act(expedition.TurnWinch, "winch")
	firstPage := map[string]any{"session_id": scoped.SessionID, "after_cursor": before.Scene.Revision, "limit": 1}
	var history world.ObservedEvents
	callRulerMCP(t, ctx, agent, "read_events", firstPage, &history, false)
	if !history.More || history.Next != pin.Scene.Revision || len(history.Batches) != 1 ||
		!sameObservations(history.Batches[0].Events, pin.Events) {
		t.Fatalf("first observation page = %+v", history)
	}
	if err := agent.Close(); err != nil {
		t.Fatal(err)
	}
	stop()
	restarted, _, resumedCtx := runTimedWorld(t, config)
	resumedAgent := connectRulerMCP(t, resumedCtx, config.Socket, caller)
	var caughtUp world.ObservedEvents
	callRulerMCP(t, resumedCtx, resumedAgent, "read_events", map[string]any{"session_id": scoped.SessionID, "after_cursor": history.Next}, &caughtUp, false)
	if caughtUp.More || caughtUp.Next != winch.Scene.Revision || len(caughtUp.Batches) != 1 ||
		!sameObservations(caughtUp.Batches[0].Events, winch.Events) {
		t.Fatalf("reconnected observation page = %+v", caughtUp)
	}
	var dragon expedition.Actor
	callRulerMCP(t, resumedCtx, resumedAgent, "inspect_figure", drake, &dragon, false)
	if dragon.Kind != "drake" {
		t.Fatalf("visible drake = %+v", dragon)
	}
	var drained world.ObservedMap
	callRulerMCP(t, resumedCtx, resumedAgent, "inspect_map", around, &drained, false)
	human, err = restarted.StartSession(resumedCtx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	fromDoor, err := restarted.Westgate(resumedCtx, human)
	if err != nil || !reflect.DeepEqual(fromDoor, winch.Scene) ||
		drained.Tiles[0][0] != fromDoor.Tiles[4][10] || !drained.Tiles[0][0].Passable {
		t.Fatalf("reconnected native scene diverged from the observed channel: %+v, %v", drained, err)
	}
}

func sameObservations(observed []world.ObservedEvent, original []expedition.Event) bool {
	return slices.EqualFunc(observed, original, func(o world.ObservedEvent, e expedition.Event) bool {
		return o.ID != "" && o.Event == e
	})
}
