package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestLastMovementStartsWestgateAndLeavesPartyAtTheGrounds(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-09T09:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	rules, err := client.SetMovementRules(ctx, world.TravelSettings{
		WorldID: config.WorldID, MovementRules: world.MovementRules{UnitsPerHex: 8, DailyHexes: 8},
	})
	if err != nil || rules.EffectiveOn != "2026-12-10" {
		t.Fatalf("scheduled policy = %+v, %v", rules, err)
	}
	status, err := client.OperatorStatus(ctx, config.WorldID)
	if err != nil || status.NextMovementRules == nil || *status.NextMovementRules != rules || status.MovementRules.UnitsPerHex != 12 {
		t.Fatalf("operator did not see separate current and queued rules: %+v, %v", status, err)
	}
	view, err := client.Travel(ctx, scope)
	if err != nil || view.Remaining != 96 || view.ThresholdCost != 37 || view.Rules.UnitsPerHex != 12 {
		t.Fatalf("current day changed immediately: %+v, %v", view, err)
	}
	if receipt, err := client.SpendMovement(ctx, world.SpendMovement{Scope: scope, CommandID: "previous-walk", Amount: 59}); err != nil ||
		receipt.Snapshot.RemainingMovement != 37 {
		t.Fatalf("prior travel = %+v, %v", receipt, err)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: "skip", To: travel.PumpHouse})
	checkRemoteError(t, err, "travel_blocked")

	for i, id := range []string{"causeway", "bend", "grounds"} {
		req := world.TravelMove{Scope: scope, CommandID: id, Revision: view.Location.Revision, To: travel.Hex{Q: i + 1}}
		moved, err := client.MoveOverland(ctx, req)
		if err != nil || moved.Cost != 12 || moved.View.Remaining != 37-12*(i+1) ||
			moved.View.Location.Hex.At != req.To || moved.View.Location.Revision != req.Revision+1 {
			t.Fatalf("walked to %s: %+v, %v", id, moved, err)
		}
		if again, err := client.MoveOverland(ctx, req); err != nil || !reflect.DeepEqual(moved, again) {
			t.Fatalf("repeat walk to %s: %+v, %v", id, again, err)
		}
		view = moved.View
	}
	wrong := view.Location.Revision - 1
	start := world.WestgateStart{Scope: scope, CommandID: "enter", Approach: expedition.ApproachGallery, PartySize: 1, TravelRevision: &wrong}
	_, err = client.StartWestgate(ctx, start)
	checkRemoteError(t, err, "travel_revision")
	start.TravelRevision = &view.Location.Revision
	first, err := client.StartWestgate(ctx, start)
	if err != nil || first.Scene.Remaining != 0 || first.Scene.Revision != 1 {
		t.Fatalf("last move = %+v, %v", first, err)
	}
	inside, err := client.Travel(ctx, scope)
	if err != nil || inside.Location.Interior != world.WestgateSite || len(inside.Neighbors) != 0 {
		t.Fatalf("expected interior location, got %+v, %v", inside, err)
	}
	scene := first.Scene
	play := func(id string, kind expedition.Action, at expedition.Point) {
		t.Helper()
		index := slices.IndexFunc(scene.Actions, func(c expedition.Command) bool {
			return c.Kind == kind && (at == (expedition.Point{}) || c.At == at)
		})
		if index < 0 {
			t.Fatalf("no legal %s at %+v, round %d", kind, at, scene.Round)
		}
		result, err := client.OrderWestgate(ctx, world.WestgateOrder{
			Scope: scope, CommandID: id, Revision: scene.Revision, Order: scene.Actions[index],
		})
		if err != nil || result.Scene.Remaining != 0 {
			t.Fatalf("order %s while exhausted: %+v, %v", id, result, err)
		}
		scene = result.Scene
	}
	play("pin", expedition.FreePin, expedition.Point{})
	play("winch", expedition.TurnWinch, expedition.Point{})
	if !slices.ContainsFunc(scene.Actors, func(actor expedition.Actor) bool { return actor.Kind == "drake" }) {
		t.Fatal("the winch failed to surface the drake for the exhausted party")
	}
	play("stair", expedition.Move, expedition.Point{X: 11, Y: 2})
	play("retreat", expedition.Retreat, expedition.Point{})
	if scene.Result == nil || scene.Result.Outcome != expedition.Withdrew {
		t.Fatalf("last-move encounter did not settle: %+v", scene.Result)
	}
	rested, err := client.Travel(ctx, scope)
	if err != nil || rested.Remaining != 0 || rested.Location.Interior != "" || rested.Location.Hex.At != travel.PumpHouse {
		t.Fatalf("party moved after the battle: %+v, %v", rested, err)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{
		Scope: scope, CommandID: "return", Revision: rested.Location.Revision, To: travel.Hex{Q: 2},
	})
	checkRemoteError(t, err, "travel_budget")
	if player, err := client.Snapshot(ctx, scope); err != nil || player.ExpeditionSeconds != 0 {
		t.Fatalf("exhaustion triggered expedition time: %+v, %v", player, err)
	}

	stop()
	clock.Store(instant("2026-12-10T09:00:00Z").UnixNano())
	reopened, _, resumed := runTimedWorld(t, config)
	scope = testSession(t, resumed, reopened, config.WorldID)
	status, err = reopened.OperatorStatus(resumed, config.WorldID)
	if err != nil || status.NextMovementRules != nil || status.MovementRules != rules {
		t.Fatalf("queued policy did not become current: %+v, %v", status, err)
	}
	tomorrow, err := reopened.Travel(resumed, scope)
	if err != nil || tomorrow.Remaining != 64 || tomorrow.Location != rested.Location || tomorrow.Rules.UnitsPerHex != 8 {
		t.Fatalf("rollover restarted travel or missed the new movement rule: %+v, %v", tomorrow, err)
	}
}
