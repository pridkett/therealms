package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const caravanMigration = `
	CREATE TABLE caravan_ledger (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		next_ns INTEGER,
		document BLOB NOT NULL
	) STRICT;`

type tradeLedger struct {
	Neutral  *neutralTrade                            `json:"neutral_trade,omitempty"`
	NextID   int64                                    `json:"next_id"`
	Issued   map[string]bool                          `json:"issued"`
	Contacts map[string]map[string]world.TradeContact `json:"contacts"`
	Wagons   map[string]caravan.Wagon                 `json:"wagons"`
	Offers   map[string]caravan.Sale                  `json:"offers"`
}

func loadTrade(ctx context.Context, tx *sql.Tx, worldID string) (tradeLedger, error) {
	var data []byte
	ledger := tradeLedger{Issued: map[string]bool{}, Contacts: map[string]map[string]world.TradeContact{},
		Wagons: map[string]caravan.Wagon{}, Offers: map[string]caravan.Sale{}}
	err := tx.QueryRowContext(ctx, "SELECT document FROM caravan_ledger WHERE world_id = ?", worldID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		ledger.Neutral = foundingMarket()
		return ledger, nil
	}
	if err != nil {
		return ledger, err
	}
	err = json.Unmarshal(data, &ledger)
	if ledger.Neutral == nil {
		ledger.Neutral = foundingMarket()
	}
	return ledger, err
}

func (l *tradeLedger) id(prefix string) string {
	l.NextID++
	return fmt.Sprintf("%s-%06d", prefix, l.NextID)
}

func (l *tradeLedger) provision(ruler string, home travel.Hex) bool {
	if l.Issued[ruler] {
		return false
	}
	id := l.id("wagon")
	l.Issued[ruler] = true
	l.Wagons[id] = caravan.Wagon{ID: id, Owner: ruler, At: home, Home: home, Phase: caravan.Available}
	return true
}

func (l *tradeLedger) setWagonHome(ruler string, home travel.Hex) bool {
	changed := false
	for id, wagon := range l.Wagons {
		if wagon.Owner == ruler && wagon.Home != home {
			wagon.Home = home
			l.Wagons[id] = wagon
			changed = true
		}
	}
	return changed
}

func (l tradeLedger) next() (caravan.Wagon, bool) {
	var next caravan.Wagon
	for _, w := range l.Wagons {
		if !w.Next.IsZero() && (next.ID == "" || w.Next.Before(next.Next) || (w.Next.Equal(next.Next) && voyagePriority(w, next))) {
			next = w
		}
	}
	return next, next.ID != ""
}

// Settler arrivals on the same instant are ordered by dispatch second and
// then by the durable in-game creation number.
func voyagePriority(a, b caravan.Wagon) bool {
	af, bf := a.Voyage != nil && a.Voyage.IsFounding(), b.Voyage != nil && b.Voyage.IsFounding()
	if af != bf {
		return af
	}
	if af {
		as, bs := a.Voyage.Started.Truncate(time.Second), b.Voyage.Started.Truncate(time.Second)
		if !as.Equal(bs) {
			return as.Before(bs)
		}
		if a.Voyage.RulerOrder != b.Voyage.RulerOrder {
			return a.Voyage.RulerOrder < b.Voyage.RulerOrder
		}
	}
	return a.ID < b.ID
}

func saveTrade(ctx context.Context, tx *sql.Tx, worldID string, ledger tradeLedger) error {
	data, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	var due any
	if next, found := ledger.next(); found {
		due = next.Next.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO caravan_ledger(world_id, next_ns, document) VALUES (?, ?, ?)
		ON CONFLICT(world_id) DO UPDATE SET next_ns = excluded.next_ns, document = excluded.document`, worldID, due, data)
	return err
}

// heldCargo is what a sale's seller is owed back when the sale unwinds: the
// wagon's load, or the reserved order when an empty wagon was still on its
// way to collect it.
func heldCargo(wagon caravan.Wagon, sale caravan.Sale) town.Goods {
	if wagon.Cargo.Units == 0 && wagon.Phase != caravan.Hauling {
		return cargoGoods(sale.Cargo)
	}
	return cargoGoods(wagon.Cargo)
}

func cargoGoods(cargo caravan.Cargo) town.Goods {
	grain, timber, stone := cargo.Goods()
	return town.Goods{Grain: grain, Timber: timber, Stone: stone}
}

func (l tradeLedger) view(ruler string, home travel.Hex, at world.Location, region frontier.Region, stores town.State) world.TradeView {
	view := world.TradeView{Home: home, Contacts: []world.TradeContact{}, Wagons: []world.TradeWagon{},
		Offers: []world.TradeOffer{}, Sightings: []world.TradeWagon{}}
	for _, c := range l.Contacts[ruler] {
		view.Contacts = append(view.Contacts, c)
	}
	hasWagon := false
	for _, w := range l.Wagons {
		switch {
		case w.Owner == ruler:
			view.Wagons = append(view.Wagons, world.TradeWagon{Wagon: w, ETA: w.ETA(region)})
			hasWagon = hasWagon || w.Ready(home)
		case at.Interior == "" && w.At == at.Hex.At && !w.Next.IsZero() && w.Step > 0:
			// Passers-by can identify a wagon. The manifest and route are private.
			view.Sightings = append(view.Sightings, world.TradeWagon{Wagon: caravan.Wagon{
				ID: w.ID, At: w.At, Owner: w.Owner, Phase: w.Phase,
			}})
		}
	}
	for _, sale := range l.Offers {
		if sale.Buyer != ruler && sale.Seller != ruler {
			continue
		}
		offer := world.TradeOffer{Sale: sale}
		if sale.Seller == ruler && sale.State == caravan.Funded {
			if !hasWagon {
				offer.Needs = append(offer.Needs, "empty wagon at the shipping town")
			}
			probe := stores
			if probe.Debit(cargoGoods(sale.Cargo)) != nil {
				offer.Needs = append(offer.Needs, "goods above the town reserve")
			}
		}
		view.Offers = append(view.Offers, offer)
	}
	slices.SortFunc(view.Contacts, func(a, b world.TradeContact) int { return strings.Compare(a.Ruler.ID, b.Ruler.ID) })
	slices.SortFunc(view.Wagons, func(a, b world.TradeWagon) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(view.Sightings, func(a, b world.TradeWagon) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(view.Offers, func(a, b world.TradeOffer) int { return strings.Compare(a.ID, b.ID) })
	return view
}

type tradeCommandState struct {
	ledger       *tradeLedger
	scope        world.Scope
	townKey      founder.Key
	controlsTown bool
	town         town.State
	home         travel.Hex
	loc          world.Location
	region       frontier.Region
	now          time.Time
}

func (s *store) tradeState(ctx context.Context, tx *sql.Tx, scope world.Scope) (tradeCommandState, error) {
	state := tradeCommandState{scope: scope}
	var err error
	if state.townKey, state.controlsTown, err = tradeTown(ctx, tx, scope); err != nil {
		return state, err
	}
	if state.town, err = loadTown(ctx, tx, state.townKey); err != nil {
		return state, err
	}
	if state.home, err = settlementAtOrigin(ctx, tx, scope.WorldID, state.townKey.RulerID); err != nil {
		return state, err
	}
	if state.loc, err = loadLocation(ctx, tx, scope); err != nil {
		return state, err
	}
	if state.region, err = loadRegion(ctx, tx, scope.WorldID); err != nil {
		return state, err
	}
	var ledger tradeLedger
	if ledger, err = loadTrade(ctx, tx, scope.WorldID); err != nil {
		return state, err
	}
	state.ledger = &ledger
	calendar, err := s.loadCalendar(ctx, tx)
	state.now = calendar.CampaignTime
	return state, err
}

func tradeTown(ctx context.Context, tx *sql.Tx, scope world.Scope) (founder.Key, bool, error) {
	key, err := courtTownKey(ctx, tx, scope)
	if err != nil {
		return key, false, err
	}
	controller, err := settlementController(ctx, tx, key.WorldID, key.RulerID)
	return key, controller == scope.RulerID, err
}

func (s tradeCommandState) prepareWagons() bool {
	if !s.controlsTown {
		return false
	}
	changed := s.ledger.setWagonHome(s.scope.RulerID, s.home)
	return s.ledger.provision(s.scope.RulerID, s.home) || changed
}

func (s *store) tradeView(ctx context.Context, scope world.Scope) (world.TradeView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.TradeView{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.TradeView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.TradeView{}, err
	}
	state, err := s.tradeState(ctx, tx, scope)
	if err != nil {
		return world.TradeView{}, err
	}
	if state.prepareWagons() {
		if err := saveTrade(ctx, tx, scope.WorldID, *state.ledger); err != nil {
			return world.TradeView{}, err
		}
	}
	view := state.ledger.view(scope.RulerID, state.home, state.loc, state.region, state.town)
	if err := outpostView(ctx, tx, scope, state.region, &view); err != nil {
		return world.TradeView{}, err
	}
	if err := addNeutralTrade(ctx, tx, state, &view); err != nil {
		return world.TradeView{}, err
	}
	view.Watches, err = convoyWatches(ctx, tx, scope)
	if err != nil {
		return world.TradeView{}, err
	}
	if err := describeTrade(ctx, tx, state, &view); err != nil {
		return world.TradeView{}, err
	}
	return view, tx.Commit()
}

func (s *store) orderTrade(ctx context.Context, req world.TradeOrder) (world.TradeReceipt, error) {
	payload := struct {
		world.TradeOrder
		Family string `json:"family"`
	}{req, "trade"}
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.TradeReceipt, error) {
			state, err := s.tradeState(ctx, tx, scope)
			if err != nil {
				return world.TradeReceipt{}, err
			}
			state.prepareWagons()
			oldRevision := state.town.Revision
			if err := s.applyTrade(ctx, tx, &state, req.Order); err != nil {
				return world.TradeReceipt{}, err
			}
			if state.town.Revision != oldRevision {
				if err := saveTown(ctx, tx, state.townKey, state.town); err != nil {
					return world.TradeReceipt{}, err
				}
			}
			if err := saveTrade(ctx, tx, scope.WorldID, *state.ledger); err != nil {
				return world.TradeReceipt{}, err
			}
			view := state.ledger.view(scope.RulerID, state.home, state.loc, state.region, state.town)
			if err := outpostView(ctx, tx, scope, state.region, &view); err != nil {
				return world.TradeReceipt{}, err
			}
			if err := addNeutralTrade(ctx, tx, state, &view); err != nil {
				return world.TradeReceipt{}, err
			}
			view.Watches, err = convoyWatches(ctx, tx, scope)
			if err != nil {
				return world.TradeReceipt{}, err
			}
			if err := describeTrade(ctx, tx, state, &view); err != nil {
				return world.TradeReceipt{}, err
			}
			out := world.TradeReceipt{CommandID: req.CommandID, View: view}
			if req.Order.Directive == "intercept" {
				out.Engagement = state.ledger.Wagons[req.Order.Wagon].Battle
			}
			return out, nil
		})
}

func (s *store) applyTrade(ctx context.Context, tx *sql.Tx, state *tradeCommandState, in world.TradeCommand) error {
	ledger, ruler := state.ledger, state.scope.RulerID
	wagon, owned := ledger.Wagons[in.Wagon]
	sale, open := ledger.Offers[in.Sale]
	switch in.Directive {
	case "purchase", "ship", "supply_siege", "unload", "settle", "supply_outpost", "stand_supply", "market_buy", "market_sell", "repair_road":
		if !state.controlsTown {
			return errTownOccupied
		}
	}
	switch in.Directive {
	case "supply_siege":
		return s.siegeSupplyOrder(ctx, tx, state, in)
	case "market_scout", "market_buy", "market_sell", "repair_road":
		return s.orderMarket(ctx, tx, state, in)
	case "guard_wagon", "release_wagon":
		return watchConvoy(ctx, tx, state, in)
	case "settle", "seek_outpost", "stand_supply", "stop_supply", "supply_outpost":
		return s.orderOutpost(ctx, tx, state, in)
	case "purchase":
		partner := ledger.Contacts[ruler][in.Target]
		if partner.Ruler.ID == "" || in.Price < 1 || in.Price > 10000 {
			return caravan.ErrTerms
		}
		if current, err := tradingRulerAt(ctx, tx, state.scope.WorldID, partner.At); err != nil || current != in.Target {
			if err != nil {
				return err
			}
			return caravan.ErrTerms
		}
		if !in.Cargo.Valid() {
			return caravan.ErrCargo
		}
		path, err := knownTradeRoute(ctx, tx, state.scope, state.region, state.home, partner.At, in.Path)
		if err != nil {
			return err
		}
		slices.Reverse(path)
		price := in.Price * in.Cargo.Units
		if err := state.town.Debit(town.Goods{Gold: price}); err != nil {
			return err
		}
		id := ledger.id("purchase")
		ledger.Offers[id] = caravan.Sale{ID: id, Buyer: ruler, Seller: in.Target, Town: state.home, Cargo: in.Cargo, Route: path,
			Price: in.Price, Escrow: price, State: caravan.Funded, Changed: state.now}
		return s.tradeNotice(ctx, tx, in.Target, "trade:"+id+":funded", "A buyer has funded a trade order",
			fmt.Sprintf("%d units of %s are requested. Your Routes ledger shows the destination and funded price.",
				in.Cargo.Units, in.Cargo.Good), state.now)
	case "ship":
		if !open || sale.Seller != ruler || sale.State != caravan.Funded {
			return caravan.ErrTerms
		}
		if !owned || wagon.Owner != ruler || !wagon.Ready(state.home) {
			return caravan.ErrVehicle
		}
		path := sale.Route
		if len(in.Path) > 0 || len(path) > 0 && path[0] != wagon.At {
			var err error
			path, err = knownTradeRoute(ctx, tx, state.scope, state.region, wagon.At, sale.Town, in.Path)
			if err != nil {
				return err
			}
		}
		if len(path) < 2 || path[len(path)-1] != sale.Town {
			return caravan.ErrRoute
		}
		if err := wagon.Dispatch(caravan.Hauling, path, state.now, state.region); err != nil {
			return err
		}
		if err := state.town.Debit(cargoGoods(sale.Cargo)); err != nil {
			return err
		}
		wagon.Cargo, wagon.Sale, wagon.AutoReturn = sale.Cargo, sale.ID, in.AutoReturn
		sale.State, sale.Wagon, sale.Changed = caravan.InTransit, wagon.ID, state.now
		ledger.Offers[sale.ID], ledger.Wagons[wagon.ID] = sale, wagon
	case "scout", "wander":
		if !owned || wagon.Owner != ruler || !wagon.Ready(wagon.At) {
			return caravan.ErrVehicle
		}
		phase := caravan.Surveying
		if in.Directive == "wander" {
			phase = caravan.Wandering
		}
		if err := wagon.Dispatch(phase, in.Path, state.now, state.region); err != nil {
			return err
		}
		wagon.AutoReturn = in.AutoReturn
		ledger.Wagons[wagon.ID] = wagon
	case "return":
		if !owned || wagon.Owner != ruler || wagon.Voyage != nil || wagon.Battle != "" {
			return caravan.ErrVehicle
		}
		path := caravanPath(state.region, wagon.At, wagon.Home)
		if wagon.Phase == caravan.Hauling || wagon.Phase == caravan.Fetching {
			back := caravan.ReturnRoute(wagon.Path, wagon.Step)
			if back[len(back)-1] == wagon.Home {
				path = back
			}
		}
		if wagon.At == wagon.Home && (wagon.Phase == caravan.Hauling || wagon.Phase == caravan.Fetching || wagon.Phase == caravan.Stopped && wagon.Sale != "") {
			return s.resolveRetreat(ctx, tx, state, wagon, state.now)
		}
		switch wagon.Phase {
		case caravan.Available, caravan.Hauling, caravan.Fetching, caravan.Stopped, caravan.Captured:
			if err := wagon.Dispatch(caravan.Returning, path, state.now, state.region); err != nil {
				return err
			}
			ledger.Wagons[wagon.ID] = wagon
		default:
			return caravan.ErrVehicle
		}
	case "cancel_purchase":
		if !open || sale.Buyer != ruler || sale.State != caravan.Funded {
			return caravan.ErrTerms
		}
		if err := state.credit(ctx, tx, town.Goods{Gold: sale.Escrow}); err != nil {
			return err
		}
		sale.State, sale.Escrow, sale.Changed = caravan.Refunded, 0, state.now
		ledger.Offers[sale.ID] = sale
	case "intercept":
		if !owned || wagon.Owner == ruler || wagon.Step == 0 || state.loc.Interior != "" ||
			wagon.At != state.loc.Hex.At || wagon.Next.IsZero() {
			return caravan.ErrCapture
		}
		return s.interceptConvoy(ctx, tx, state, wagon)
	case "unload":
		if !owned || wagon.Owner != ruler || wagon.At != state.home || !wagon.Next.IsZero() || wagon.Sale != "" || wagon.Voyage != nil || wagon.Battle != "" {
			return caravan.ErrVehicle
		}
		if wagon.Cargo.Units > 0 {
			state.town.Credit(cargoGoods(wagon.Cargo))
		}
		if wagon.SeizedFreight != (town.Goods{}) {
			state.town.Credit(wagon.SeizedFreight)
			wagon.SeizedFreight = town.Goods{}
		}
		wagon.Cargo = caravan.Cargo{}
		wagon.Stop(caravan.Available)
		ledger.Wagons[wagon.ID] = wagon
	default:
		return errInput
	}
	return nil
}

func caravanPath(region frontier.Region, from, to travel.Hex) []travel.Hex {
	return caravanPathWithin(region, from, to, nil)
}

func knownTradeRoute(ctx context.Context, tx *sql.Tx, scope world.Scope, region frontier.Region, from, to travel.Hex,
	requested []travel.Hex) ([]travel.Hex, error) {
	rows, err := tx.QueryContext(ctx, "SELECT q,r FROM frontier_known WHERE world_id = ? AND ruler_id = ?", scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[travel.Hex]bool{from: true}
	for rows.Next() {
		var at travel.Hex
		if err := rows.Scan(&at.Q, &at.R); err != nil {
			return nil, err
		}
		known[at] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(requested) == 0 {
		requested = caravanPathWithin(region, from, to, known)
		if len(requested) == 0 {
			return nil, fmt.Errorf("%w: no known passable path from (%d,%d) to (%d,%d) within %d steps; scout a connecting route", caravan.ErrRoute, from.Q, from.R, to.Q, to.R, caravan.MaxPathHexes-1)
		}
	}
	if err := caravan.ValidateRoute(region, from, requested, known); err != nil {
		return nil, err
	}
	if last := requested[len(requested)-1]; last != to {
		return nil, fmt.Errorf("%w: ends at (%d,%d), expected (%d,%d)", caravan.ErrRoute, last.Q, last.R, to.Q, to.R)
	}
	return slices.Clone(requested), nil
}

// caravanPathWithin finds the quickest wagon route, preferring roads, through
// passable hexes no more than 128 steps from the start, far enough to reach
// the second March hub. With known set, the
// route uses only hexes the ruler has seen.
func caravanPathWithin(region frontier.Region, from, to travel.Hex, known map[travel.Hex]bool) []travel.Hex {
	path, _, ok := frontier.CheapestRoute(from, to, func(at, next travel.Hex) int {
		if (known != nil && !known[next]) || frontier.Distance(from, next) > 128 {
			return 0
		}
		here, there := region.At(at), region.At(next)
		if !there.Passable {
			return 0
		}
		if here.Road && there.Road {
			return 1
		}
		return 2
	})
	if !ok {
		return nil
	}
	return append([]travel.Hex{from}, path...)
}

func (s *store) tradeNotice(ctx context.Context, tx *sql.Tx, ruler, key, subject, body string, at time.Time) error {
	if s.mail == nil || world.IsNeutralMarket(ruler) {
		return nil
	}
	_, err := s.mail.PublishTx(ctx, tx, realmsmail.NoticeInput{RulerID: ruler, EventKey: key, Kind: "campaign",
		Sender: "March Trade Office", Subject: subject, Body: body, Format: doormail.Plain, ReceivedAt: at, AllowBBSCopy: true})
	return err
}

func creditTown(ctx context.Context, tx *sql.Tx, worldID, ruler string, goods town.Goods) error {
	scope := world.Scope{WorldID: worldID, RulerID: ruler}
	key, controls, err := tradeTown(ctx, tx, scope)
	if err != nil {
		return err
	}
	if !controls {
		return deferCourtTradeCredit(ctx, tx, scope, goods)
	}
	return creditTradeSeat(ctx, tx, key, goods)
}

func creditTradeSeat(ctx context.Context, tx *sql.Tx, key founder.Key, goods town.Goods) error {
	state, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	state.Credit(goods)
	return saveTown(ctx, tx, key, state)
}

func deferCourtTradeCredit(ctx context.Context, tx *sql.Tx, scope world.Scope, goods town.Goods) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO court_trade_credits(world_id,ruler_id,grain,timber,stone,gold)
		VALUES(?,?,?,?,?,?) ON CONFLICT(world_id,ruler_id) DO UPDATE
		SET grain=grain+excluded.grain,timber=timber+excluded.timber,stone=stone+excluded.stone,gold=gold+excluded.gold`,
		scope.WorldID, scope.RulerID, goods.Grain, goods.Timber, goods.Stone, goods.Gold)
	return err
}

func releaseCourtTradeCredits(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	key, controls, err := tradeTown(ctx, tx, scope)
	if err != nil || !controls {
		return err
	}
	var goods town.Goods
	err = tx.QueryRowContext(ctx, `DELETE FROM court_trade_credits WHERE world_id=? AND ruler_id=?
		RETURNING grain,timber,stone,gold`, scope.WorldID, scope.RulerID).Scan(&goods.Grain, &goods.Timber, &goods.Stone, &goods.Gold)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return creditTradeSeat(ctx, tx, key, goods)
}

func (s *tradeCommandState) credit(ctx context.Context, tx *sql.Tx, goods town.Goods) error {
	if !s.controlsTown {
		return deferCourtTradeCredit(ctx, tx, s.scope, goods)
	}
	s.town.Credit(goods)
	return nil
}

func (s *store) captureTrade(ctx context.Context, tx *sql.Tx, state *tradeCommandState, wagon caravan.Wagon) error {
	ledger := state.ledger
	victim := wagon.Owner
	if sale, exists := ledger.Offers[wagon.Sale]; exists && sale.State == caravan.InTransit {
		if err := creditTradeStock(ctx, tx, state.ledger, state.scope.WorldID, sale.Buyer, town.Goods{Gold: sale.Escrow}); err != nil {
			return err
		}
		if err := s.tradeNotice(ctx, tx, sale.Buyer, "trade:"+sale.ID+":refund", "Caravan intercepted",
			fmt.Sprintf("%s was seized at %s. Your reserved %d gold has been returned.",
				wagonLabel(ctx, tx, state.scope.WorldID, wagon.ID), placeLabel(state.region, wagon.At), sale.Escrow), state.now); err != nil {
			return err
		}
		if wagon.Cargo.Units == 0 {
			// The wagon was still on its way to collect: the goods never left the market.
			if err := creditTradeStock(ctx, tx, state.ledger, state.scope.WorldID, sale.Seller, heldCargo(wagon, sale)); err != nil {
				return err
			}
		}
		sale.State, sale.Escrow, sale.Changed = caravan.Intercepted, 0, state.now
		ledger.Offers[sale.ID] = sale
	}
	message := fmt.Sprintf("%s was intercepted at %s.", wagonLabel(ctx, tx, state.scope.WorldID, wagon.ID), placeLabel(state.region, wagon.At))
	if wagon.Cargo.Units > 0 {
		message += fmt.Sprintf(" The wagon and its %d units of %s were seized.", wagon.Cargo.Units, wagon.Cargo.Good)
	}
	if voyage := wagon.Voyage; voyage != nil {
		message += fmt.Sprintf(" The captor holds %d grain and %d timber.", voyage.Grain, voyage.Timber)
		if voyage.Households > 0 {
			message += fmt.Sprintf(" %d settler households were displaced and the founding order ended.", voyage.Households)
		}
	}
	if err := s.tradeNotice(ctx, tx, victim, "trade:"+ledger.id("capture"), "Wagon and cargo seized", message, state.now); err != nil {
		return err
	}
	if wagon.Voyage != nil {
		wagon.SeizedFreight = wagon.Voyage.Goods()
		if wagon.Voyage.Households > 0 {
			if err := s.recordDisplacedSettlers(ctx, tx, state.scope.WorldID, ledger.id("displaced"), wagon, state.now); err != nil {
				return err
			}
		}
		wagon.Voyage = nil
	}
	wagon.Owner, wagon.Home, wagon.Sale = state.scope.RulerID, state.home, ""
	wagon.Stop(caravan.Captured)
	ledger.Wagons[wagon.ID] = wagon
	return nil
}

func (s *store) resolveRetreat(ctx context.Context, tx *sql.Tx, state *tradeCommandState, wagon caravan.Wagon, at time.Time) error {
	if sale, exists := state.ledger.Offers[wagon.Sale]; exists && sale.State == caravan.InTransit {
		if err := creditTradeStock(ctx, tx, state.ledger, state.scope.WorldID, sale.Buyer, town.Goods{Gold: sale.Escrow}); err != nil {
			return err
		}
		sale.State, sale.Escrow, sale.Changed = caravan.Refunded, 0, at
		state.ledger.Offers[sale.ID] = sale
		if sale.Seller == state.scope.RulerID {
			if err := state.credit(ctx, tx, cargoGoods(wagon.Cargo)); err != nil {
				return err
			}
		} else if err := creditTradeStock(ctx, tx, state.ledger, state.scope.WorldID, sale.Seller, heldCargo(wagon, sale)); err != nil {
			return err
		}
		wagon.Cargo, wagon.Sale = caravan.Cargo{}, ""
	}
	wagon.Stop(caravan.Available)
	state.ledger.Wagons[wagon.ID] = wagon
	return nil
}

func (s *store) runCaravans(ctx context.Context, tx *sql.Tx, until time.Time) error {
	var next sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT next_ns FROM caravan_ledger WHERE world_id = ?", s.worldID).Scan(&next)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	site, pendingSite, err := dueOutpost(ctx, tx, s.worldID, until)
	if err != nil {
		return err
	}
	if !pendingSite && (!next.Valid || next.Int64 > until.UnixNano()) {
		return s.runArmies(ctx, tx, until)
	}
	ledger, err := loadTrade(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	for {
		wagon, pending := ledger.next()
		wagonDue := pending && !wagon.Next.After(until)
		if pendingSite && (!wagonDue || !site.Next().After(wagon.Next)) {
			if err := s.runArmies(ctx, tx, site.Next()); err != nil {
				return err
			}
			if err := s.advanceOutpost(ctx, tx, &ledger, region, site); err != nil {
				return err
			}
			site, pendingSite, err = dueOutpost(ctx, tx, s.worldID, until)
			if err != nil {
				return err
			}
			continue
		}
		if !wagonDue {
			break
		}
		at := wagon.Next
		if err := s.runArmies(ctx, tx, at); err != nil {
			return err
		}
		if err := updateWagonHome(ctx, tx, s.worldID, &wagon); err != nil {
			return err
		}
		from := wagon.At
		arrived := wagon.Cross(at, region)
		if err := s.moveEscorts(ctx, tx, wagon, from, at); err != nil {
			return err
		}
		scope := world.Scope{WorldID: s.worldID, RulerID: wagon.Owner}
		if err := recordExploration(ctx, tx, scope, wagon.At); err != nil {
			return err
		}
		other, err := tradingRulerAt(ctx, tx, scope.WorldID, wagon.At)
		if err != nil {
			return err
		}
		if _, err := s.learnTradeContact(ctx, tx, &ledger, scope, other, wagon.At, at, "caravan"); err != nil {
			return err
		}
		lost, err := s.crossGrainRoad(ctx, tx, &ledger, &wagon, from, region, at)
		if err != nil {
			return err
		}
		if lost {
			ledger.Wagons[wagon.ID] = wagon
			continue
		}
		if arrived && wagon.Phase == caravan.Returning && wagon.At != wagon.Home {
			if path := caravanPath(region, wagon.At, wagon.Home); len(path) > 1 {
				if err := wagon.Dispatch(caravan.Returning, path, at, region); err != nil {
					return err
				}
				ledger.Wagons[wagon.ID] = wagon
				continue
			}
		}
		handled, err := s.completeOutpostCrossing(ctx, tx, &ledger, &wagon, region, at, arrived)
		if err != nil {
			return err
		}
		if arrived && !handled {
			if err := s.completeTradeLeg(ctx, tx, &ledger, &wagon, region, at); err != nil {
				return err
			}
		}
		ledger.Wagons[wagon.ID] = wagon
		ready := arrived && wagon.Ready(wagon.Home)
		if ready {
			if err := wakeOutpostSupplies(ctx, tx, s.worldID, wagon.Owner, at); err != nil {
				return err
			}
		}
		if handled || ready {
			site, pendingSite, err = dueOutpost(ctx, tx, s.worldID, until)
			if err != nil {
				return err
			}
		}
	}
	if err := saveTrade(ctx, tx, s.worldID, ledger); err != nil {
		return err
	}
	return s.runArmies(ctx, tx, until)
}

func updateWagonHome(ctx context.Context, tx *sql.Tx, worldID string, wagon *caravan.Wagon) error {
	key, controls, err := tradeTown(ctx, tx, world.Scope{WorldID: worldID, RulerID: wagon.Owner})
	if err != nil || !controls {
		return err
	}
	wagon.Home, err = settlementAtOrigin(ctx, tx, worldID, key.RulerID)
	return err
}

func tradingRulerAt(ctx context.Context, tx *sql.Tx, worldID string, at travel.Hex) (string, error) {
	var other string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(o.controller,f.ruler_id) FROM frontier_settlements f
		JOIN town_economies t ON f.world_id = t.world_id AND f.ruler_id = t.ruler_id
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
		LEFT JOIN ruler_courts c ON c.world_id=f.world_id AND c.ruler_id=COALESCE(o.controller,f.ruler_id)
		WHERE f.world_id=? AND f.q=? AND f.r=? AND COALESCE(json_extract(CAST(t.document AS TEXT),'$.ruins'),0)=0
		AND f.ruler_id=COALESCE(NULLIF(c.primary_seat,''),o.controller,f.ruler_id)
		ORDER BY f.ruler_id LIMIT 1`, worldID, at.Q, at.R).Scan(&other)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return other, err
}

func (s *store) learnTradeContact(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, scope world.Scope,
	other string, at travel.Hex, seen time.Time, by string) (bool, error) {
	prior := ledger.Contacts[scope.RulerID][other]
	if other == "" || other == scope.RulerID || prior.Ruler.ID != "" && prior.At == at {
		return false, nil
	}
	ruler, err := contact(ctx, tx, scope.WorldID, other)
	if err != nil {
		return false, err
	}
	key, err := courtTownKey(ctx, tx, world.Scope{WorldID: scope.WorldID, RulerID: other})
	if err != nil {
		return false, err
	}
	settlement, err := loadTown(ctx, tx, key)
	if err != nil {
		return false, err
	}
	if ledger.Contacts[scope.RulerID] == nil {
		ledger.Contacts[scope.RulerID] = make(map[string]world.TradeContact)
	}
	ledger.Contacts[scope.RulerID][other] = world.TradeContact{Ruler: ruler, Town: settlement.Name, At: at, By: by, Seen: seen}
	if prior.Ruler.ID != "" {
		return true, nil
	}
	return true, s.tradeNotice(ctx, tx, scope.RulerID, "trade:contact:"+other, "Trade contact in "+settlement.Name,
		fmt.Sprintf("Your %s learned of %s at %d,%d. Its ruler %s is now a trading contact.", by,
			settlement.Name, at.Q, at.R, ruler.Name), seen)
}

func (s *store) discoverTradeOnArrival(ctx context.Context, tx *sql.Tx, scope world.Scope, at travel.Hex) error {
	other, err := tradingRulerAt(ctx, tx, scope.WorldID, at)
	if err != nil || other == "" {
		return err
	}
	ledger, err := loadTrade(ctx, tx, scope.WorldID)
	if err != nil {
		return err
	}
	cal, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	changed := false
	for _, member := range append(followers, world.PublicRuler{ID: scope.RulerID}) {
		visitor := world.Scope{WorldID: scope.WorldID, RulerID: member.ID}
		learned, err := s.learnTradeContact(ctx, tx, &ledger, visitor, other, at, cal.CampaignTime, "company")
		if err != nil {
			return err
		}
		changed = changed || learned
	}
	if !changed {
		return nil
	}
	return saveTrade(ctx, tx, scope.WorldID, ledger)
}

func (s *store) completeTradeLeg(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, wagon *caravan.Wagon,
	region frontier.Region, at time.Time) error {
	switch wagon.Phase {
	case caravan.Fetching:
		// The wagon has reached the market: load the paid order and haul it home.
		sale := ledger.Offers[wagon.Sale]
		if sale.State == caravan.InTransit && sale.Wagon == wagon.ID {
			path := sale.Route
			if len(path) < 2 || path[0] != wagon.At {
				path = caravanPath(region, wagon.At, sale.Town)
			}
			wagon.Cargo = sale.Cargo
			return wagon.Dispatch(caravan.Hauling, path, at, region)
		}
		wagon.Sale, wagon.AutoReturn = "", true
	case caravan.Hauling:
		sale := ledger.Offers[wagon.Sale]
		if sale.State != caravan.InTransit || sale.Wagon != wagon.ID {
			return caravan.ErrTerms
		}
		destination, controls := sale.Town, true
		if !world.IsNeutralMarket(sale.Buyer) {
			key, licensed, err := tradeTown(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: sale.Buyer})
			if err != nil {
				return err
			}
			controls = licensed
			destination, err = settlementAtOrigin(ctx, tx, s.worldID, key.RulerID)
			if err != nil {
				return err
			}
		}
		if destination != wagon.At || !controls {
			wagon.Stop(caravan.Stopped)
			return s.tradeNotice(ctx, tx, wagon.Owner, "trade:"+sale.ID+":halt", "Destination unavailable",
				"The cargo and purchase payment are still held. Recall the wagon to return them.", at)
		}
		if err := creditTradeStock(ctx, tx, ledger, s.worldID, sale.Buyer, cargoGoods(wagon.Cargo)); err != nil {
			return err
		}
		if err := creditTradeStock(ctx, tx, ledger, s.worldID, sale.Seller, town.Goods{Gold: sale.Escrow}); err != nil {
			return err
		}
		recipient := sale.Buyer
		if world.IsNeutralMarket(recipient) {
			recipient = sale.Seller
		}
		if err := s.tradeNotice(ctx, tx, recipient, "trade:"+sale.ID+":delivered", "Trade cargo delivered",
			fmt.Sprintf("%s unloaded %d %s and settled %d gold.", wagonLabel(ctx, tx, s.worldID, wagon.ID),
				wagon.Cargo.Units, wagon.Cargo.Good, sale.Escrow), at); err != nil {
			return err
		}
		sale.State, sale.Escrow, sale.Changed = caravan.Delivered, 0, at
		ledger.Offers[sale.ID] = sale
		wagon.Cargo, wagon.Sale = caravan.Cargo{}, ""
	case caravan.Returning:
		if sale, exists := ledger.Offers[wagon.Sale]; exists && sale.State == caravan.InTransit {
			if err := creditTradeStock(ctx, tx, ledger, s.worldID, sale.Buyer, town.Goods{Gold: sale.Escrow}); err != nil {
				return err
			}
			if err := creditTradeStock(ctx, tx, ledger, s.worldID, sale.Seller, heldCargo(*wagon, sale)); err != nil {
				return err
			}
			sale.State, sale.Escrow, sale.Changed = caravan.Refunded, 0, at
			ledger.Offers[sale.ID] = sale
			wagon.Cargo, wagon.Sale = caravan.Cargo{}, ""
		}
	}
	if wagon.AutoReturn && wagon.At != wagon.Home && wagon.Phase != caravan.Returning {
		returnPath := caravan.ReturnRoute(wagon.Path, wagon.Step)
		if returnPath[len(returnPath)-1] != wagon.Home {
			returnPath = caravanPath(region, wagon.At, wagon.Home)
		}
		wagon.AutoReturn = false
		return wagon.Dispatch(caravan.Returning, returnPath, at, region)
	}
	wagon.Stop(caravan.Available)
	return nil
}

func (s *store) tradeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/trade", westgateHandler(s.tradeView))
	mux.HandleFunc("POST /v1/trade/order", westgateHandler(s.orderTrade))
}

func (s *store) registerTradeTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_routes", "See your discovered neutral markets and stock, grain-road conditions, trading contacts, escrow, caravans and current-hex sightings. Market journeys use campaign hours. Crossing progress uses campaign seconds. Market buys reserve goods immediately. Even if stock reaches zero, the wagon loads its reserved goods on arrival.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.TradeView, error) {
			view, err := s.tradeView(ctx, mcpScope(c, in.Session))
			view.Text = nil
			return view, mcpGameError(err)
		})
	doormcp.AddTool(server, "route_order", "Give a physical wagon or purchase order: scout, wander, purchase, ship, return, cancel_purchase, intercept, unload, settle, seek_outpost, supply_outpost, stand_supply, stop_supply, guard_wagon, release_wagon, market_scout, market_buy, market_sell, repair_road or supply_siege.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID    string             `json:"command_id"`
			Order world.TradeCommand `json:"order"`
		}) (world.TradeReceipt, error) {
			result, err := s.orderTrade(ctx, world.TradeOrder{Scope: mcpScope(c, in.Session), CommandID: in.ID, Order: in.Order})
			return result, mcpGameError(err)
		})
}
