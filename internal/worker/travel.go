package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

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

var (
	errTravelRevision = errors.New("the party location has changed; reopen the map before moving")
	errTravelInterior = errors.New("finish the expedition or retreat before traveling overland")
	errTravelBudget   = errors.New("the party has insufficient movement for another world hex")
)

func rulesOn(ctx context.Context, tx *sql.Tx, worldID, day string) (world.MovementRules, error) {
	rules := world.MovementRules{UnitsPerHex: 12, DailyHexes: 8}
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
	if input.EffectiveOn != "" || input.UnitsPerHex < 1 || input.UnitsPerHex > 1000 || input.DailyHexes < 1 || input.DailyHexes > 1000 {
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
	hex := travel.Home
	err := tx.QueryRowContext(ctx, `
		SELECT q, r, interior, revision FROM travel_locations WHERE world_id = ? AND ruler_id = ?`,
		scope.WorldID, scope.RulerID).Scan(&hex.Q, &hex.R, &location.Interior, &location.Revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return world.Location{}, err
	}
	place, ok := travel.At(hex)
	if !ok {
		return world.Location{}, travel.ErrBlocked
	}
	location.Hex = place
	return location, nil
}

func saveLocation(ctx context.Context, tx *sql.Tx, scope world.Scope, from world.Location, to travel.Hex, interior string) (world.Location, error) {
	place, ok := travel.At(to)
	if !ok {
		return world.Location{}, travel.ErrBlocked
	}
	next := world.Location{Hex: place, Interior: interior, Revision: from.Revision + 1}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO travel_locations(world_id, ruler_id, q, r, interior, revision) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO UPDATE SET q = excluded.q, r = excluded.r,
		interior = excluded.interior, revision = excluded.revision`,
		scope.WorldID, scope.RulerID, to.Q, to.R, interior, next.Revision)
	return next, err
}

func travelProjection(location world.Location, remaining int, rules world.MovementRules) (world.TravelView, error) {
	view := world.TravelView{Location: location, Remaining: remaining, Rules: rules}
	if location.Interior == "" {
		from := location.Hex.At
		distance, err := travel.Distance(from, travel.PumpHouse)
		if err != nil {
			return world.TravelView{}, err
		}
		view.Neighbors = travel.Neighbors(from)
		view.ThresholdCost = distance*rules.UnitsPerHex + 1
	}
	return view, nil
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
	view, err := travelProjection(loc, player.RemainingMovement, rules)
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
			switch {
			case from.Revision != req.Revision:
				return world.TravelReceipt{}, errTravelRevision
			case from.Interior != "":
				return world.TravelReceipt{}, errTravelInterior
			case !travel.CanMove(from.Hex.At, req.To):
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
			if player.RemainingMovement < rules.UnitsPerHex {
				return world.TravelReceipt{}, errTravelBudget
			}
			if err := spendTravel(ctx, tx, &player, rules.UnitsPerHex); err != nil {
				return world.TravelReceipt{}, err
			}
			next, err := saveLocation(ctx, tx, scope, from, req.To, "")
			if err != nil {
				return world.TravelReceipt{}, err
			}
			view, err := travelProjection(next, player.RemainingMovement, rules)
			return world.TravelReceipt{CommandID: req.CommandID, Cost: rules.UnitsPerHex, View: view}, err
		})
}

func spendTravel(ctx context.Context, tx *sql.Tx, player *world.Snapshot, cost int) error {
	player.RemainingMovement -= cost
	player.Revision++
	return recordSpend(ctx, tx, &world.Receipt{Snapshot: *player}, cost)
}
