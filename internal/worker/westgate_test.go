package worker

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWestgateTravelAndWinchSurviveWorkerRestart(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	start := world.WestgateStart{Scope: scope, CommandID: "enter-westgate", Approach: expedition.ApproachGallery, PartySize: 1}
	first, err := client.StartWestgate(ctx, start)
	if err != nil || first.Scene.Revision != 1 || first.Scene.Remaining != 59 {
		t.Fatalf("entry receipt = %+v, %v", first, err)
	}
	if retry, err := client.StartWestgate(ctx, start); err != nil || !reflect.DeepEqual(first, retry) {
		t.Fatalf("travel retry = %+v, %v", retry, err)
	}
	if slices.ContainsFunc(first.Scene.Actors, func(actor expedition.Actor) bool { return actor.Kind == "drake" }) {
		t.Fatal("scene exposed the submerged drake")
	}
	scene, count := first.Scene, 0
	order := func(action expedition.Action) (world.WestgateOrder, world.WestgateReceipt) {
		t.Helper()
		index := slices.IndexFunc(scene.Actions, func(command expedition.Command) bool { return command.Kind == action })
		if index < 0 {
			t.Fatalf("%s not legal in revision %d", action, scene.Revision)
		}
		count++
		req := world.WestgateOrder{Scope: scope, CommandID: strconv.Itoa(count), Revision: scene.Revision, Order: scene.Actions[index]}
		receipt, err := client.OrderWestgate(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		scene = receipt.Scene
		return req, receipt
	}
	order(expedition.WedgeChain)
	order(expedition.FreePin)
	order(expedition.EndTurn)
	crossing := expedition.Point{X: 11, Y: 5}
	quote := world.WestgatePreview{Scope: scope, Revision: scene.Revision, At: crossing}
	_, err = client.PreviewWestgate(ctx, quote)
	checkRemoteError(t, err, "westgate_illegal")
	winch, opened := order(expedition.TurnWinch)
	quote.Revision = opened.Scene.Revision
	route, err := client.PreviewWestgate(ctx, quote)
	if err != nil || len(route.Steps) == 0 || route.Steps[len(route.Steps)-1] != crossing || route.Cost == 0 {
		t.Fatalf("draining the channel did not make its squares reachable: %+v, %v", route, err)
	}
	if !opened.Scene.CrossingOpen || !opened.Scene.PinFreed || !opened.Scene.Tiles[4][10].Passable ||
		!slices.ContainsFunc(opened.Events, func(event expedition.Event) bool { return event.Cue == "gate-rush" }) {
		t.Fatal("the winch must open the crossing and emit a gate cue")
	}

	stop()
	restarted, _, restartedCtx := runTimedWorld(t, config)
	restored := testSession(t, restartedCtx, restarted, config.WorldID)
	scene, err = restarted.Westgate(restartedCtx, restored)
	if err != nil || !reflect.DeepEqual(scene, opened.Scene) {
		t.Fatalf("restored scene differs from the committed receipt: %v", err)
	}
	winch.Scope = restored
	if retry, err := restarted.OrderWestgate(restartedCtx, winch); err != nil || !reflect.DeepEqual(retry, opened) {
		t.Fatalf("winch retry = %+v, %v", retry, err)
	}
	winch.CommandID = "stale-order"
	_, err = restarted.OrderWestgate(restartedCtx, winch)
	checkRemoteError(t, err, "westgate_revision")
}
