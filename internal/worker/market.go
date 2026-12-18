package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type neutralTrade struct {
	Market town.Goods `json:"market"`
	Abbey  town.Goods `json:"abbey"`
	// Hubs holds the stock of the generated March Markets further east,
	// seeded the first time anyone trades or looks there.
	Hubs map[string]*town.Goods `json:"hubs,omitempty"`
	Road world.RoadCrisis       `json:"road"`
}

// hubGoods is the order specialties take along the March road: March
// Market 2 is a timber yard, 3 a quarry town, 4 a granary, then again.
var hubGoods = [...]string{"timber", "stone", "grain"}

func hubSpecialty(number int) string { return hubGoods[(number-2)%len(hubGoods)] }

// hubWants is the good a hub pays best for: the next one along the cycle.
func hubWants(number int) string { return hubGoods[(number-1)%len(hubGoods)] }

// hubFounding is a hub's opening stock: plenty of its specialty, little of
// what it wants, and a little variety from its number so no two match.
func hubFounding(number int) town.Goods {
	amounts := map[string]int{
		hubSpecialty(number): 30 + number*7%9,
		hubWants(number):     2 + number%3,
	}
	for _, good := range hubGoods {
		if _, set := amounts[good]; !set {
			amounts[good] = 8 + number*5%5
		}
	}
	return town.Goods{Grain: amounts["grain"], Timber: amounts["timber"], Stone: amounts["stone"], Gold: 100 + number*13%40}
}

var basePrices = []world.MarketPrice{{Good: "grain", Ask: 2, Bid: 1}, {Good: "timber", Ask: 3, Bid: 2}, {Good: "stone", Ask: 3, Bid: 2}}

// hubPrices sell a hub's specialty a gold cheaper (and do not buy it back)
// and pay a gold more for what it wants. A wagon hauling one hub's
// specialty to the next hub that wants it earns a gold a unit for a long
// road, which is a trade route worth running but no fortune.
func hubPrices(number int) []world.MarketPrice {
	prices := slices.Clone(basePrices)
	for i := range prices {
		switch prices[i].Good {
		case hubSpecialty(number):
			prices[i].Ask, prices[i].Bid = max(1, prices[i].Ask-1), 0
		case hubWants(number):
			prices[i].Ask, prices[i].Bid = prices[i].Ask+1, prices[i].Bid+1
		}
	}
	return prices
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
	}
	number, hub := world.MarchMarketNumber(id)
	if !hub {
		return nil
	}
	if m.Hubs == nil {
		m.Hubs = make(map[string]*town.Goods)
	}
	if m.Hubs[id] == nil {
		stock := hubFounding(number)
		m.Hubs[id] = &stock
	}
	return m.Hubs[id]
}

func (m *neutralTrade) view(id string) (world.NeutralMarket, bool) {
	if number, hub := world.MarchMarketNumber(id); hub {
		return world.NeutralMarket{ID: id, Name: fmt.Sprintf("March Market %d", number), At: world.MarchMarketAt(number),
			Stock: *m.stock(id), Prices: hubPrices(number)}, true
	}
	switch id {
	case world.OldMarchMarket:
		return world.NeutralMarket{ID: id, Name: "Old March Market", At: frontier.Market, Stock: m.Market, Prices: slices.Clone(basePrices)}, true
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

// knownMarketHubs lists the generated March Markets a ruler has on their map.
func knownMarketHubs(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT q FROM frontier_known WHERE world_id=? AND ruler_id=?
		AND r=0 AND q>=? AND q%?=0 ORDER BY q`, scope.WorldID, scope.RulerID, frontier.HubSpacing, frontier.HubSpacing)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var q int
		if err := rows.Scan(&q); err != nil {
			return nil, err
		}
		ids = append(ids, world.MarchMarketID(q/frontier.HubSpacing+1))
	}
	return ids, rows.Err()
}

func addNeutralTrade(ctx context.Context, tx *sql.Tx, state tradeCommandState, view *world.TradeView) error {
	hubs, err := knownMarketHubs(ctx, tx, state.scope)
	if err != nil {
		return err
	}
	for _, id := range append([]string{world.OldMarchMarket, world.LanternAbbey}, hubs...) {
		market, open := state.ledger.Neutral.view(id)
		if !open {
			continue
		}
		known, err := knowsMarketHex(ctx, tx, state.scope, market.At)
		if err != nil {
			return err
		}
		if !known {
			continue
		}
		if path, err := knownTradeRoute(ctx, tx, state.scope, state.region, state.home, market.At, nil); err == nil {
			market.JourneyHours = caravan.Journey(state.region, path).Hours()
		}
		view.Markets = append(view.Markets, market)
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
	// A buyer's empty wagon can set out from home: it fetches the paid
	// order and hauls it back, all from one order.
	fetch := buy && wagon.At == state.home && market.At != state.home
	if price <= 0 || price != in.Price || wagon.At != from && !fetch {
		return caravan.ErrTerms
	}
	var outbound, path []travel.Hex
	if fetch && (len(in.Path) == 0 || in.Path[0] != market.At) {
		// A wagon sent from home can retrace its steps with the cargo.
		outbound, err = knownTradeRoute(ctx, tx, state.scope, state.region, state.home, market.At, in.Path)
		if err != nil {
			return err
		}
		path = caravan.ReturnRoute(outbound, len(outbound)-1)
	} else {
		// Existing buyers may specify just the loaded market-to-home leg.
		path, err = knownTradeRoute(ctx, tx, state.scope, state.region, from, dest, in.Path)
		if err != nil {
			return err
		}
		if fetch {
			outbound, err = knownTradeRoute(ctx, tx, state.scope, state.region, state.home, market.At, nil)
			if err != nil {
				return err
			}
		}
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
	id := ledger.id("market-sale")
	if fetch {
		// Gold and stock are reserved now, so the price and the goods are
		// both waiting when the wagon arrives to collect them.
		if err := wagon.Dispatch(caravan.Fetching, outbound, state.now, state.region); err != nil {
			return err
		}
		wagon.Cargo, wagon.Sale, wagon.AutoReturn = caravan.Cargo{}, id, false
	} else {
		if err := wagon.Dispatch(caravan.Hauling, path, state.now, state.region); err != nil {
			return err
		}
		wagon.Cargo, wagon.Sale, wagon.AutoReturn = in.Cargo, id, !buy
	}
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
	pack, err := activeMarketPack(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	notice := pack.Ford.Notices["repaired"]
	return s.tradeNotice(ctx, tx, state.scope.RulerID, "market:grain-road:repair", notice.Subject,
		marketpack.Fill(notice.Text, "timber", strconv.Itoa(road.RepairCost.Timber), "stone", strconv.Itoa(road.RepairCost.Stone)), state.now)
}

func (s *store) crossGrainRoad(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, wagon *caravan.Wagon,
	from travel.Hex, region frontier.Region, at time.Time) (bool, error) {
	road := &ledger.Neutral.Road
	sale := ledger.Offers[wagon.Sale]
	// The crisis hits grain coming home from the Old March Market: the wagon's
	// route began at the market and it has just stepped onto the crossing.
	fromMarket := len(wagon.Path) > 0 && wagon.Path[0] == frontier.Market && from != road.At
	if road.Resolved || wagon.At != road.At || !fromMarket || wagon.Cargo.Good != "grain" ||
		!world.IsNeutralMarket(sale.Seller) || sale.Seller == world.LanternAbbey || sale.State != caravan.InTransit {
		return false, nil
	}
	guard, err := availableConvoyWatch(ctx, tx, s.worldID, *wagon, "")
	if err != nil {
		return false, err
	}
	pack, err := activeMarketPack(ctx, tx, s.worldID)
	if err != nil {
		return false, err
	}
	name := pack.WagonName(wagonSerial(wagon.ID))
	if name == "" {
		name = wagon.ID
	}
	if guard.ruler != "" {
		if !slices.Contains(road.Escorts, guard.ruler) {
			road.Escorts = append(road.Escorts, guard.ruler)
		}
		notice := pack.Ford.Notices["escort"]
		return false, s.tradeNotice(ctx, tx, guard.ruler, "market:"+sale.ID+":escort", notice.Subject,
			marketpack.Fill(notice.Text, "wagon", name), at)
	}
	refund := sale.Escrow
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
	notice := pack.Ford.Notices["loss"]
	if road.Losses == 2 {
		notice = pack.Ford.Notices["disrupted"]
	}
	return true, s.tradeNotice(ctx, tx, sale.Buyer, "market:"+sale.ID+":loss", notice.Subject,
		marketpack.Fill(notice.Text, "wagon", name, "gold", strconv.Itoa(refund)), at)
}

// wagonSerial is the number in a wagon's ID, which picks its name.
func wagonSerial(id string) int64 {
	_, digits, _ := strings.Cut(id, "-")
	serial, _ := strconv.ParseInt(digits, 10, 64)
	return serial
}
