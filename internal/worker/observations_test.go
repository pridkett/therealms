package worker

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestOrchardFeatureHints(t *testing.T) {
	pack, err := expedition.BuiltinOrchard()
	if err != nil {
		t.Fatal(err)
	}
	state, err := expedition.NewOrchard(pack, expedition.ApproachOrchardUpper, nil, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	scene := projectEncounter(state, 1, 50, nil)
	for _, id := range []string{expedition.OrchardBridge, expedition.OrchardStair, expedition.OrchardSpillway} {
		feature, ok := observedFeature(scene, id)
		if !ok || !strings.Contains(feature.Hint, "Move closer") {
			t.Fatalf("missing hint: %+v", feature)
		}
	}
	state.Orchard.UpperOpen = true
	feature, ok := observedFeature(projectEncounter(state, 2, 50, nil), expedition.OrchardBridge)
	if !ok || feature.Hint != "Already open." {
		t.Fatalf("open bridge: %+v", feature)
	}
}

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
	var records map[string]any
	callRulerMCP(t, ctx, agent, "get_westgate_records", session, &records, false)
	if records["crossing_open"] != false || records["cycle"] != nil || records["last_action"] != nil || records["reset_after"] != nil {
		t.Fatalf("site readings = %+v", records)
	}
	var view mcpScene
	session["full_scene"] = true
	callRulerMCP(t, ctx, agent, "get_scene", session, &view, false)
	delete(session, "full_scene")
	if !reflect.DeepEqual(view, projectScene(before.Scene)) || slices.Contains(view.Initiative, "mooring-drake") {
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
	act := func(kind expedition.Action, id string) mcpReceipt {
		t.Helper()
		index := slices.IndexFunc(view.Actions, func(a expedition.Command) bool { return a.Kind == kind })
		if index < 0 {
			t.Fatalf("missing %q at revision %d", kind, view.Revision)
		}
		var result mcpReceipt
		callRulerMCP(t, ctx, agent, "act", map[string]any{
			"session_id": scoped.SessionID, "expected_revision": view.Revision, "command_id": id, "full_scene": true, "order": view.Actions[index],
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
	callRulerMCP(t, resumedCtx, resumedAgent, "end_session", map[string]any{"session_id": scoped.SessionID}, nil, false)
	human, err = restarted.StartSession(resumedCtx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	fromDoor, err := restarted.Westgate(resumedCtx, human)
	if err != nil || !reflect.DeepEqual(projectScene(fromDoor), winch.Scene) ||
		drained.Tiles[0][0] != fromDoor.Tiles[4][10] || !drained.Tiles[0][0].Passable {
		t.Fatalf("reconnected native scene diverged from the observed channel: %+v, %v", drained, err)
	}
}

func sameObservations(observed []world.ObservedEvent, original []expedition.Event) bool {
	return slices.EqualFunc(observed, original, func(o world.ObservedEvent, e expedition.Event) bool {
		return o.ID != "" && o.Event == projectEvent(e)
	})
}

func TestObservationDoorHidesAndRemembersFeaturesThroughHandoff(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 142, World: config.WorldID, Grant: "door-observer", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Sella")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	human, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: human, CommandID: "inspect-quiet-loading", Explore: true,
		Approach: expedition.ApproachLoading, PartySize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, at := range []expedition.Point{{X: 3, Y: 8}, {X: 3, Y: 9}} {
		saved, err = client.OrderWestgate(ctx, world.WestgateOrder{Scope: human, CommandID: fmt.Sprintf("approach-door-%d", i),
			Revision: saved.Scene.Revision, Order: expedition.Command{Kind: expedition.Move, At: at}})
		if err != nil {
			t.Fatal(err)
		}
	}
	door := expedition.Point{X: 3, Y: 10}
	rack := expedition.Point{X: 3, Y: 11}
	previous := projectScene(saved.Scene)
	var observed mcpReceipt
	tile := func(s mcpScene, at expedition.Point) expedition.Tile { return s.Tiles[at.Y-1][at.X-1] }
	if !previous.Exploring || tile(previous, rack).Kind != "" || !tile(previous, door).Opaque {
		t.Fatalf("the closed inspection door disclosed the rack: door=%+v rack=%+v", tile(previous, door), tile(previous, rack))
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var scope world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scope, false)
	query := map[string]any{"session_id": scope.SessionID}
	var view mcpScene
	query["full_scene"] = true
	callRulerMCP(t, ctx, agent, "get_scene", query, &view, false)
	delete(query, "full_scene")
	if !reflect.DeepEqual(previous, view) {
		t.Fatal("MCP diverged from the caller's closed-door view")
	}
	callRulerMCP(t, ctx, agent, "inspect_feature", map[string]any{"session_id": scope.SessionID,
		"feature_id": expedition.InspectionRackID}, nil, true)
	var feature world.ObservedFeature
	callRulerMCP(t, ctx, agent, "inspect_feature", map[string]any{"session_id": scope.SessionID,
		"feature_id": expedition.InspectionDoorID}, &feature, false)
	if feature.At != door || !feature.Tile.Opaque || len(feature.Actions) != 1 || feature.Actions[0].Kind != expedition.OpenDoor {
		t.Fatalf("closed door inspection = %+v", feature)
	}
	var checkpoint world.ObservedEvents
	callRulerMCP(t, ctx, agent, "read_events", query, &checkpoint, false)
	request := map[string]any{"session_id": scope.SessionID, "full_scene": true, "command_id": "open-inspection-door",
		"expected_revision": view.Revision, "order": feature.Actions[0]}
	callRulerMCP(t, ctx, agent, "act", request, &observed, false)
	if tile(observed.Scene, rack).Object != expedition.InspectionRackID || !tile(observed.Scene, door).Passable ||
		observed.Scene.Remaining != previous.Remaining-1 {
		t.Fatalf("opened door did not reveal its contents once: door=%+v rack=%+v remaining=%d",
			tile(observed.Scene, door), tile(observed.Scene, rack), observed.Scene.Remaining)
	}
	for i, at := range []expedition.Point{{X: 3, Y: 8}, {X: 3, Y: 7}} {
		request = map[string]any{"session_id": scope.SessionID, "full_scene": true, "command_id": fmt.Sprintf("leave-rack-%d", i),
			"expected_revision": observed.Scene.Revision, "order": expedition.Command{Kind: expedition.Move, At: at}}
		observed = mcpReceipt{}
		callRulerMCP(t, ctx, agent, "act", request, &observed, false)
	}
	if !tile(observed.Scene, rack).Remembered || tile(observed.Scene, rack).Object != expedition.InspectionRackID {
		t.Fatalf("previously seen rack was not remembered: %+v", tile(observed.Scene, rack))
	}
	if err := agent.Close(); err != nil {
		t.Fatal(err)
	}
	stop()
	client, _, ctx = runTimedWorld(t, config)
	resumed := connectRulerMCP(t, ctx, config.Socket, caller)
	var journal world.ObservedEvents
	callRulerMCP(t, ctx, resumed, "read_events", map[string]any{"session_id": scope.SessionID, "after_cursor": checkpoint.Next}, &journal, false)
	var openings []string
	for _, batch := range journal.Batches {
		for _, event := range batch.Events {
			if event.Kind == "door_opened" {
				openings = append(openings, event.ID)
			}
		}
	}
	if len(openings) != 1 || journal.More || journal.Next != observed.Scene.Revision {
		t.Fatalf("resumed event cursor did not return one door opening: %+v", journal)
	}
	query = map[string]any{"session_id": scope.SessionID, "from": rack, "to": rack}
	var memory world.ObservedMap
	callRulerMCP(t, ctx, resumed, "inspect_map", query, &memory, false)
	if memory.Tiles[0][0] != tile(observed.Scene, rack) {
		t.Fatalf("map query and scene disagreed after reconnect: %+v", memory)
	}
	callRulerMCP(t, ctx, resumed, "end_session", map[string]any{"session_id": scope.SessionID}, nil, false)
	human, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	fromDoor, err := client.Westgate(ctx, human)
	if err != nil {
		t.Fatal(err)
	}
	want, got := reflect.ValueOf(observed.Scene), reflect.ValueOf(projectScene(fromDoor))
	for field := 0; field < want.NumField(); field++ {
		if !reflect.DeepEqual(want.Field(field).Interface(), got.Field(field).Interface()) {
			t.Errorf("native handoff changed %s", want.Type().Field(field).Name)
		}
	}
}

func TestPortcullisHints(t *testing.T) {
	s, err := expedition.NewSignature(expedition.FerrySite, expedition.SignatureNorth, nil, 1, 15)
	if err != nil {
		t.Fatal(err)
	}
	s.Actors[0].At = expedition.Point{X: 5, Y: 4}
	s.Actors[0].AP = 6
	s.Actors = append(s.Actors, expedition.Actor{ID: "blocker", Team: expedition.Party, HP: 1, MaxHP: 1, At: expedition.Point{X: 7, Y: 4}})
	check := func(want string) {
		t.Helper()
		f, ok := observedFeature(projectEncounter(s, 1, 80, nil), "portcullis-lever")
		if !ok || len(f.Actions) != 0 || !strings.Contains(f.Hint, want) {
			t.Fatalf("expected %q, got %+v", want, f)
		}
	}
	check("cannot close on a figure")
	s.Actors = s.Actors[:len(s.Actors)-1]
	s.Actors[0].AP = 2
	check("three action points")
	s.Actors[0].AP = 6
	if !slices.ContainsFunc(expedition.Actions(s), func(c expedition.Command) bool {
		return c.Kind == expedition.LowerPortcullis && strings.Contains(c.Effect, "(7,4)")
	}) {
		t.Fatal("missing gate location")
	}
	s, _, err = expedition.Apply(s, expedition.Command{Kind: expedition.LowerPortcullis, Target: "portcullis-lever"})
	if err != nil {
		t.Fatal(err)
	}
	check("already lowered")
}
func TestResultShowsZeroMissionXP(t *testing.T) {
	result := projectResult(&expedition.Result{Awards: []expedition.Award{{CombatXP: 3}}})
	if result.MissionXP != 0 || result.CombatXP != 3 || result.Rewards == "" {
		t.Fatal(result)
	}
}
