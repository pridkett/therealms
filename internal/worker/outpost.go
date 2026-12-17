package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const outpostMigration = `
	CREATE TABLE ruler_creation_order (
		ordinal INTEGER PRIMARY KEY AUTOINCREMENT,
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		UNIQUE(world_id, ruler_id),
		FOREIGN KEY(world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	INSERT INTO ruler_creation_order(world_id, ruler_id) SELECT world_id, ruler_id FROM rulers ORDER BY rowid;
	CREATE TRIGGER assign_ruler_order AFTER INSERT ON rulers BEGIN
		INSERT INTO ruler_creation_order(world_id, ruler_id) VALUES (NEW.world_id, NEW.ruler_id);
	END;
	CREATE TABLE outposts (
		world_id TEXT NOT NULL,
		id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		next_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id, id),
		UNIQUE(world_id, q, r),
		FOREIGN KEY(world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX outpost_due ON outposts(world_id, next_ns, id);
	CREATE TABLE displaced_settlers (
		world_id TEXT NOT NULL REFERENCES world(id),
		id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		households INTEGER NOT NULL CHECK(households > 0),
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		displaced_ns INTEGER NOT NULL,
		PRIMARY KEY(world_id, id)
	) STRICT;`

func saveOutpost(ctx context.Context, tx *sql.Tx, worldID string, state outpost.State) error {
	blob, err := json.Marshal(state)
	if err != nil {
		return err
	}
	var due any
	if at := state.Next(); !at.IsZero() {
		due = at.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO outposts(world_id, id, ruler_id, q, r, next_ns, document) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(world_id, id) DO UPDATE SET next_ns = excluded.next_ns, document = excluded.document`,
		worldID, state.ID, state.Owner, state.At.Q, state.At.R, due, blob)
	return err
}

func ownOutpost(ctx context.Context, tx *sql.Tx, scope world.Scope, id string) (outpost.State, error) {
	var blob []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM outposts WHERE world_id = ? AND ruler_id = ? AND id = ?",
		scope.WorldID, scope.RulerID, id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return outpost.State{}, outpost.ErrSite
	}
	var state outpost.State
	if err == nil {
		err = json.Unmarshal(blob, &state)
	}
	return state, err
}

func dueOutpost(ctx context.Context, tx *sql.Tx, worldID string, until time.Time) (outpost.State, bool, error) {
	var blob []byte
	err := tx.QueryRowContext(ctx, `SELECT document FROM outposts WHERE world_id = ? AND next_ns <= ?
		ORDER BY next_ns, id LIMIT 1`, worldID, until.UnixNano()).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return outpost.State{}, false, nil
	}
	var state outpost.State
	if err == nil {
		err = json.Unmarshal(blob, &state)
	}
	return state, err == nil, err
}

func occupiedSettlements(ctx context.Context, tx *sql.Tx, worldID string) ([]travel.Hex, error) {
	rows, err := tx.QueryContext(ctx, "SELECT q,r FROM frontier_settlements WHERE world_id=? UNION SELECT q,r FROM outposts WHERE world_id=?", worldID, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var occupied []travel.Hex
	for rows.Next() {
		var at travel.Hex
		if err := rows.Scan(&at.Q, &at.R); err != nil {
			return nil, err
		}
		occupied = append(occupied, at)
	}
	return occupied, rows.Err()
}

func outpostView(ctx context.Context, tx *sql.Tx, scope world.Scope, region frontier.Region, view *world.TradeView) error {
	view.Outposts, view.Sites = []outpost.State{}, []frontier.Offer{}
	rows, err := tx.QueryContext(ctx, "SELECT document FROM outposts WHERE world_id = ? AND ruler_id = ? ORDER BY id",
		scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var blob []byte
		var state outpost.State
		if err := rows.Scan(&blob); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(blob, &state); err != nil {
			rows.Close()
			return err
		}
		view.Outposts = append(view.Outposts, state)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	occupied, err := occupiedSettlements(ctx, tx, scope.WorldID)
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT q,r FROM frontier_known WHERE world_id = ? AND ruler_id = ? ORDER BY q,r", scope.WorldID, scope.RulerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at travel.Hex
		if err := rows.Scan(&at.Q, &at.R); err != nil {
			return err
		}
		if offer, ok := region.OutpostOffer(at, occupied); ok {
			view.Sites = append(view.Sites, offer)
		}
	}
	return rows.Err()
}

func (s *store) orderOutpost(ctx context.Context, tx *sql.Tx, state *tradeCommandState, in world.TradeCommand) error {
	wagon := state.ledger.Wagons[in.Wagon]
	if in.Directive == "settle" || in.Directive == "seek_outpost" {
		return startSettlers(ctx, tx, state, in, wagon)
	}
	site, err := ownOutpost(ctx, tx, state.scope, in.Site)
	if err != nil {
		return err
	}
	if in.Directive == "stop_supply" {
		site.Standing, site.NextCheck = nil, time.Time{}
		return saveOutpost(ctx, tx, state.scope.WorldID, site)
	}
	if in.Bundles < 1 || in.Bundles > 2 {
		return outpost.ErrSupply
	}
	path, err := knownTradeRoute(ctx, tx, state.scope, state.region, state.home, site.At, in.Path)
	if err != nil {
		return err
	}
	if in.Directive == "stand_supply" {
		site.Standing = &outpost.Standing{Route: path, Bundles: in.Bundles}
		site.NextCheck = state.now
		return saveOutpost(ctx, tx, state.scope.WorldID, site)
	}
	if wagon.Owner != state.scope.RulerID || !wagon.Ready(state.home) {
		return caravan.ErrVehicle
	}
	return dispatchSupply(state, site, wagon, path, in.Bundles)
}

var errStoresQueued = errors.New("settler stores are queued")

func startSettlers(ctx context.Context, tx *sql.Tx, state *tradeCommandState, cmd world.TradeCommand, wagon caravan.Wagon) error {
	if wagon.Owner != state.scope.RulerID || !wagon.Ready(state.home) {
		return caravan.ErrVehicle
	}
	kit := slices.Index(state.town.Completed, "settler-stores")
	if kit < 0 {
		for i, job := range state.town.Queue {
			if job.Project.ID == "settler-stores" {
				ready := state.town.ConstructionEstimates(state.now, nil)[i]
				if ready.IsZero() {
					return fmt.Errorf("%w, awaiting food and labor before work can resume", errStoresQueued)
				}
				return fmt.Errorf("%w, estimated ready %s", errStoresQueued, ready.UTC().Format(time.RFC3339))
			}
		}
		return outpost.ErrStores
	}
	if state.town.Households < outpost.Households {
		return outpost.ErrHouseholds
	}
	var err error
	path := cmd.Path
	purpose := outpost.Wander
	if cmd.Directive == "settle" {
		if cmd.Primary == nil {
			return outpost.ErrSite
		}
		if err := openOutpostSite(ctx, tx, state, *cmd.Primary); err != nil {
			return err
		}
		path, err = knownTradeRoute(ctx, tx, state.scope, state.region, state.home, *cmd.Primary, path)
		if err != nil {
			return err
		}
		purpose = outpost.Found
	}
	if cmd.Alternate != nil {
		if err := openOutpostSite(ctx, tx, state, *cmd.Alternate); err != nil {
			return err
		}
	}
	var rank int64
	if err := tx.QueryRowContext(ctx, "SELECT ordinal FROM ruler_creation_order WHERE world_id=? AND ruler_id=?",
		state.scope.WorldID, state.scope.RulerID).Scan(&rank); err != nil {
		return err
	}
	if err := wagon.Dispatch(caravan.Settlers, path, state.now, state.region); err != nil {
		return err
	}
	count, residents := state.town.SendHouseholds(outpost.Households)
	wagon.Voyage = &outpost.Voyage{Purpose: purpose, Alternate: cmd.Alternate, Started: state.now, RulerOrder: rank,
		Grain: outpost.BundleGrain, Timber: outpost.BundleTimber, Households: count, Residents: &residents}
	state.town.Completed = slices.Delete(state.town.Completed, kit, kit+1)
	state.ledger.Wagons[wagon.ID] = wagon
	return nil
}

func openOutpostSite(ctx context.Context, tx *sql.Tx, state *tradeCommandState, at travel.Hex) error {
	occupied, err := occupiedSettlements(ctx, tx, state.scope.WorldID)
	if err != nil {
		return err
	}
	if _, offered := state.region.OutpostOffer(at, occupied); !offered {
		return outpost.ErrSite
	}
	var known int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM frontier_known WHERE world_id = ? AND ruler_id = ? AND q = ? AND r = ?",
		state.scope.WorldID, state.scope.RulerID, at.Q, at.R).Scan(&known)
	if errors.Is(err, sql.ErrNoRows) {
		return outpost.ErrSite
	}
	return err
}

func dispatchSupply(state *tradeCommandState, site outpost.State,
	wagon caravan.Wagon, path []travel.Hex, units int) error {
	if err := wagon.Dispatch(caravan.Supplies, path, state.now, state.region); err != nil {
		return err
	}
	bundle := outpost.Bundles(units)
	if err := state.town.Debit(bundle); err != nil {
		return err
	}
	wagon.Voyage = &outpost.Voyage{Purpose: outpost.Supply, Site: site.ID, Started: state.now,
		Grain: bundle.Grain, Timber: bundle.Timber}
	state.ledger.Wagons[wagon.ID] = wagon
	return nil
}

func (s *store) completeOutpostCrossing(ctx context.Context, tx *sql.Tx, ledger *tradeLedger, wagon *caravan.Wagon,
	region frontier.Region, at time.Time, arrived bool) (bool, error) {
	v := wagon.Voyage
	if v == nil {
		return false, nil
	}
	switch v.Purpose {
	case outpost.SiegeSupply:
		if !arrived {
			return true, nil
		}
		if err := s.receiveSiegeSupply(ctx, tx, wagon, at); err != nil {
			return true, err
		}
		return true, returnOutpostWagon(wagon, region, at)
	case outpost.Return:
		if !arrived {
			return true, nil
		}
		if err := s.returnSettlers(ctx, tx, *wagon, at); err != nil {
			return true, err
		}
		wagon.Voyage = nil
		wagon.Stop(caravan.Available)
	case outpost.Supply:
		if !arrived {
			return true, nil
		}
		site, err := ownOutpost(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: wagon.Owner}, v.Site)
		if err != nil {
			return true, err
		}
		site.Deliver(v.Goods(), at)
		if err := saveOutpost(ctx, tx, s.worldID, site); err != nil {
			return true, err
		}
		wagon.Voyage = nil
		return true, returnOutpostWagon(wagon, region, at)
	case outpost.Found, outpost.Wander:
		if !arrived && v.Purpose == outpost.Found {
			return true, nil
		}
		occupied, err := occupiedSettlements(ctx, tx, s.worldID)
		if err != nil {
			return true, err
		}
		if offer, ok := region.OutpostOffer(wagon.At, occupied); ok {
			if err := settleLegacyHouseholds(ctx, tx, s.worldID, *wagon); err != nil {
				return true, err
			}
			site := outpost.State{ID: offer.ID, Owner: wagon.Owner, At: offer.At, FoundedAt: at,
				Name: offer.Name, Resource: offer.Resource, Households: v.Households}
			site.Deliver(v.Goods(), at)
			if err := saveOutpost(ctx, tx, s.worldID, site); err != nil {
				return true, err
			}
			if err := s.tradeNotice(ctx, tx, wagon.Owner, "outpost:"+site.ID+":founded", "An outpost has been founded",
				fmt.Sprintf("Settlers reached %s at %d,%d. Seven supplied days will mature it into a town.", site.Name, site.At.Q, site.At.R), at); err != nil {
				return true, err
			}
			wagon.Voyage = nil
			return true, returnOutpostWagon(wagon, region, at)
		}
		if !arrived {
			return true, nil
		}
		if v.Alternate != nil {
			path := caravanPath(region, wagon.At, *v.Alternate)
			v.Alternate, v.Purpose = nil, outpost.Found
			if len(path) >= 2 {
				return true, wagon.Dispatch(caravan.Settlers, path, at, region)
			}
		}
		if err := s.tradeNotice(ctx, tx, wagon.Owner, "outpost:"+ledger.id("returns"), "Settler caravan returning",
			"The site was unavailable at arrival. The settlers and stores are traveling back to the shipping town.", at); err != nil {
			return true, err
		}
		v.Purpose = outpost.Return
		if wagon.At == wagon.Home {
			if err := s.returnSettlers(ctx, tx, *wagon, at); err != nil {
				return true, err
			}
			wagon.Voyage = nil
		}
		return true, returnOutpostWagon(wagon, region, at)
	}
	return true, nil
}

func settlerHome(ctx context.Context, tx *sql.Tx, worldID string, wagon caravan.Wagon) (founder.Key, error) {
	key := founder.Key{WorldID: worldID, RulerID: wagon.Owner}
	err := tx.QueryRowContext(ctx, `SELECT ruler_id FROM frontier_settlements WHERE world_id=? AND q=? AND r=?`,
		worldID, wagon.Home.Q, wagon.Home.R).Scan(&key.RulerID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return key, err
}

func (s *store) returnSettlers(ctx context.Context, tx *sql.Tx, wagon caravan.Wagon, at time.Time) error {
	key, err := settlerHome(ctx, tx, s.worldID, wagon)
	if err != nil {
		return err
	}
	state, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	voyage := wagon.Voyage
	state.Credit(voyage.Goods())
	if voyage.Residents != nil {
		controller, err := settlementController(ctx, tx, s.worldID, key.RulerID)
		if err != nil {
			return err
		}
		if state.Ruins || controller != wagon.Owner {
			group := civic.Refugees{ID: fmt.Sprintf("former-settlers:%s:%d", wagon.ID, voyage.Started.UnixNano()),
				Origin: key.RulerID, Source: state.Name, Former: wagon.Owner, At: wagon.Home, Households: voyage.Households}
			if err := s.routeRefugees(ctx, tx, &group, at); err != nil {
				return err
			}
		} else {
			state.RestoreHouseholds(voyage.Households, *voyage.Residents)
		}
	}
	return saveTown(ctx, tx, key, state)
}

// Voyages saved before resident tracking kept the settlers in the home
// population. Settle that older balance if the households end up elsewhere.
func settleLegacyHouseholds(ctx context.Context, tx *sql.Tx, worldID string, wagon caravan.Wagon) error {
	if wagon.Voyage.Residents != nil || wagon.Voyage.Households == 0 {
		return nil
	}
	key, err := settlerHome(ctx, tx, worldID, wagon)
	if err != nil {
		return err
	}
	state, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	state.Depart(wagon.Voyage.Households)
	return saveTown(ctx, tx, key, state)
}

func returnOutpostWagon(wagon *caravan.Wagon, region frontier.Region, at time.Time) error {
	if wagon.At == wagon.Home {
		wagon.Stop(caravan.Available)
		return nil
	}
	path := caravan.ReturnRoute(wagon.Path, wagon.Step)
	if path[len(path)-1] != wagon.Home {
		path = caravanPath(region, wagon.At, wagon.Home)
	}
	return wagon.Dispatch(caravan.Returning, path, at, region)
}

func (s *store) advanceOutpost(ctx context.Context, tx *sql.Tx, ledger *tradeLedger,
	region frontier.Region, site outpost.State) error {
	at := site.Next()
	if site.CompleteDay(at) {
		if site.Standing != nil {
			site.NextCheck = at
		}
		if err := s.tradeNotice(ctx, tx, site.Owner, "outpost:"+site.ID+":matured", "An outpost has matured",
			site.Name+" is a town after seven supplied days.", at); err != nil {
			return err
		}
	}
	if site.NextCheck.Equal(at) {
		if err := s.runOutpostSupply(ctx, tx, ledger, region, &site, at); err != nil {
			return err
		}
	}
	return saveOutpost(ctx, tx, s.worldID, site)
}

func wakeOutpostSupplies(ctx context.Context, tx *sql.Tx, worldID, ruler string, at time.Time) error {
	rows, err := tx.QueryContext(ctx, `SELECT document FROM outposts WHERE world_id = ? AND ruler_id = ?
		AND json_type(CAST(document AS TEXT), '$.standing_supply') = 'object'`, worldID, ruler)
	if err != nil {
		return err
	}
	var ready []outpost.State
	for rows.Next() {
		var blob []byte
		var site outpost.State
		if err := rows.Scan(&blob); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(blob, &site); err != nil {
			rows.Close()
			return err
		}
		if site.NextCheck.IsZero() || site.NextCheck.After(at) {
			site.NextCheck = at
			ready = append(ready, site)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, site := range ready {
		if err := saveOutpost(ctx, tx, worldID, site); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) runOutpostSupply(ctx context.Context, tx *sql.Tx, ledger *tradeLedger,
	region frontier.Region, site *outpost.State, at time.Time) error {
	site.NextCheck = time.Time{}
	if site.Standing == nil {
		return nil
	}
	if site.Stores.Grain >= outpost.BundleGrain*2 && site.Stores.Timber >= outpost.BundleTimber*2 {
		return nil
	}
	scope := world.Scope{WorldID: s.worldID, RulerID: site.Owner}
	home, err := settledAt(ctx, tx, scope)
	if err != nil {
		return err
	}
	key, controls, err := tradeTown(ctx, tx, scope)
	if err != nil {
		return err
	}
	if !controls {
		site.Waiting = "The supply order is waiting for a town under your control."
		return nil
	}
	stores, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	site.NextCheck = stores.NextProduction
	var ready caravan.Wagon
	for _, w := range ledger.Wagons {
		if w.Owner != site.Owner {
			continue
		}
		if w.Voyage != nil && w.Voyage.Purpose == outpost.Supply && w.Voyage.Site == site.ID {
			return nil
		}
		if w.Ready(home) && (ready.ID == "" || w.ID < ready.ID) {
			ready = w
		}
		if eta := w.ETA(region); eta.After(at) && (site.NextCheck.IsZero() || eta.Before(site.NextCheck)) {
			site.NextCheck = eta
		}
	}
	if ready.ID == "" {
		site.Waiting = "The supply order is waiting for an empty wagon at home."
		return nil
	}
	state := tradeCommandState{ledger: ledger, scope: scope, town: stores, home: home, region: region, now: at}
	if err := dispatchSupply(&state, *site, ready, site.Standing.Route, site.Standing.Bundles); err != nil {
		if errors.Is(err, town.ErrStock) {
			site.Waiting = "The governor is keeping the home reserves. The next supply shipment is waiting."
			return nil
		}
		return err
	}
	site.Waiting = ""
	return saveTown(ctx, tx, key, state.town)
}

func (s *store) recordDisplacedSettlers(ctx context.Context, tx *sql.Tx, worldID, id string, wagon caravan.Wagon, at time.Time) error {
	if err := settleLegacyHouseholds(ctx, tx, worldID, wagon); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO displaced_settlers(world_id,id,ruler_id,households,q,r,displaced_ns)
		VALUES(?,?,?,?,?,?,?)`, worldID, id, wagon.Owner, wagon.Voyage.Households, wagon.At.Q, wagon.At.R, at.UnixNano())
	if err != nil {
		return err
	}
	group := civic.Refugees{ID: id, Origin: "settlers:" + wagon.ID, Source: "the defeated settler caravan", Former: wagon.Owner,
		At: wagon.At, Households: wagon.Voyage.Households}
	return s.routeRefugees(ctx, tx, &group, at)
}
