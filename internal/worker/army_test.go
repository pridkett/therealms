package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestArmyMustersMarchesExhaustsStoresAndRecoversVeterans(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	ref := foundTradeRuler(t, ctx, client, config.WorldID, "Garrisonward")
	scope := resumeTradeRuler(t, ctx, client, ref)
	view := getArmy(t, ctx, client, scope)
	_, err := client.OrderArmy(ctx, world.ArmyOrder{Scope: scope, CommandID: "no-barracks", Revision: view.Revision,
		Order: world.ArmyCommand{Directive: "muster", Kind: formation.Spears}})
	checkRemoteError(t, err, "army_order_unavailable")

	stores := getTown(t, ctx, client, scope)
	_, err = client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "barracks", Revision: stores.State.Revision,
		Directive: "fund", Project: "barracks"})
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(town.Day).UnixNano())
	if view := getArmy(t, ctx, client, scope); !view.Barracks || !view.Pasture {
		t.Fatalf("muster site services are wrong: %+v", view)
	}
	spears := armyOrder(t, ctx, client, scope, "muster-spears", world.ArmyCommand{
		Directive: "muster", Kind: formation.Spears, Name: "Ford Spears",
	})
	queued := armyOrder(t, ctx, client, scope, "muster-scouts", world.ArmyCommand{
		Directive: "muster", Kind: formation.Scouts, Name: "March Scouts",
	})
	if len(spears.View.Units) != 1 || spears.View.Units[0].Ready || len(queued.View.Units) != 2 ||
		len(getTown(t, ctx, client, scope).State.Queue) != 2 {
		t.Fatalf("local mustering failed to share the civic queue: %+v", queued.View)
	}
	clock.Store(now.Add(4 * town.Day).UnixNano())
	first, second := queued.View.Units[0].ID, queued.View.Units[1].ID
	mustered := getArmy(t, ctx, client, scope)
	if !mustered.Units[0].Ready || !mustered.Units[1].Ready || mustered.Units[0].At != travel.Home ||
		mustered.Units[1].At != travel.Home || len(getTown(t, ctx, client, scope).State.Queue) != 0 {
		t.Fatalf("offline musters did not finish into a home garrison: %+v", mustered)
	}
	for i := 1; i <= 4; i++ {
		pos, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: "army-survey-" + string(rune('0'+i)),
			Revision: pos.Location.Revision, To: travel.Hex{Q: i}})
		if err != nil {
			t.Fatal(err)
		}
	}
	col := armyOrder(t, ctx, client, scope, "assemble", world.ArmyCommand{Directive: "assemble", Units: []string{first, second}})
	group := col.View.Groups[0].ID
	armyOrder(t, ctx, client, scope, "load-grain", world.ArmyCommand{Directive: "resupply", Group: group, Grain: 2})
	dest := travel.Hex{Q: 4}
	dispatched := armyOrder(t, ctx, client, scope, "march-road", world.ArmyCommand{Directive: "march", Group: group, Destination: &dest})
	beginStores := getTown(t, ctx, client, scope)
	clock.Store(now.Add(4*town.Day + 12*time.Hour).UnixNano())
	mid := getArmy(t, ctx, client, scope)
	if mid.Groups[0].At != (travel.Hex{Q: 1}) || mid.Groups[0].Speed != 2 || mid.Groups[0].Grain != 2 {
		t.Fatalf("mixed force did not match the slower road speed: %+v", mid.Groups)
	}
	clock.Store(now.Add(5 * town.Day).UnixNano())
	dry := getArmy(t, ctx, client, scope)
	if dry.Groups[0].At != (travel.Hex{Q: 2}) || dry.Groups[0].Grain != 0 || !dry.Groups[0].Short ||
		dry.Groups[0].Task != formation.Garrison || !dry.Groups[0].NextMove.IsZero() {
		t.Fatalf("last funded crossing or supply stop was wrong: %+v", dry.Groups[0])
	}
	afterGold := getTown(t, ctx, client, scope).State.Stores.Gold
	if afterGold != beginStores.State.Stores.Gold+8-2 {
		t.Fatalf("two formations did not pay one gold each after exactly a day: %d -> %d", beginStores.State.Stores.Gold, afterGold)
	}
	_, err = client.OrderArmy(ctx, world.ArmyOrder{Scope: scope, Revision: dry.Revision, CommandID: "cannot-march-dry",
		Order: world.ArmyCommand{Directive: "march", Group: group, Destination: &dest}})
	checkRemoteError(t, err, "army_order_unavailable")
	stop()

	// Record the outcome through the same settlement primitive the tactical
	// engine uses, then resume normal offline recovery and campaign orders.
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		key := founderRuler(scope)
		state, err := loadArmy(t.Context(), tx, key)
		if err != nil {
			return err
		}
		veteran := state.Units[first]
		veteran.Marks = 7
		state.Units[first] = veteran
		loss := []formation.BattleLoss{{Unit: first, HP: 8, Engaged: true}}
		state.SettleBattle("opposed-ford", loss)
		state.SettleBattle("opposed-ford", loss)
		return saveArmy(t.Context(), tx, key, state)
	})
	clock.Store(now.Add(7 * town.Day).UnixNano())
	client, _, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, ref)
	recovered := getArmy(t, ctx, client, scope)
	veteran := recovered.Units[0]
	if veteran.ID != first || veteran.HP != 20 || veteran.Marks != 8 || veteran.Grade() != "veteran" ||
		veteran.EffectiveHits(3) != 6 || recovered.Units[1].EffectiveHits(3) != 3 {
		t.Fatalf("experienced survivors failed to recover or retain their advantage: %+v", recovered.Units)
	}
	armyOrder(t, ctx, client, scope, "retire-home", world.ArmyCommand{Directive: "withdraw", Group: group})
	clock.Store(now.Add(8 * town.Day).UnixNano())
	atHome := getArmy(t, ctx, client, scope)
	if atHome.Groups[0].At != travel.Home || atHome.Groups[0].Grain != 0 {
		t.Fatalf("starved army did not withdraw without inventing stores: %+v", atHome.Groups)
	}
	reloaded := armyOrder(t, ctx, client, scope, "resupplied", world.ArmyCommand{Directive: "resupply", Group: group, Grain: 4})
	if reloaded.View.Groups[0].Short || reloaded.View.Groups[0].Grain != 4 {
		t.Fatalf("home supply did not reopen movement: %+v", reloaded.View.Groups)
	}
	replay, err := client.OrderArmy(ctx, world.ArmyOrder{Scope: scope, CommandID: "march-road",
		Revision: dispatched.View.Revision - 1, Order: world.ArmyCommand{Directive: "march", Group: group, Destination: &dest}})
	if err != nil || !reflect.DeepEqual(replay, dispatched) {
		t.Fatalf("old orders did not replay their original result: %+v, %v", replay, err)
	}
	wagon := getTrade(t, ctx, client, scope).Wagons[0].ID
	armyOrder(t, ctx, client, scope, "escort-home-wagon", world.ArmyCommand{Directive: "escort", Group: group, Wagon: wagon})
	tradeOrder(t, ctx, client, scope, "send-escorted-wagon", world.TradeCommand{Directive: "wander", Wagon: wagon,
		Path: []travel.Hex{travel.Home, {Q: 1}, {Q: 2}}})
	clock.Store(now.Add(8*town.Day + 12*time.Hour).UnixNano())
	escorting := getArmy(t, ctx, client, scope).Groups[0]
	wagons := getTrade(t, ctx, client, scope).Wagons
	if escorting.Task != formation.Escort || escorting.At != (travel.Hex{Q: 1}) ||
		!slices.ContainsFunc(wagons, func(w world.TradeWagon) bool { return w.ID == wagon && w.At == escorting.At }) {
		t.Fatalf("army and wagon did not cross at the same instant: %+v, %+v", escorting, wagons)
	}
}

func armyOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, id string, cmd world.ArmyCommand) world.ArmyReceipt {
	t.Helper()
	before := getArmy(t, ctx, client, scope)
	out, err := client.OrderArmy(ctx, world.ArmyOrder{Scope: scope, CommandID: id, Revision: before.Revision, Order: cmd})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func getArmy(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.ArmyView {
	t.Helper()
	view, err := client.Army(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
