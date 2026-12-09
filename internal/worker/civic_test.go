package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestThirdRulerSavesHalfBurnedTownAndRefugeesReconcile(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	original := foundTradeRuler(t, ctx, client, config.WorldID, "Oldmarch")
	owner := foundTradeRuler(t, ctx, client, config.WorldID, "Burnward")
	third := foundTradeRuler(t, ctx, client, config.WorldID, "Gateward")
	host := foundTradeRuler(t, ctx, client, config.WorldID, "Harborward")
	oldScope, hostScope := resumeTradeRuler(t, ctx, client, original), resumeTradeRuler(t, ctx, client, host)
	pact, err := client.OrderPact(ctx, world.PactCommand{Scope: oldScope, CommandID: "seek-harbor", Action: "offer", Target: host.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.OrderPact(ctx, world.PactCommand{Scope: hostScope, CommandID: "open-border", Action: "accept", PactID: pact.Pact.ID, Revision: pact.Pact.Revision})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	target, road := travel.Hex{Q: 3}, travel.Hex{Q: 4}
	stock := town.Goods{Grain: 80, Timber: 20, Stone: 20, Gold: 200}
	configureTradeFixture(t, config, now.Add(20*town.Day), []tradeFixtureTown{
		{ref: original, home: target, stores: stock}, {ref: owner, home: travel.Home, stores: stock},
		{ref: third, home: travel.Hex{Q: 6}, stores: stock}, {ref: host, home: travel.Hex{Q: 8}, stores: stock},
	})
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		key := founderRuler(oldScope)
		settlement, err := loadTown(t.Context(), tx, key)
		if err != nil {
			return err
		}
		settlement.Households, settlement.Citizens = 30, 30
		settlement.Completed = []string{"barracks", "timber-landing"}
		if err := saveTown(t.Context(), tx, key, settlement); err != nil {
			return err
		}
		s := store{worldID: config.WorldID, clock: boardClock{zone: time.UTC}}
		initial := siege.State{TownOrigin: original.RulerID, Town: settlement.Name, TownAt: target, Attacker: owner.RulerID, Defender: original.RulerID}
		if err := s.captureOccupation(t.Context(), tx, initial, "initial-assault", now); err != nil {
			return err
		}
		if err := stageSiegeArmy(t.Context(), tx, owner, target, now, 1, 3); err != nil {
			return err
		}
		if err := stageSiegeArmy(t.Context(), tx, third, road, now, 1, 3); err != nil {
			return err
		}
		return recordExploration(t.Context(), tx, world.Scope{WorldID: config.WorldID, RulerID: third.RulerID}, road)
	})
	client, stop, ctx = runTimedWorld(t, config)
	o, r := resumeTradeRuler(t, ctx, client, owner), resumeTradeRuler(t, ctx, client, third)
	hostScope = resumeTradeRuler(t, ctx, client, host)
	in := world.CivicCommand{Action: "raze", Origin: original.RulerID}
	ordered := civicOrder(t, ctx, client, o, "raze-in-two-days", in)
	if len(ordered.View.Towns) != 1 || !ordered.View.Towns[0].NextLoss.Equal(now.Add(town.Day)) {
		t.Fatalf("first loss was not dated one elapsed day after the order: %+v", ordered)
	}
	clock.Store(now.Add(town.Day).UnixNano())
	half := civicTown(t, ctx, client, r, original.RulerID)
	if half.Households != 24 || half.Stage != 1 || len(half.History) != 1 || half.History[0].Households != 6 || !slices.Contains(half.Damage, "barracks") {
		t.Fatalf("the first demolition did not remove six households and damage buildings: %+v", half)
	}
	clock.Store(now.Add(36 * time.Hour).UnixNano())
	saved := civicOrder(t, ctx, client, r, "intervene-before-last-loss", world.CivicCommand{Action: "intervene", Origin: original.RulerID, Army: "siege-army"})
	record := saved.View.Towns[0]
	if record.Battle == "" || record.Phase != civic.Paused || record.Remaining != 12*time.Hour {
		t.Fatalf("battle did not freeze the remaining demolition time: %+v", record)
	}
	field := convoyField(t, ctx, client, r, record.Battle)
	if field.Scene.Assault == nil || !field.Scene.Assault.Weakened {
		t.Fatal("the rescuers did not face the remaining damaged defense")
	}
	stop()

	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		board, err := loadFieldBattle(t.Context(), tx, r, field.ID)
		if err != nil {
			return err
		}
		board.Scene.Assault.Opened = true
		board.Scene.Assault.Held = true
		for i := range board.Scene.Pieces {
			p := &board.Scene.Pieces[i]
			if p.Side == armybattle.Attacker {
				p.At = board.Scene.Assault.Square
				break
			}
		}
		return saveFieldBattle(t.Context(), tx, config.WorldID, board)
	})
	client, _, ctx = runTimedWorld(t, config)
	o, r = resumeTradeRuler(t, ctx, client, owner), resumeTradeRuler(t, ctx, client, third)
	hostScope = resumeTradeRuler(t, ctx, client, host)
	order := world.FieldBattleOrder{Scope: o, CommandID: "retake-burned-town", Battle: field.ID, Revision: field.Revision, Order: armybattle.Order{Action: armybattle.End}}
	result, err := client.OrderFieldBattle(ctx, order)
	if err != nil || result.Battle.Scene.Winner != armybattle.Attacker {
		t.Fatalf("the third ruler did not take the town: %+v, %v", result, err)
	}
	reopened := civicTown(t, ctx, client, r, original.RulerID)
	if reopened.Controller != third.RulerID || reopened.Households != 24 || reopened.Citizens != 0 || reopened.Remaining != 12*time.Hour ||
		len(reopened.History) != 1 || !slices.Contains(reopened.Damage, "barracks") {
		t.Fatalf("ownership transfer lost damaged buildings or restored departed households: %+v", reopened)
	}
	continued := civicOrder(t, ctx, client, r, "resume-last-half", world.CivicCommand{Action: "continue", Origin: original.RulerID})
	if !continued.View.Towns[0].NextLoss.Equal(now.Add(48 * time.Hour)) {
		t.Fatalf("continuation did not use the saved 12 hours: %+v", continued)
	}
	civicOrder(t, ctx, client, r, "preserve-damaged-town", world.CivicCommand{Action: "keep", Origin: original.RulerID})
	civicOrder(t, ctx, client, r, "fund-repairs", world.CivicCommand{Action: "repair", Origin: original.RulerID})
	clock.Store(now.Add(4 * town.Day).UnixNano())
	atHost, err := client.Civic(ctx, hostScope)
	if err != nil || len(atHost.Refugees) != 1 || atHost.Refugees[0].Status != civic.Waiting ||
		atHost.Refugees[0].Host != host.RulerID || !atHost.Refugees[0].Friendly || atHost.Refugees[0].Cost().Grain != 6 {
		t.Fatalf("displaced residents did not prefer the reachable former ally: %+v, %v", atHost, err)
	}
	admission := world.CivicCommand{Action: "admit", Community: atHost.Refugees[0].ID}
	admitted := civicOrder(t, ctx, client, hostScope, "admit-original-households", admission)
	if replay := civicOrder(t, ctx, client, hostScope, "admit-original-households", admission); !reflect.DeepEqual(replay, admitted) {
		t.Fatal("admission replay changed the cohort")
	}
	clock.Store(now.Add(6 * town.Day).UnixNano())
	home := getTown(t, ctx, client, hostScope).State
	remaining := civicTown(t, ctx, client, r, original.RulerID)
	if home.Households != 18 || home.Citizens != 13 || remaining.Households+home.Households-12 != 30 || remaining.Citizens == 0 ||
		remaining.Phase != civic.Retained || len(remaining.History) != 1 || len(remaining.Damage) != 0 {
		t.Fatalf("citizenship, preserved houses and repairs did not reconcile: home %+v, town %+v", home, remaining)
	}
	if replay, err := client.OrderFieldBattle(ctx, order); err != nil || !reflect.DeepEqual(replay, result) {
		t.Fatalf("taking the damaged town twice changed the result: %+v, %v", replay, err)
	}
	civicOrder(t, ctx, client, r, "finish-later", world.CivicCommand{Action: "continue", Origin: original.RulerID})
	clock.Store(now.Add(6*town.Day + 12*time.Hour).UnixNano())
	ruins := civicTown(t, ctx, client, r, original.RulerID)
	if ruins.Phase != civic.Ruins || ruins.Households != 0 || ruins.Rebels != 2 || len(ruins.History) != 2 || ruins.History[1].Households != 22 {
		t.Fatalf("the second interval did not account for the final households and local rebellion: %+v", ruins)
	}
	diplomacy := civicOrder(t, ctx, client, r, "peace-with-rebels", world.CivicCommand{Action: "parley_rebels", Community: "rebels:" + original.RulerID})
	if diplomacy.View.Towns[0].Rebels != 0 || getTown(t, ctx, client, r).State.Households != 14 {
		t.Fatalf("the local rebels were not admitted once through parley: %+v", diplomacy)
	}
}

func civicOrder(t *testing.T, ctx context.Context, c *world.Client, scope world.Scope, id string, cmd world.CivicCommand) world.CivicReceipt {
	t.Helper()
	reply, err := c.OrderCivic(ctx, world.CivicOrder{Scope: scope, CommandID: id, Order: cmd})
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func civicTown(t *testing.T, ctx context.Context, c *world.Client, scope world.Scope, origin string) world.TownCondition {
	t.Helper()
	view, err := c.Civic(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, town := range view.Towns {
		if town.Origin == origin {
			return town
		}
	}
	t.Fatalf("missing town %s in %+v", origin, view)
	return world.TownCondition{}
}
