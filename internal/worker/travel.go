package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const travelMigration = `
	CREATE TABLE movement_rules (
		world_id TEXT NOT NULL REFERENCES world(id),
		effective_day TEXT NOT NULL,
		units_per_hex INTEGER NOT NULL CHECK (units_per_hex > 0),
		daily_hexes INTEGER NOT NULL CHECK (daily_hexes > 0),
		PRIMARY KEY (world_id, effective_day)
	) STRICT;
	CREATE TABLE travel_locations (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		interior TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	INSERT INTO travel_locations(world_id, ruler_id, q, r, interior, revision)
	SELECT world_id, ruler_id,
		CASE WHEN COALESCE(json_extract(CAST(state AS TEXT), '$.result.reprieved'), '') <> '' THEN 0 ELSE 3 END,
		0,
		CASE WHEN json_type(CAST(state AS TEXT), '$.result') = 'object' THEN '' ELSE 'westgate-pump-house' END,
		1
	FROM westgate_encounters;
`

// A caller inside a site can recover the actual charge even after the
// movement budget resets. Older entries have no recorded quote.
const entryCostMigration = `
	ALTER TABLE travel_locations ADD COLUMN entry_cost INTEGER NOT NULL DEFAULT 0;
`

// frontierVisitMigration remembers the hexes each party has stood on, so the
// lobby can announce an encounter site the first time the party arrives.
const frontierVisitMigration = `
	CREATE TABLE frontier_visits (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		PRIMARY KEY (world_id, ruler_id, q, r),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	INSERT INTO frontier_visits(world_id, ruler_id, q, r)
	SELECT world_id, ruler_id, q, r FROM travel_locations;
`

// recordFrontierVisit reports whether this is the party's first time on the hex.
func recordFrontierVisit(ctx context.Context, tx *sql.Tx, scope world.Scope, at travel.Hex) (bool, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO frontier_visits(world_id, ruler_id, q, r) VALUES (?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, scope.WorldID, scope.RulerID, at.Q, at.R)
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	return added == 1, err
}

var (
	errUnsafeTravel   = errors.New("the quoted solo step is unavailable")
	errTravelRevision = errors.New("the party location has changed; reopen the map before moving")
	errTravelInterior = errors.New("finish the expedition or retreat before traveling overland")
	errTravelBudget   = errors.New("the party has insufficient movement for another world hex")
)

func rulesOn(ctx context.Context, tx *sql.Tx, worldID, day string) (world.MovementRules, error) {
	rules := world.DefaultMovementRules()
	err := tx.QueryRowContext(ctx, `
		SELECT effective_day, units_per_hex, daily_hexes FROM movement_rules
		WHERE world_id = ? AND effective_day <= ? ORDER BY effective_day DESC LIMIT 1`, worldID, day).
		Scan(&rules.EffectiveOn, &rules.UnitsPerHex, &rules.DailyHexes)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return rules, err
}

func (s *store) setMovementRules(ctx context.Context, input world.TravelSettings) (world.MovementRules, error) {
	if input.WorldID != s.worldID {
		return world.MovementRules{}, errWorld
	}
	if !input.ValidPolicy() {
		return world.MovementRules{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.MovementRules{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.MovementRules{}, err
	}
	day, err := time.Parse(time.DateOnly, calendar.BoardDay)
	if err != nil {
		return world.MovementRules{}, err
	}
	rules := input.MovementRules
	rules.EffectiveOn = day.AddDate(0, 0, 1).Format(time.DateOnly)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO movement_rules(world_id, effective_day, units_per_hex, daily_hexes) VALUES (?, ?, ?, ?)
		ON CONFLICT(world_id, effective_day) DO UPDATE SET units_per_hex = excluded.units_per_hex, daily_hexes = excluded.daily_hexes`,
		s.worldID, rules.EffectiveOn, rules.UnitsPerHex, rules.DailyHexes)
	if err != nil {
		return world.MovementRules{}, err
	}
	return rules, tx.Commit()
}

func loadLocation(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.Location, error) {
	var location world.Location
	hex, err := settledAt(ctx, tx, scope)
	if err != nil {
		return world.Location{}, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT q, r, interior, revision, entry_cost FROM travel_locations WHERE world_id = ? AND ruler_id = ?`,
		scope.WorldID, scope.RulerID).Scan(&hex.Q, &hex.R, &location.Interior, &location.Revision, &location.EntryCost)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return world.Location{}, err
	}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return world.Location{}, err
	}
	location.Hex = regionalLandmark(region, hex)
	return location, nil
}

func saveLocation(ctx context.Context, tx *sql.Tx, scope world.Scope, from world.Location, to travel.Hex, interior string) (world.Location, error) {
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return world.Location{}, err
	}
	next := world.Location{Hex: regionalLandmark(region, to), Interior: interior, Revision: from.Revision + 1}
	if err := recordExploration(ctx, tx, scope, to); err != nil {
		return world.Location{}, err
	}
	if interior == "" {
		if err := recordMissionVisit(ctx, tx, scope, region.At(to)); err != nil {
			return world.Location{}, err
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO travel_locations(world_id, ruler_id, q, r, interior, revision) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO UPDATE SET q = excluded.q, r = excluded.r,
		interior = excluded.interior, revision = excluded.revision, entry_cost = 0`,
		scope.WorldID, scope.RulerID, to.Q, to.R, interior, next.Revision)
	return next, err
}

func regionalLandmark(region frontier.Region, at travel.Hex) travel.Landmark {
	if existing, ok := travel.At(at); ok {
		return existing
	}
	tile := region.At(at)
	name := tile.Landmark
	if name == "" {
		name = fmt.Sprintf("Hex %d,%d", at.Q, at.R)
	}
	terrain := tile.Terrain
	if tile.Road {
		terrain += ", road"
	}
	return travel.Landmark{At: at, ID: fmt.Sprintf("hex-%d-%d", at.Q, at.R), Name: name, Terrain: terrain}
}

func travelProjection(region frontier.Region, location world.Location, remaining int, rules world.MovementRules) world.TravelView {
	view := world.TravelView{Location: location, Remaining: remaining, Rules: rules}
	if location.Interior == "" {
		from := region.At(location.Hex.At)
		if from.Service == "temple" {
			view.PublicTemple = from.Landmark
		}
		view.ThresholdCost = expeditionEntryCost(region, from.At, travel.PumpHouse, rules.UnitsPerHex)
		for _, near := range frontier.Neighborhood(from.At) {
			cost := frontier.TravelCost(rules.UnitsPerHex, from, region.At(near))
			if cost > 0 {
				landmark := regionalLandmark(region, near)
				landmark.Cost = cost
				view.Neighbors = append(view.Neighbors, landmark)
			}
		}
	}
	return view
}

const expeditionTravelReach = 32

// expeditionEntryCost includes the first dungeon square. Keep the site's
// existing overland reach and price the best route within that area.
func expeditionEntryCost(region frontier.Region, from, site travel.Hex, maximum int) int {
	reachable := region.Distances(site, expeditionTravelReach)
	if _, ok := reachable[from]; !ok {
		return 0
	}
	_, cost, ok := frontier.CheapestRoute(from, site, func(from, to travel.Hex) int {
		if _, allowed := reachable[to]; !allowed {
			return 0
		}
		return frontier.TravelCost(maximum, region.At(from), region.At(to))
	})
	if !ok {
		return 0
	}
	return cost + 1
}

func (s *store) travelView(ctx context.Context, scope world.Scope) (world.TravelView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.TravelView{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.TravelView{}, err
	}
	loc, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return world.TravelView{}, err
	}
	player, err := readSnapshot(ctx, tx, scope)
	if err != nil {
		return world.TravelView{}, err
	}
	rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
	if err != nil {
		return world.TravelView{}, err
	}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return world.TravelView{}, err
	}
	view, err := addTravelSettlements(ctx, tx, scope, region, travelProjection(region, loc, player.RemainingMovement, rules))
	if err != nil {
		return world.TravelView{}, err
	}
	if loc.Interior == "" {
		pack, err := activeSignaturePack(ctx, tx, scope.WorldID)
		if err != nil {
			return world.TravelView{}, err
		}
		view.Sites = []world.ExpeditionSite{{ID: world.WestgateSite, At: travel.PumpHouse, EntryCost: view.ThresholdCost, Unreachable: view.ThresholdCost == 0, Approaches: []string{"loading", "gallery", "toll"}}}
		quote := func(id string, at travel.Hex, approaches ...string) {
			cost := expeditionEntryCost(region, loc.Hex.At, at, rules.UnitsPerHex)
			view.Sites = append(view.Sites, world.ExpeditionSite{ID: id, At: at, EntryCost: cost, Unreachable: cost == 0, Approaches: approaches})
		}
		quote(world.OrchardSite, expedition.OrchardGrounds, "orchard-upper", "orchard-lower")
		for _, site := range pack.RescueSites() {
			quote(site.ID, travel.Hex{Q: site.Hex[0], R: site.Hex[1]}, "north", "south")
		}
	}
	return view, tx.Commit()
}

var errTravelQuote = errors.New("confirm travel before entering")

// MCP callers supply zero until they have seen the current quote. Check
// the price inside the same transaction as the movement deduction.
func confirmEntry(req world.WestgateStart, cost int) error {
	if cost > 1 && req.ConfirmedCost != nil && *req.ConfirmedCost != cost {
		return fmt.Errorf("%w: entry costs %d movement including the march. Check get_overland and set confirmed_entry_cost to %d", errTravelQuote, cost, cost)
	}
	return nil
}

func arrivalStep(tile frontier.Tile, view world.TravelView, cost int) world.TravelStep {
	step := world.TravelStep{At: tile.At, Cost: cost, Road: tile.Road, Terrain: tile.Terrain, Place: tile.Landmark}
	switch {
	case view.Settlement != nil:
		step.Place = view.Settlement.Name
		switch site := view.Settlement; site.Kind {
		case world.SettlementFounding:
			step.Description = "Unclaimed land. Settlers can establish an outpost here."
			if site.Relation == world.SettlementReserved {
				step.Description = "Reserved for a founding company."
			}
		case world.SettlementRuins:
			step.Description = "Ruins. No town services remain."
		case world.SettlementOutpost:
			step.Description = "Outpost without town facilities."
		default:
			step.Description = "Town. See get_overland for local services and access."
		}
	case tile.Service != "":
		step.Description = "Public " + tile.Service + "."
	case tile.Memo != "":
		step.Description = tile.Memo
	case tile.Landmark != "":
		step.Description = "Landmark on " + tile.Terrain + ". No public service here."
	}
	if _, ok := surveyOffer(tile); ok {
		step.Description += " This visit counts toward the survey automatically."
	}
	return step
}

// Check only new edges of the sight radius, before saveLocation records
// them. The party already sees the opening neighborhood even on a new map.
func newlySeen(ctx context.Context, tx *sql.Tx, scope world.Scope, from, to travel.Hex) (map[travel.Hex]bool, error) {
	found := make(map[travel.Hex]bool)
	for _, at := range frontier.Neighborhood(to) {
		if frontier.Distance(from, at) <= 1 {
			continue
		}
		var known bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM frontier_known WHERE world_id=? AND ruler_id=? AND q=? AND r=?)", scope.WorldID, scope.RulerID, at.Q, at.R).Scan(&known)
		if err != nil {
			return nil, err
		}
		if !known {
			found[at] = true
		}
	}
	return found, nil
}

func (s *store) moveOverland(ctx context.Context, req world.TravelMove) (world.TravelReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.TravelReceipt, error) {
			from, err := loadLocation(ctx, tx, scope)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			region, err := loadRegion(ctx, tx, scope.WorldID)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			following, err := travelLeader(ctx, tx, scope.WorldID, scope.RulerID)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			switch {
			case following != "":
				return world.TravelReceipt{}, errFollowing
			case from.Revision != req.Revision:
				return world.TravelReceipt{}, errTravelRevision
			case from.Interior != "":
				return world.TravelReceipt{}, errTravelInterior
			case len(req.Then) >= 128:
				return world.TravelReceipt{}, travel.ErrBlocked
			}
			rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			player, err := readSnapshot(ctx, tx, scope)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			var receipt world.TravelReceipt
			receipt.CommandID = req.CommandID
			for _, to := range append([]travel.Hex{req.To}, req.Then...) {
				if !region.Adjacent(from.Hex.At, to) {
					return world.TravelReceipt{}, travel.ErrBlocked
				}
				cost := frontier.TravelCost(rules.UnitsPerHex, region.At(from.Hex.At), region.At(to))
				// A follower can join after a caller reads the map. Check the
				// entire solo order inside the transaction before any debit.
				if req.SafeSoloCost != 0 {
					followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
					if err != nil {
						return world.TravelReceipt{}, err
					}
					if len(followers) != 0 || len(req.Then) != 0 || cost != req.SafeSoloCost || wildernessExposure(region.At(to)) != 0 {
						return world.TravelReceipt{}, errUnsafeTravel
					}
				}
				if player.RemainingMovement < cost {
					return world.TravelReceipt{}, errTravelBudget
				}
				if err := spendTravel(ctx, tx, &player, cost); err != nil {
					return world.TravelReceipt{}, err
				}
				discovered, err := newlySeen(ctx, tx, scope, from.Hex.At, to)
				if err != nil {
					return world.TravelReceipt{}, err
				}
				next, err := saveLocation(ctx, tx, scope, from, to, "")
				if err != nil {
					return world.TravelReceipt{}, err
				}
				firstVisit, err := recordFrontierVisit(ctx, tx, scope, to)
				if err != nil {
					return world.TravelReceipt{}, err
				}
				if err := moveFollowers(ctx, tx, scope, from.Hex.At, to); err != nil {
					return world.TravelReceipt{}, err
				}
				if err := s.discoverTradeOnArrival(ctx, tx, scope, to); err != nil {
					return world.TravelReceipt{}, err
				}
				view, err := addTravelSettlements(ctx, tx, scope, region, travelProjection(region, next, player.RemainingMovement, rules))
				if err != nil {
					return world.TravelReceipt{}, err
				}
				// Use the same settlement names as get_overland. An ambush
				// clears neighbors from the final view, so capture them first.
				step := arrivalStep(region.At(to), view, cost)
				for _, near := range view.Neighbors {
					if discovered[near.At] && (region.At(near.At).Landmark != "" || near.Name != regionalLandmark(region, near.At).Name) {
						step.Discovered = append(step.Discovered, near)
					}
				}
				ambush, err := s.arrivalAmbush(ctx, tx, scope, region.At(to), &view)
				if err != nil {
					return world.TravelReceipt{}, err
				}
				receipt.Steps = append(receipt.Steps, step)
				receipt.Cost += cost
				receipt.View, receipt.Ambush, receipt.FirstVisit = view, ambush, firstVisit
				if ambush != nil {
					break
				}
				from = next
			}
			return receipt, nil
		})
}

// Record the amount paid by this ruler only. A second company may
// share the leader's location without having paid for the entry.
func expeditionEntryReceipt(ctx context.Context, tx *sql.Tx, scope world.Scope, id string, cost int, scene world.WestgateScene) (world.WestgateReceipt, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE travel_locations SET entry_cost = ? WHERE world_id=? AND ruler_id=? AND interior=?`, cost, scope.WorldID, scope.RulerID, scene.Site); err != nil {
		return world.WestgateReceipt{}, err
	}
	return world.WestgateReceipt{EntryCost: cost, CommandID: id, Scene: scene}, nil
}

func spendTravel(ctx context.Context, tx *sql.Tx, player *world.Snapshot, cost int) error {
	player.RemainingMovement -= cost
	player.Revision++
	return recordSpend(ctx, tx, &world.Receipt{Snapshot: *player}, cost)
}
