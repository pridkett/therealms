package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestOneOrderFromHomeFetchesAMarketPurchase(t *testing.T) {
	initial := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, initial)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 79, World: config.WorldID, Grant: "fetch-market", Play: true}
	owner := mcpOwner(caller)
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Tamsin", "westgate-ford", 2)
	ref := world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	stop()
	configureTradeFixture(t, config, initial.Add(50*town.Day), []tradeFixtureTown{
		{ref, travel.Home, town.Goods{Grain: 12, Timber: 6, Stone: 4, Gold: 40}, town.Goods{Grain: 2}},
	})
	client, stop, ctx = runTimedWorld(t, config)
	defer stop()
	walkRecruitment(t, ctx, client, scope, "find-the-market", travel.Hex{Q: 1}, travel.Hex{Q: 2}, travel.PumpHouse, frontier.Market)
	view := getTrade(t, ctx, client, scope)
	pack := marketpack.MustBuiltin()
	wagon := view.Wagons[0]
	if wagon.Name != pack.WagonNames[0] || wagon.Place == "" || wagon.Place != view.Town.Name || view.Text == nil {
		t.Fatalf("the wagon was not named and placed in words: %+v, town %+v", wagon, view.Town)
	}
	var old world.NeutralMarket
	if err := json.Unmarshal([]byte(`{"journey_from_home":950400000000000}`), &old); err != nil || old.Journey() != 264*time.Hour {
		t.Fatalf("saved market journey: %v, %v", old.Journey(), err)
	}
	var previous world.NeutralMarket
	if err := json.Unmarshal([]byte(`{"journey_from_home_nanoseconds":950400000000000}`), &previous); err != nil || previous.Journey() != 264*time.Hour {
		t.Fatalf("previous market journey: %v, %v", previous.Journey(), err)
	}
	if !strings.Contains(string(encodeFixture(t, view.Markets[0])), `"journey_from_home_hours":216`) {
		t.Fatal("journey duration omitted its unit")
	}
	if view.Markets[0].Journey() != 216*time.Hour {
		t.Fatalf("eighteen road hexes should take nine days, got %v", view.Markets[0].Journey())
	}
	if raw := string(encodeFixture(t, wagon)); strings.Contains(raw, "estimated_arrival") || strings.Contains(raw, "next_crossing") {
		t.Errorf("idle wagon has travel times: %s", raw)
	}
	order := world.TradeCommand{Directive: "market_buy", Site: world.OldMarchMarket, Wagon: wagon.ID,
		Cargo: caravan.Cargo{Good: "timber", Units: 3}, Price: 3}
	sent := tradeOrder(t, ctx, client, scope, "fetch-timber", order)
	out := sent.View.Wagons[0]
	if out.ETA.IsZero() || out.Next.IsZero() {
		t.Error("moving wagon lost its travel times")
	}
	if out.Phase != caravan.Fetching || out.Cargo.Units != 0 || out.Destination != "Old March Market" ||
		sent.View.Markets[0].Stock.Timber != 9 || getTown(t, ctx, client, scope).State.Stores.Gold != 31 {
		t.Fatalf("a home order did not reserve and send an empty wagon: %+v, %+v", out, sent.View.Markets[0])
	}
	if out.Crossing == nil || out.Crossing.Elapsed != 0 || out.Crossing.Total != 12*3600 || out.Reserved == nil || *out.Reserved != order.Cargo {
		t.Fatalf("missing crossing or reservation: %+v", out)
	}
	clock.Add(int64(6 * time.Hour))
	halfway := getTrade(t, ctx, client, scope).Wagons[0]
	if halfway.Step != out.Step || halfway.Crossing == nil || halfway.Crossing.Elapsed != 6*3600 || halfway.Crossing.Total != out.Crossing.Total {
		t.Fatalf("missing progress between crossings: %+v", halfway)
	}
	clock.Add(int64(210 * time.Hour))
	loading := getTrade(t, ctx, client, scope).Wagons[0]
	if loading.Reserved != nil || loading.Phase != caravan.Hauling || loading.Cargo != order.Cargo || loading.At != frontier.Market {
		t.Fatalf("the wagon did not load its paid order at the market: %+v", loading)
	}
	clock.Add(int64(216 * time.Hour))
	home := getTrade(t, ctx, client, scope)
	if stores := getTown(t, ctx, client, scope).State.Stores; stores.Timber != 9 || stores.Gold != 31 ||
		!home.Wagons[0].Ready(home.Home) || home.Markets[0].Stock.Gold != 109 {
		t.Fatalf("the fetched timber did not reach town: %+v, %+v", stores, home)
	}

	// A recalled fetch puts everything back where it was.
	order.Cargo.Units = 2
	// Older clients specify the loaded leg from the market to town.
	order.Path = loading.Path
	recalled := tradeOrder(t, ctx, client, scope, "fetch-then-recall", order)
	clock.Add(int64(18 * time.Hour))
	tradeOrder(t, ctx, client, scope, "recall-fetch", world.TradeCommand{Directive: "return", Wagon: wagon.ID})
	clock.Add(int64(2 * town.Day))
	back := getTrade(t, ctx, client, scope)
	if stores := getTown(t, ctx, client, scope).State.Stores; stores.Gold != 31 || stores.Timber != 9 ||
		back.Markets[0].Stock.Timber != 9 || !back.Wagons[0].Ready(back.Home) {
		t.Fatalf("a recalled fetch kept gold or stock: %+v, %+v", stores, back)
	}
	i := slices.IndexFunc(back.Offers, func(o world.TradeOffer) bool { return o.ID == recalled.View.Offers[len(recalled.View.Offers)-1].ID })
	if i < 0 || back.Offers[i].State != caravan.Refunded {
		t.Fatalf("the recalled order was not refunded: %+v", back.Offers)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var active world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &active, false)
	schema := toolInputSchema(t, ctx, agent, "route_order")
	if !strings.Contains(schema, "home to market") || !strings.Contains(schema, "eligible_frontier") {
		t.Fatal("route_order must explain route direction and primary settlement hex")
	}
	args := map[string]any{"session_id": active.SessionID, "command_id": "bad-route"}
	order.Path = []travel.Hex{view.Home, travel.PumpHouse, frontier.Market}
	args["order"] = order
	requireToolRefusal(t, ctx, agent, "route_order", args, "(3,0) is not adjacent")
	order.Path = out.Path
	order.Cargo = caravan.Cargo{Good: "stone", Units: 4}
	args["command_id"], args["order"] = "buy-from-home", order
	var receipt world.TradeReceipt
	callRulerMCP(t, ctx, agent, "route_order", args, &receipt, false)
	if got := receipt.View.Wagons[0]; got.Phase != caravan.Fetching || !slices.Equal(got.Path, order.Path) ||
		receipt.View.Markets[0].Stock.Stone != 0 || got.Reserved == nil || *got.Reserved != order.Cargo {
		t.Fatalf("explicit route failed to reserve exactly one purchase: %+v", got)
	}
	if sale := receipt.View.Offers[len(receipt.View.Offers)-1]; !slices.Equal(sale.Route, caravan.ReturnRoute(order.Path, len(order.Path)-1)) {
		t.Fatalf("wagon will not retrace the route home: %v", sale.Route)
	}
	clock.Add(int64(216 * time.Hour))
	var arrived world.TradeView
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &active, false)
	callRulerMCP(t, ctx, agent, "inspect_routes", map[string]any{"session_id": active.SessionID}, &arrived, false)
	if got := arrived.Wagons[0]; got.Phase != caravan.Hauling || arrived.Markets[0].Stock.Stone != 0 || got.Cargo != order.Cargo {
		t.Fatalf("the empty market did not load reserved goods: %+v", got)
	}
}

func TestKnownMarketRequiresAConnectedRoute(t *testing.T) {
	f := newWestgateMissionFixture(t)
	scope := f.ruler("Tamsin", 71)
	f.tx(func(tx *sql.Tx) error {
		// Knowing a market's location is distinct from knowing a road to it.
		if err := recordExploration(f.ctx, tx, scope, frontier.Market); err != nil {
			return err
		}
		region, err := loadRegion(f.ctx, tx, scope.WorldID)
		if err != nil {
			return err
		}
		check := func(path []travel.Hex, want string) {
			t.Helper()
			_, err := knownTradeRoute(f.ctx, tx, scope, region, travel.Home, frontier.Market, path)
			if !errors.Is(err, caravan.ErrRoute) || !strings.Contains(err.Error(), want) {
				t.Fatalf("route %v gave %v, want %q", path, err, want)
			}
		}
		check(nil, "no known passable path from (0,0) to (18,-4)")
		if err := recordExploration(f.ctx, tx, scope, travel.Home); err != nil {
			return err
		}
		check([]travel.Hex{travel.Home, {Q: 1}, {Q: 2}, travel.PumpHouse}, "unexplored hex (2,0)")
		check([]travel.Hex{travel.Home, {Q: 1}}, "ends at (1,0), expected (18,-4)")
		return nil
	})
}

func TestMarchMarketHubsTradeOnceKnown(t *testing.T) {
	initial := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, initial)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 80, World: config.WorldID, Grant: "march-hub", Play: true}
	owner := mcpOwner(caller)
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Odo", "westgate-ford", 2)
	ref := world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	stop()
	configureTradeFixture(t, config, initial.Add(50*town.Day), []tradeFixtureTown{
		{ref, travel.Home, town.Goods{Grain: 12, Timber: 6, Stone: 4, Gold: 60}, town.Goods{Grain: 2}},
	})
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		route, _ := frontier.Region{Seed: 143}.RoadRoute(travel.Home, travel.Hex{Q: frontier.HubSpacing}, 200)
		for _, at := range route {
			if err := recordExploration(ctx, tx, scope, at); err != nil {
				return err
			}
		}
		return nil
	})
	client, stop, ctx = runTimedWorld(t, config)
	defer stop()
	scope = resumeTradeRuler(t, ctx, client, ref)
	view := getTrade(t, ctx, client, scope)
	hub := slices.IndexFunc(view.Markets, func(m world.NeutralMarket) bool { return m.ID == world.MarchMarketID(2) })
	if hub < 0 {
		t.Fatalf("March Market 2 did not open once its hex was known: %+v", view.Markets)
	}
	market := view.Markets[hub]
	if market.Name != "March Market 2" || market.At != (travel.Hex{Q: frontier.HubSpacing}) || market.Stock != hubFounding(2) ||
		market.Journey() != 59*12*time.Hour { // fifty-nine road hexes at half a day each
		t.Fatalf("March Market 2 = %+v", market)
	}
	if pack := view.Text; pack.Hub(2, hubSpecialty(2)).Factor == "" {
		t.Fatal("March Market 2 has no factor in the market pack")
	}
	var timber world.MarketPrice
	for _, price := range market.Prices {
		if price.Good == hubSpecialty(2) {
			timber = price
		}
	}
	if timber.Good != "timber" || timber.Ask != 2 || timber.Bid != 0 {
		t.Fatalf("the timber yard should sell its timber cheaply: %+v", market.Prices)
	}
	tradeOrder(t, ctx, client, scope, "hub-timber", world.TradeCommand{Directive: "market_buy", Site: market.ID,
		Wagon: view.Wagons[0].ID, Cargo: caravan.Cargo{Good: "timber", Units: 10}, Price: 2})
	clock.Add(int64(60 * town.Day)) // there and back on the winding road
	after := getTrade(t, ctx, client, scope)
	if stores := getTown(t, ctx, client, scope).State.Stores; stores.Timber != 16 || stores.Gold != 48 ||
		after.Markets[hub].Stock.Timber != hubFounding(2).Timber-10 {
		t.Fatalf("the hub's timber did not come home: %+v, %+v", stores, after.Markets[hub])
	}
}

func TestHubSpecialtiesCycleAndPricesStayHonest(t *testing.T) {
	for number := 2; number < 9; number++ {
		stock := hubFounding(number)
		amount := map[string]int{"grain": stock.Grain, "timber": stock.Timber, "stone": stock.Stone}
		if amount[hubSpecialty(number)] < 30 || amount[hubWants(number)] > 5 || hubSpecialty(number) == hubWants(number) {
			t.Fatalf("hub %d stock %+v does not show its specialty %s and want %s", number, stock, hubSpecialty(number), hubWants(number))
		}
		for _, price := range hubPrices(number) {
			if price.Ask < 1 || price.Bid >= price.Ask {
				t.Fatalf("hub %d price %+v lets a wagon buy and sell back at a profit", number, price)
			}
		}
	}
	if hubSpecialty(2) != "timber" || hubSpecialty(3) != "stone" || hubSpecialty(4) != "grain" || hubSpecialty(5) != "timber" {
		t.Fatal("specialties should cycle along the March road")
	}
}
