package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestSafeSoloQuote(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	req := world.TravelMove{Scope: scope, CommandID: "solo", To: travel.Hex{Q: 1}, SafeSoloCost: 1}
	_, err := client.MoveOverland(ctx, req)
	checkRemoteError(t, err, "travel_blocked")
	req.SafeSoloCost = 2
	req.Then = []travel.Hex{{Q: 2}}
	_, err = client.MoveOverland(ctx, req)
	checkRemoteError(t, err, "travel_blocked")
	req.Then = nil
	moved, err := client.MoveOverland(ctx, req)
	if err != nil || moved.Cost != 2 || moved.View.Remaining != 94 || moved.View.Location.Hex.At != req.To {
		t.Fatalf("solo step: %+v, %v", moved, err)
	}
}

func TestOverlandRouteRollbackAndReplay(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	req := world.TravelMove{Scope: scope, CommandID: "route", To: travel.Hex{Q: 1}, Then: []travel.Hex{{Q: 3}}}
	_, err := client.MoveOverland(ctx, req)
	checkRemoteError(t, err, "travel_blocked")
	req.Then = []travel.Hex{{Q: 2}, {Q: 3}}
	moved, err := client.MoveOverland(ctx, req)
	if err != nil || moved.Cost != 8 || moved.View.Remaining != 88 || moved.View.Location.Revision != 3 || moved.View.Location.Hex.At != travel.PumpHouse {
		t.Fatalf("route: %+v, %v", moved, err)
	}
	steps := projectTravelReceipt(moved).Steps
	if len(steps) != 3 || !slices.ContainsFunc(steps[0].Discovered, func(l travel.Landmark) bool { return l.Name == "River bend" }) || steps[0].Cost != 2 || steps[1].Cost != 2 || steps[2].Cost != 4 || !steps[0].Road || steps[1].Place != "River bend" || steps[1].Terrain == "" || steps[2].Description == "" {
		t.Fatalf("route details: %+v", steps)
	}
	replay, err := client.MoveOverland(ctx, req)
	if err != nil || !reflect.DeepEqual(replay, moved) {
		t.Fatal("route replay changed")
	}
}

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
	if err != nil || view.Remaining != 96 || view.ThresholdCost != 9 || view.Rules.UnitsPerHex != 12 {
		t.Fatalf("current day changed immediately: %+v, %v", view, err)
	}
	if receipt, err := client.SpendMovement(ctx, world.SpendMovement{Scope: scope, CommandID: "previous-walk", Amount: 87}); err != nil ||
		receipt.Snapshot.RemainingMovement != 9 {
		t.Fatalf("prior travel = %+v, %v", receipt, err)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: "skip", To: travel.PumpHouse})
	checkRemoteError(t, err, "travel_blocked")

	for i, step := range []struct {
		id   string
		cost int
		left int
	}{{"causeway", 2, 7}, {"bend", 2, 5}, {"grounds", 4, 1}} {
		req := world.TravelMove{Scope: scope, CommandID: step.id, Revision: view.Location.Revision, To: travel.Hex{Q: i + 1}}
		assertTravelQuote(t, view, req.To, step.cost)
		moved, err := client.MoveOverland(ctx, req)
		if err != nil || moved.Cost != step.cost || moved.View.Remaining != step.left ||
			moved.View.Location.Hex.At != req.To || moved.View.Location.Revision != req.Revision+1 {
			t.Fatalf("walked to %s: %+v, %v", step.id, moved, err)
		}
		if again, err := client.MoveOverland(ctx, req); err != nil || !reflect.DeepEqual(moved, again) {
			t.Fatalf("repeat walk to %s: %+v, %v", step.id, again, err)
		}
		view = moved.View
	}
	assertTravelQuote(t, view, travel.Hex{Q: 2}, 2)
	_, err = client.MoveOverland(ctx, world.TravelMove{
		Scope: scope, CommandID: "one-unit-short", Revision: view.Location.Revision, To: travel.Hex{Q: 2},
	})
	checkRemoteError(t, err, "travel_budget")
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
	moved, err := reopened.MoveOverland(resumed, world.TravelMove{
		Scope: scope, CommandID: "leave-grounds", Revision: tomorrow.Location.Revision, To: travel.Hex{Q: 2},
	})
	if err != nil || moved.Cost != 2 || moved.View.Remaining != 62 {
		t.Fatalf("next-day road travel = %+v, %v", moved, err)
	}
	assertTravelQuote(t, moved.View, travel.PumpHouse, 3)

	clock.Store(instant("2026-12-12T09:00:00Z").UnixNano())
	scope = testSession(t, resumed, reopened, config.WorldID)
	later, err := reopened.Travel(resumed, scope)
	if err != nil || scope.BoardDay != "2026-12-12" || later.Remaining != 64 || later.Rules != rules {
		t.Fatalf("movement policy stopped applying after its effective day: day %s, view %+v, error %v", scope.BoardDay, later, err)
	}
}

func assertTravelQuote(t *testing.T, view world.TravelView, to travel.Hex, cost int) {
	t.Helper()
	for _, neighbor := range view.Neighbors {
		if neighbor.At == to {
			if neighbor.Cost != cost {
				t.Fatalf("quoted step to %+v costs %d, want %d", to, neighbor.Cost, cost)
			}
			return
		}
	}
	t.Fatalf("missing quote for adjacent hex %+v", to)
}

func TestOverlandKeepsLegacyLocationAndTravelReceipt(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T09:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	stop()

	river := travel.Hex{Q: 2}
	request := world.TravelMove{Scope: scope, CommandID: "old-road-step", To: travel.Hex{Q: 1}}
	var old world.TravelReceipt
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		location, err := loadLocation(ctx, tx, scope)
		if err != nil {
			return err
		}
		request.Revision = location.Revision
		player, err := readSnapshot(ctx, tx, scope)
		if err != nil {
			return err
		}
		const originalCost = 12
		if err := spendTravel(ctx, tx, &player, originalCost); err != nil {
			return err
		}
		next, err := saveLocation(ctx, tx, scope, location, request.To, "")
		if err != nil {
			return err
		}
		landmark, _ := travel.At(river)
		old = world.TravelReceipt{CommandID: request.CommandID, Cost: originalCost, View: world.TravelView{
			Location: next, Remaining: player.RemainingMovement, Rules: world.MovementRules{UnitsPerHex: 12, DailyHexes: 8},
			ThresholdCost: 25, Neighbors: []travel.Landmark{landmark},
		}}
		_, err = tx.ExecContext(ctx, "INSERT INTO command_receipts VALUES (?, ?, ?, ?, ?)",
			scope.WorldID, scope.RulerID, request.CommandID, encodeFixture(t, request), encodeFixture(t, old))
		return err
	})

	resumed, _, ctx := runTimedWorld(t, config)
	request.Scope = reconnectSiteRuler(t, ctx, resumed, scope)
	if replay, err := resumed.MoveOverland(ctx, request); err != nil || !reflect.DeepEqual(replay, old) {
		t.Fatalf("old travel receipt changed: %+v, %v", replay, err)
	}
	view, err := resumed.Travel(ctx, request.Scope)
	if err != nil || view.Location != old.View.Location || view.Remaining != 84 {
		t.Fatalf("restored travel state changed: %+v, %v", view, err)
	}
	assertTravelQuote(t, view, river, 2)
}

func TestArrivalExplainsFoundingAndSurvey(t *testing.T) {
	tile := frontier.Region{Seed: 143}.At(frontier.Stoneford)
	site := &world.Settlement{Name: "Stoneford Rise", Kind: world.SettlementFounding, Relation: world.SettlementUnclaimed}
	step := arrivalStep(tile, world.TravelView{Settlement: site}, 2)
	if !strings.Contains(step.Description, "outpost") || !strings.Contains(step.Description, "survey") {
		t.Fatal(step)
	}
	site.Relation = world.SettlementReserved
	if got := arrivalStep(tile, world.TravelView{Settlement: site}, 2); !strings.Contains(got.Description, "Reserved") {
		t.Fatal(got)
	}
}
