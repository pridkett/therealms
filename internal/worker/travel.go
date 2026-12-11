package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
		SELECT q, r, interior, revision FROM travel_locations WHERE world_id = ? AND ruler_id = ?`,
		scope.WorldID, scope.RulerID).Scan(&hex.Q, &hex.R, &location.Interior, &location.Revision)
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
		interior = excluded.interior, revision = excluded.revision`,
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

const expeditionTravelReach = 16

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
	return view, tx.Commit()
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
			case !region.Adjacent(from.Hex.At, req.To):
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
			cost := frontier.TravelCost(rules.UnitsPerHex, region.At(from.Hex.At), region.At(req.To))
			if player.RemainingMovement < cost {
				return world.TravelReceipt{}, errTravelBudget
			}
			if err := spendTravel(ctx, tx, &player, cost); err != nil {
				return world.TravelReceipt{}, err
			}
			next, err := saveLocation(ctx, tx, scope, from, req.To, "")
			if err != nil {
				return world.TravelReceipt{}, err
			}
			firstVisit, err := recordFrontierVisit(ctx, tx, scope, req.To)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			if err := moveFollowers(ctx, tx, scope, from.Hex.At, req.To); err != nil {
				return world.TravelReceipt{}, err
			}
			if err := s.discoverTradeOnArrival(ctx, tx, scope, req.To); err != nil {
				return world.TravelReceipt{}, err
			}
			view, err := addTravelSettlements(ctx, tx, scope, region, travelProjection(region, next, player.RemainingMovement, rules))
			if err != nil {
				return world.TravelReceipt{}, err
			}
			ambush, err := s.arrivalAmbush(ctx, tx, scope, region.At(req.To), &view)
			if err != nil {
				return world.TravelReceipt{}, err
			}
			return world.TravelReceipt{CommandID: req.CommandID, Cost: cost, View: view, Ambush: ambush, FirstVisit: firstVisit}, nil
		})
}

func spendTravel(ctx context.Context, tx *sql.Tx, player *world.Snapshot, cost int) error {
	player.RemainingMovement -= cost
	player.Revision++
	return recordSpend(ctx, tx, &world.Receipt{Snapshot: *player}, cost)
}
