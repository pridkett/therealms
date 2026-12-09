package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type neutralTrade struct {
	Market town.Goods       `json:"market"`
	Abbey  town.Goods       `json:"abbey"`
	Road   world.RoadCrisis `json:"road"`
}

func foundingMarket() *neutralTrade {
	return &neutralTrade{
		Market: town.Goods{Grain: 48, Timber: 12, Stone: 4, Gold: 100},
		Abbey:  town.Goods{Grain: 24},
		Road:   world.RoadCrisis{At: travel.PumpHouse, RepairCost: town.Goods{Timber: 2, Stone: 1}},
	}
}

func (m *neutralTrade) stock(id string) *town.Goods {
	switch id {
	case world.OldMarchMarket:
		return &m.Market
	case world.LanternAbbey:
		return &m.Abbey
	default:
		return nil
	}
}

func (m *neutralTrade) view(id string) (world.NeutralMarket, bool) {
	switch id {
	case world.OldMarchMarket:
		return world.NeutralMarket{ID: id, Name: "Old March Market", At: frontier.Market, Stock: m.Market, Prices: []world.MarketPrice{
			{Good: "grain", Ask: 2, Bid: 1}, {Good: "timber", Ask: 3, Bid: 2}, {Good: "stone", Ask: 3, Bid: 2},
		}}, true
	case world.LanternAbbey:
		if m.Road.Losses < 2 {
			return world.NeutralMarket{}, false
		}
		return world.NeutralMarket{ID: id, Name: "Lantern Abbey", At: frontier.Temple, Stock: m.Abbey,
			Prices: []world.MarketPrice{{Good: "grain", Ask: 2}}}, true
	default:
		return world.NeutralMarket{}, false
	}
}

func knowsMarketHex(ctx context.Context, tx *sql.Tx, scope world.Scope, at travel.Hex) (bool, error) {
	var known bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM frontier_known
		WHERE world_id=? AND ruler_id=? AND q=? AND r=?)`, scope.WorldID, scope.RulerID, at.Q, at.R).Scan(&known)
	return known, err
}

func addNeutralTrade(ctx context.Context, tx *sql.Tx, state tradeCommandState, view *world.TradeView) error {
	for _, id := range []string{world.OldMarchMarket, world.LanternAbbey} {
		market, open := state.ledger.Neutral.view(id)
		if !open {
			continue
		}
		known, err := knowsMarketHex(ctx, tx, state.scope, market.At)
		if err != nil {
			return err
		}
		if known {
			view.Markets = append(view.Markets, market)
		}
	}
	road := state.ledger.Neutral.Road
	road.AtCrossing = state.loc.Interior == "" && state.loc.Hex.At == road.At
	if len(view.Markets) > 0 || road.AtCrossing {
		view.RoadCrisis = &road
	}
	return nil
}

func creditTradeStock(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, worldID, party string, goods town.Goods) error {
	if stock := ledger.Neutral.stock(party); stock != nil {
		state := town.State{Stores: *stock}
		state.Credit(goods)
		*stock = state.Stores
		return nil
	}
	return creditTown(ctx, tx, worldID, party, goods)
}

func debitMarketStock(stock *town.Goods, goods town.Goods) error {
	state := town.State{Stores: *stock}
	if err := state.Debit(goods); err != nil {
		return fmt.Errorf("%w: the neutral market has too little unreserved stock", caravan.ErrTerms)
	}
	*stock = state.Stores
	return nil
}

func (s *store) orderMarket(ctx context.Context, tx *sql.Tx, state *tradeCommandState, in world.TradeCommand) error {
	ledger := state.ledger
	if in.Directive == "repair_road" {
		return s.repairGrainRoad(ctx, tx, state)
	}
	market, available := ledger.Neutral.view(in.Site)
	if !available {
		return caravan.ErrTerms
	}
	known, err := knowsMarketHex(ctx, tx, state.scope, market.At)
	if err != nil {
		return err
	}
	if !known {
		return caravan.ErrTerms
	}
	wagon, exists := ledger.Wagons[in.Wagon]
	if !exists || wagon.Owner != state.scope.RulerID || !wagon.Ready(wagon.At) {
		return caravan.ErrVehicle
	}
	if in.Directive == "market_scout" {
		path, err := knownTradeRoute(ctx, tx, state.scope, state.region, wagon.At, market.At, in.Path)
		if err != nil {
			return err
		}
		if err := wagon.Dispatch(caravan.Surveying, path, state.now, state.region); err != nil {
			return err
		}
		ledger.Wagons[wagon.ID] = wagon
		return nil
	}
	if !in.Cargo.Valid() {
		return caravan.ErrCargo
	}
	p := slices.IndexFunc(market.Prices, func(p world.MarketPrice) bool { return p.Good == in.Cargo.Good })
	if p < 0 {
		return caravan.ErrTerms
	}
	price, from, dest, buyer, seller := market.Prices[p].Ask, market.At, state.home, state.scope.RulerID, market.ID
	buy := in.Directive == "market_buy"
	if !buy {
		price, from, dest, buyer, seller = market.Prices[p].Bid, state.home, market.At, market.ID, state.scope.RulerID
	}
	if price <= 0 || price != in.Price || wagon.At != from {
		return caravan.ErrTerms
	}
	path, err := knownTradeRoute(ctx, tx, state.scope, state.region, from, dest, in.Path)
	if err != nil {
		return err
	}
	amount := price * in.Cargo.Units
	if buy {
		if err := state.town.Debit(town.Goods{Gold: amount}); err != nil {
			return err
		}
		if err := debitMarketStock(ledger.Neutral.stock(market.ID), cargoGoods(in.Cargo)); err != nil {
			return err
		}
	} else {
		if err := debitMarketStock(ledger.Neutral.stock(market.ID), town.Goods{Gold: amount}); err != nil {
			return err
		}
		if err := state.town.Debit(cargoGoods(in.Cargo)); err != nil {
			return err
		}
	}
	if err := wagon.Dispatch(caravan.Hauling, path, state.now, state.region); err != nil {
		return err
	}
	id := ledger.id("market-sale")
	wagon.Cargo, wagon.Sale, wagon.AutoReturn = in.Cargo, id, !buy
	ledger.Wagons[wagon.ID] = wagon
	ledger.Offers[id] = caravan.Sale{ID: id, Buyer: buyer, Seller: seller, Route: path, Town: dest,
		Cargo: in.Cargo, Price: price, Escrow: amount, State: caravan.InTransit, Wagon: wagon.ID, Changed: state.now}
	return nil
}

func (s *store) repairGrainRoad(ctx context.Context, tx *sql.Tx, state *tradeCommandState) error {
	road := &state.ledger.Neutral.Road
	if road.Losses < 2 || road.Resolved || state.loc.Interior != "" || state.loc.Hex.At != road.At {
		return fmt.Errorf("%w: repair the disrupted grain road from the crossing", caravan.ErrTerms)
	}
	if err := state.town.Debit(road.RepairCost); err != nil {
		return err
	}
	road.Resolved, road.RepairedBy = true, state.scope.RulerID
	return s.tradeNotice(ctx, tx, state.scope.RulerID, "market:grain-road:repair", "The grain road is repaired",
		"Your town supplied two timber and one stone. Grain can travel the ford without a watch.", state.now)
}

func (s *store) crossGrainRoad(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, wagon *caravan.Wagon,
	from travel.Hex, region frontier.Region, at time.Time) (bool, error) {
	road := &ledger.Neutral.Road
	sale := ledger.Offers[wagon.Sale]
	if road.Resolved || wagon.At != road.At || from != frontier.Market || wagon.Cargo.Good != "grain" ||
		sale.Seller != world.OldMarchMarket || sale.State != caravan.InTransit {
		return false, nil
	}
	guard, err := availableConvoyWatch(ctx, tx, s.worldID, *wagon, "")
	if err != nil {
		return false, err
	}
	if guard.ruler != "" {
		if !slices.Contains(road.Escorts, guard.ruler) {
			road.Escorts = append(road.Escorts, guard.ruler)
		}
		return false, s.tradeNotice(ctx, tx, guard.ruler, "market:"+sale.ID+":escort", "Grain escorted through the ford",
			"Your company's watch kept the wagon and its grain clear of the washed-out road.", at)
	}
	road.Losses++
	if err := creditTradeStock(ctx, tx, ledger, s.worldID, sale.Buyer, town.Goods{Gold: sale.Escrow}); err != nil {
		return false, err
	}
	wagon.Sale, wagon.Cargo, wagon.AutoReturn = "", caravan.Cargo{}, false
	sale.State, sale.Escrow, sale.Changed = caravan.Lost, 0, at
	ledger.Offers[sale.ID] = sale
	if wagon.At == wagon.Home {
		wagon.Stop(caravan.Available)
	} else if err := wagon.Dispatch(caravan.Returning, caravanPath(region, wagon.At, wagon.Home), at, region); err != nil {
		return false, err
	}
	subject := "Grain shipment lost at the ford"
	text := "Water took the grain cargo and the purchase gold was returned. Assign a company to watch the crossing for the next wagon."
	if road.Losses == 2 {
		subject = "Grain road disrupted"
		text = "A second grain shipment failed. Guard the ford, pay for the road repair, or source grain from Lantern Abbey."
	}
	return true, s.tradeNotice(ctx, tx, sale.Buyer, "market:"+sale.ID+":loss", subject, text, at)
}
