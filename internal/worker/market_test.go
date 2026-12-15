package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestQuietBoardTradesEscortsAndResolvesARegionalGrainShortage(t *testing.T) {
	initial := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, initial)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 78, World: config.WorldID, Grant: "quiet-market", Play: true}
	owner := mcpOwner(caller)
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", 2)
	ref := world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	stop()
	configureTradeFixture(t, config, initial.Add(50*town.Day), []tradeFixtureTown{
		{ref, travel.Home, town.Goods{Grain: 12, Timber: 6, Stone: 4, Gold: 40}, town.Goods{Grain: 2}},
	})
	client, stop, ctx = runTimedWorld(t, config)
	walkRecruitment(t, ctx, client, scope, "discover-neutrals", travel.Hex{Q: 1}, travel.Hex{Q: 2}, travel.PumpHouse, frontier.Market)
	view := getTrade(t, ctx, client, scope)
	if len(view.Contacts) != 0 || len(view.Markets) != 1 || view.Markets[0].ID != world.OldMarchMarket ||
		view.Markets[0].Stock != (town.Goods{Grain: 48, Timber: 12, Stone: 4, Gold: 100}) {
		t.Fatalf("quiet market did not expose finite stock independent of rulers: %+v", view)
	}
	wagon := view.Wagons[0].ID
	settle := func(days int) world.TradeView {
		t.Helper()
		clock.Add(int64(time.Duration(days) * town.Day))
		return getTrade(t, ctx, client, scope)
	}
	send := func(command, market string) {
		t.Helper()
		tradeOrder(t, ctx, client, scope, command, world.TradeCommand{Directive: "market_scout", Site: market, Wagon: wagon})
	}
	buy := func(command, market, good string, units, price int) world.TradeReceipt {
		t.Helper()
		return tradeOrder(t, ctx, client, scope, command, world.TradeCommand{
			Directive: "market_buy", Site: market, Wagon: wagon, Cargo: caravan.Cargo{Good: good, Units: units}, Price: price,
		})
	}
	saleStatus := func(view world.TradeView, id string) caravan.SaleStatus {
		t.Helper()
		i := slices.IndexFunc(view.Offers, func(offer world.TradeOffer) bool { return offer.ID == id })
		if i < 0 {
			t.Fatalf("sale %s disappeared", id)
		}
		if view.Offers[i].Escrow != 0 {
			t.Fatalf("settled sale retained escrow: %+v", view.Offers[i])
		}
		return view.Offers[i].State
	}
	send("timber-wagon-to-market", world.OldMarchMarket)
	settle(10)
	buyOrder := world.TradeCommand{
		Directive: "market_buy", Site: world.OldMarchMarket, Wagon: wagon, Cargo: caravan.Cargo{Good: "timber", Units: 3}, Price: 3,
	}
	purchased := tradeOrder(t, ctx, client, scope, "buy-timber", buyOrder)
	id := purchased.View.Offers[0].ID
	if stock := getTown(t, ctx, client, scope).State.Stores; stock.Gold != 31 || stock.Timber != 6 ||
		purchased.View.Markets[0].Stock.Timber != 9 || purchased.View.Offers[0].Escrow != 9 {
		t.Fatalf("the reservation failed to lock gold and physical stock: %+v, %+v", stock, purchased)
	}
	landed := settle(10)
	if stock := getTown(t, ctx, client, scope).State.Stores; stock.Gold != 31 || stock.Timber != 9 ||
		landed.Markets[0].Stock.Gold != 109 || saleStatus(landed, id) != caravan.Delivered {
		t.Fatalf("quiet board timber trade failed to settle: %+v, %+v", stock, landed)
	}
	if retry := tradeOrder(t, ctx, client, scope, "buy-timber", buyOrder); !reflect.DeepEqual(retry, purchased) {
		t.Fatal("a lost market purchase acknowledgement reserved stock twice")
	}
	sold := tradeOrder(t, ctx, client, scope, "sell-stone-to-neutral-buyer", world.TradeCommand{
		Directive: "market_sell", Site: world.OldMarchMarket, Wagon: wagon,
		Cargo: caravan.Cargo{Good: "stone", Units: 2}, Price: 2,
	})
	id = sold.View.Offers[len(sold.View.Offers)-1].ID
	landed = settle(20)
	if stock := getTown(t, ctx, client, scope).State.Stores; stock.Stone != 2 || stock.Gold != 35 ||
		landed.Markets[0].Stock.Gold != 105 || landed.Markets[0].Stock.Stone != 6 || saleStatus(landed, id) != caravan.Delivered {
		t.Fatalf("standing neutral bid did not pay or receive its stone: %+v, %+v", stock, landed)
	}
	for i, step := range []string{"first", "second"} {
		send(step+"-grain-scout", world.OldMarchMarket)
		settle(10)
		before := getTown(t, ctx, client, scope).State.Stores.Gold
		enRoute := buy(step+"-grain", world.OldMarchMarket, "grain", 6, 2)
		id = enRoute.View.Offers[len(enRoute.View.Offers)-1].ID
		loss := settle(10)
		// The town keeps earning on the long road, so the refund shows as
		// gold no lower than before the purchase.
		if gold := getTown(t, ctx, client, scope).State.Stores.Gold; loss.RoadCrisis == nil || loss.RoadCrisis.Losses != i+1 ||
			loss.RoadCrisis.Resolved || saleStatus(loss, id) != caravan.Lost || gold < before {
			t.Fatalf("grain loss did not reconcile cargo and refund: gold %d (was %d), %+v", gold, before, loss)
		}
	}
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		ledger, err := loadTown(ctx, tx, founderRuler(scope))
		if err != nil {
			return err
		}
		// Exercise real subsistence with an expanded settlement and an empty
		// reserve, without waiting additional production days after the losses.
		ledger.Households = 24
		ledger.Stores.Grain = 0
		ledger.NextProduction = config.Now().Add(time.Second)
		return saveTown(ctx, tx, founderRuler(scope), ledger)
	})
	client, stop, ctx = runTimedWorld(t, config)
	clock.Add(int64(time.Second))
	if state := getTown(t, ctx, client, scope).State; !state.Shortage {
		t.Fatal("the unfed settlement did not report a real production shortage")
	}
	scope = resumeTradeRuler(t, ctx, client, ref)
	walkRecruitment(t, ctx, client, scope, "abbey-road", travel.PumpHouse, travel.Hex{Q: 2}, travel.Hex{Q: 1},
		travel.Home, travel.Hex{R: 1}, frontier.Temple)
	view = getTrade(t, ctx, client, scope)
	if len(view.Markets) != 2 || view.Markets[1].ID != world.LanternAbbey || view.RoadCrisis.Losses != 2 ||
		view.Markets[0].Stock.Grain != 36 {
		t.Fatalf("alternate neutral supplier was missing after restart: %+v", view)
	}
	temple, err := client.Temple(ctx, world.RulerQueryScope{Scope: scope, Target: world.LanternAbbey})
	if err != nil || temple.Town != "Lantern Abbey" || len(temple.Patients) != 2 {
		t.Fatalf("neutral sanctuary was unavailable: %+v, %v", temple, err)
	}
	send("way-to-abbey", world.LanternAbbey)
	settle(10)
	relief := buy("source-abbey-grain", world.LanternAbbey, "grain", 12, 2)
	view = settle(10)
	if state := getTown(t, ctx, client, scope).State; state.Shortage || state.Stores.Grain < 1 ||
		view.Markets[1].Stock.Grain != 12 || saleStatus(view, relief.View.Offers[len(relief.View.Offers)-1].ID) != caravan.Delivered {
		t.Fatalf("the alternate grain route did not resolve the shortage: %+v, %+v", state, view)
	}
	scope = resumeTradeRuler(t, ctx, client, ref)
	walkRecruitment(t, ctx, client, scope, "old-ford-route", travel.Hex{R: 1}, travel.Home,
		travel.Hex{Q: 1}, travel.Hex{Q: 2}, travel.PumpHouse)
	tradeOrder(t, ctx, client, scope, "watch-the-ford", world.TradeCommand{Directive: "guard_wagon", Wagon: wagon})
	send("escort-wagon-to-market", world.OldMarchMarket)
	settle(10)
	guarded := buy("escorted-grain", world.OldMarchMarket, "grain", 6, 2)
	view = settle(10)
	if saleStatus(view, guarded.View.Offers[len(guarded.View.Offers)-1].ID) != caravan.Delivered ||
		view.RoadCrisis.Losses != 2 || !reflect.DeepEqual(view.RoadCrisis.Escorts, []string{ruler.ID}) {
		t.Fatalf("the company's watch did not escort the grain: %+v", view)
	}
	before := getTown(t, ctx, client, scope).State.Stores
	repaired := tradeOrder(t, ctx, client, scope, "repair-low-ford", world.TradeCommand{Directive: "repair_road"})
	after := getTown(t, ctx, client, scope).State.Stores
	if !repaired.View.RoadCrisis.Resolved || repaired.View.RoadCrisis.RepairedBy != ruler.ID ||
		before.Timber-after.Timber != 2 || before.Stone-after.Stone != 1 {
		t.Fatalf("repair did not reconcile supplies and reopen the road: %+v, %+v, %+v", repaired, before, after)
	}
	if replay := tradeOrder(t, ctx, client, scope, "repair-low-ford", world.TradeCommand{Directive: "repair_road"}); !reflect.DeepEqual(replay, repaired) {
		t.Fatal("a repair replay changed the recorded contribution")
	}
	tradeOrder(t, ctx, client, scope, "release-market-watch", world.TradeCommand{Directive: "release_wagon", Wagon: wagon})
	send("repaired-wagon-to-market", world.OldMarchMarket)
	settle(10)
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var agentScope world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &agentScope, false)
	var current world.TradeView
	callRulerMCP(t, ctx, agent, "inspect_routes", map[string]any{"session_id": agentScope.SessionID}, &current, false)
	if current.RoadCrisis == nil || !current.RoadCrisis.Resolved || current.Markets[0].Stock.Grain != 30 {
		t.Fatalf("MCP did not recover the same finite stock and repaired road: %+v", current)
	}
	var reopened world.TradeReceipt
	callRulerMCP(t, ctx, agent, "route_order", map[string]any{"session_id": agentScope.SessionID, "command_id": "unguarded-repaired-road",
		"order": world.TradeCommand{Directive: "market_buy", Site: world.OldMarchMarket, Wagon: wagon,
			Cargo: caravan.Cargo{Good: "grain", Units: 2}, Price: 2}}, &reopened, false)
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": agentScope.SessionID}, nil, false)
	scope = resumeTradeRuler(t, ctx, client, ref)
	view = settle(10)
	if saleStatus(view, reopened.View.Offers[len(reopened.View.Offers)-1].ID) != caravan.Delivered || view.RoadCrisis.Losses != 2 {
		t.Fatal("the repaired ford still required a watch")
	}
	known, err := client.SurveyFrontier(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	other := world.OwnerRef{WorldID: config.WorldID, OwnerID: "late-founder"}
	foundRecruitTown(t, ctx, client, other, "Isha", "stoneford-rise", 1)
	afterFounding, err := client.SurveyFrontier(ctx, scope)
	if err != nil || !reflect.DeepEqual(known.Known, afterFounding.Known) ||
		!reflect.DeepEqual(getTrade(t, ctx, client, scope).RoadCrisis, view.RoadCrisis) {
		t.Fatal("another ruler changed existing roads, landmarks or their crisis history")
	}
	stop()
}
