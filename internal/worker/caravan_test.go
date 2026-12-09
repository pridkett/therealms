package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestSixDayCaravanTradeLedgerAndReplay(t *testing.T) {
	dayZero := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, dayZero.Add(-2*town.Day))
	client, stop, ctx := runTimedWorld(t, config)
	seller := foundTradeRuler(t, ctx, client, config.WorldID, "Millward")
	buyer := foundTradeRuler(t, ctx, client, config.WorldID, "Marketward")
	raider := foundTradeRuler(t, ctx, client, config.WorldID, "Fordward")
	stop()

	atSeller, atFord, atBuyer := travel.Hex{}, travel.Hex{Q: 1}, travel.Hex{Q: 2}
	buyerRoad := []travel.Hex{atBuyer, atFord, atSeller}
	configureTradeFixture(t, config, dayZero, []tradeFixtureTown{
		{seller, atSeller, town.Goods{Grain: 12, Timber: 12}, town.Goods{Grain: 2, Timber: 6}},
		{buyer, atBuyer, town.Goods{Grain: 12, Gold: 40}, town.Goods{Grain: 2}},
		{raider, travel.Hex{Q: 1, R: -1}, town.Goods{Grain: 12}, town.Goods{Grain: 2}},
	})

	client, stop, ctx = runTimedWorld(t, config)
	buyerScope := resumeTradeRuler(t, ctx, client, buyer)
	sellerScope := resumeTradeRuler(t, ctx, client, seller)
	raiderScope := resumeTradeRuler(t, ctx, client, raider)
	quote := world.TradeCommand{Directive: "purchase", Target: seller.RulerID, Cargo: caravan.Cargo{Good: "timber", Units: 6}, Price: 2}
	_, err := client.OrderTrade(ctx, world.TradeOrder{Scope: buyerScope, CommandID: "unknown-town", Order: quote})
	checkRemoteError(t, err, "trade_order_unavailable")
	survey := getTrade(t, ctx, client, buyerScope)
	if len(survey.Contacts) != 0 || len(survey.Wagons) != 1 {
		t.Fatalf("undiscovered partner or duplicate wagon: %+v", survey)
	}
	tradeOrder(t, ctx, client, buyerScope, "survey-westgate", world.TradeCommand{
		Directive: "scout", Wagon: survey.Wagons[0].ID, Path: buyerRoad, AutoReturn: true,
	})
	clock.Store(dayZero.UnixNano())
	known := getTrade(t, ctx, client, buyerScope)
	if len(known.Contacts) != 1 || known.Contacts[0].Ruler.ID != seller.RulerID ||
		known.Wagons[0].At != atBuyer || len(getTrade(t, ctx, client, raiderScope).Contacts) != 0 {
		t.Fatalf("wagon scouting did not discover a private trading contact and return: %+v", known)
	}
	wagon := getTrade(t, ctx, client, sellerScope).Wagons[0].ID
	purchased := tradeOrder(t, ctx, client, buyerScope, "fund-first", quote)
	first := purchased.View.Offers[0].Sale
	if first.Escrow != 12 || getTown(t, ctx, client, buyerScope).State.Stores.Gold != 28 {
		t.Fatalf("day zero cash and escrow = %+v", first)
	}
	order := world.TradeCommand{Directive: "ship", Wagon: wagon, Sale: first.ID, AutoReturn: true}
	shipped := tradeOrder(t, ctx, client, sellerScope, "dispatch-first", order)
	if shipped.View.Wagons[0].Cargo != quote.Cargo || getTown(t, ctx, client, sellerScope).State.Stores.Timber != 6 {
		t.Fatalf("day zero cargo did not leave the seller’s stock: %+v", shipped.View)
	}

	clock.Store(dayZero.Add(town.Day).UnixNano())
	finished := getTrade(t, ctx, client, buyerScope).Offers[0]
	saleStock := getTown(t, ctx, client, sellerScope).State.Stores
	if finished.State != caravan.Delivered || finished.Escrow != 0 || saleStock.Timber != 6 || saleStock.Gold != 12 ||
		getTown(t, ctx, client, buyerScope).State.Stores.Timber != 6 {
		t.Fatalf("day one did not settle exactly six timber at 2 gold: %+v, %+v", finished, saleStock)
	}
	if replay := tradeOrder(t, ctx, client, sellerScope, "dispatch-first", order); !reflect.DeepEqual(replay, shipped) {
		t.Fatal("a late dispatch replay edited a settled order")
	}
	second := tradeOrder(t, ctx, client, buyerScope, "fund-second", quote).View.Offers[1]
	sale := getTrade(t, ctx, client, sellerScope).Offers[1]
	if len(sale.Needs) != 2 || second.State != caravan.Funded {
		t.Fatalf("the second order did not disclose both missing prerequisites: %+v", sale)
	}
	stop()

	clock.Store(dayZero.Add(2 * town.Day).UnixNano())
	addFixtureTimber(t, config, seller, 6)
	client, stop, ctx = runTimedWorld(t, config)
	sellerScope = resumeTradeRuler(t, ctx, client, seller)
	buyerScope = resumeTradeRuler(t, ctx, client, buyer)
	raiderScope = resumeTradeRuler(t, ctx, client, raider)
	before := getTrade(t, ctx, client, sellerScope)
	if !before.Wagons[0].Ready(atSeller) || len(before.Offers[1].Needs) != 0 {
		t.Fatalf("the empty wagon was not actually home at day two: %+v", before)
	}
	tradeOrder(t, ctx, client, sellerScope, "dispatch-second", world.TradeCommand{
		Directive: "ship", Wagon: wagon, Sale: second.ID,
	})
	route, err := client.Travel(ctx, raiderScope)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.MoveOverland(ctx, world.TravelMove{Scope: raiderScope, CommandID: "walk-to-ford",
		Revision: route.Location.Revision, To: atFord}); err != nil {
		t.Fatal(err)
	}
	if sightings := getTrade(t, ctx, client, raiderScope).Sightings; len(sightings) != 0 {
		t.Fatalf("wagon became visible before co-location: %+v", sightings)
	}
	clock.Store(dayZero.Add(2*town.Day + 12*time.Hour).UnixNano())
	sight := getTrade(t, ctx, client, raiderScope).Sightings
	if len(sight) != 1 || sight[0].ID != wagon || sight[0].Cargo.Units != 0 || len(sight[0].Path) != 0 {
		t.Fatalf("local passers-by got the hidden manifest or missed the actual wagon: %+v", sight)
	}
	capture := world.TradeCommand{Directive: "intercept", Wagon: wagon}
	intercepted := tradeOrder(t, ctx, client, raiderScope, "take-wagon", capture)
	if !slices.ContainsFunc(intercepted.View.Wagons, func(w world.TradeWagon) bool {
		return w.ID == wagon && w.At == atFord && w.Owner == raider.RulerID && w.Cargo == quote.Cargo
	}) {
		t.Fatalf("the victors did not receive the physical wagon and manifest: %+v", intercepted.View)
	}
	clock.Store(dayZero.Add(6 * town.Day).UnixNano())
	saleStock = getTown(t, ctx, client, sellerScope).State.Stores
	purchaseStock := getTown(t, ctx, client, buyerScope).State.Stores
	end := getTrade(t, ctx, client, sellerScope)
	if len(end.Wagons) != 0 || end.Offers[1].State != caravan.Intercepted || end.Offers[1].Escrow != 0 ||
		purchaseStock.Timber != 6 || purchaseStock.Gold != 28 || saleStock.Timber != 6 || saleStock.Gold != 12 {
		t.Fatalf("day six ledger is wrong: buyer %+v, seller %+v, routes %+v", purchaseStock, saleStock, end)
	}
	again := tradeOrder(t, ctx, client, raiderScope, "take-wagon", capture)
	if !reflect.DeepEqual(again, intercepted) || getTown(t, ctx, client, buyerScope).State.Stores != purchaseStock {
		t.Fatal("interception replay changed money, cargo or wagon")
	}
}

type tradeFixtureTown struct {
	ref      world.RulerRef
	home     travel.Hex
	stores   town.Goods
	reserves town.Goods
}

func configureTradeFixture(t *testing.T, config Config, dayZero time.Time, fixtures []tradeFixtureTown) {
	t.Helper()
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		for _, fixture := range fixtures {
			ref := fixture.ref
			if _, err := tx.ExecContext(t.Context(), "UPDATE frontier_settlements SET q = ?, r = ? WHERE world_id = ? AND ruler_id = ?",
				fixture.home.Q, fixture.home.R, ref.WorldID, ref.RulerID); err != nil {
				return err
			}
			key := founder.Key{WorldID: ref.WorldID, RulerID: ref.RulerID}
			state, err := loadTown(t.Context(), tx, key)
			if err != nil {
				return err
			}
			// The documented worked ledger isolates this trade from taxes and subsistence.
			state.NextProduction, state.Stores, state.Reserves = dayZero.Add(10*town.Day), fixture.stores, fixture.reserves
			if err := saveTown(t.Context(), tx, key, state); err != nil {
				return err
			}
		}
		return nil
	})
}

func addFixtureTimber(t *testing.T, config Config, ref world.RulerRef, units int) {
	t.Helper()
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		key := founder.Key{WorldID: ref.WorldID, RulerID: ref.RulerID}
		state, err := loadTown(t.Context(), tx, key)
		if err != nil {
			return err
		}
		state.Credit(town.Goods{Timber: units})
		return saveTown(t.Context(), tx, key, state)
	})
}

func updateTradeFixture(t *testing.T, config Config, f func(*sql.Tx) error) {
	t.Helper()
	storage, err := openStore(t.Context(), config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.db.Close()
	tx, err := storage.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func foundTradeRuler(t *testing.T, ctx context.Context, client *world.Client, worldID, name string) world.RulerRef {
	t.Helper()
	owner := world.OwnerRef{WorldID: worldID, OwnerID: "trade-" + name}
	r := createTestRuler(t, ctx, client, owner, name)
	ref := world.RulerRef{WorldID: worldID, OwnerID: owner.OwnerID, RulerID: r.ID}
	scope := resumeTradeRuler(t, ctx, client, ref)
	frontier, err := client.SurveyFrontier(ctx, scope)
	if err != nil || len(frontier.Sites) == 0 {
		t.Fatalf("founding survey failed: %+v, %v", frontier, err)
	}
	state := founderOrder(t, ctx, client, scope, 0, "settle", founder.Command{Kind: founder.ChooseTown, TownID: frontier.Sites[0].ID})
	state = founderOrder(t, ctx, client, scope, state.Revision, "draft", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	state = founderOrder(t, ctx, client, scope, state.Revision, "save", founder.Command{Kind: founder.SaveHero})
	founderOrder(t, ctx, client, scope, state.Revision, "confirm", founder.Command{Kind: founder.Confirm})
	return ref
}

func resumeTradeRuler(t *testing.T, ctx context.Context, client *world.Client, ref world.RulerRef) world.Scope {
	t.Helper()
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func tradeOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, id string, order world.TradeCommand) world.TradeReceipt {
	t.Helper()
	receipt, err := client.OrderTrade(ctx, world.TradeOrder{Scope: scope, CommandID: id, Order: order})
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func getTrade(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.TradeView {
	t.Helper()
	state, err := client.Trade(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
