package worker

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

var errTownOccupied = errors.New("your former town is held by another ruler")

func settlementController(ctx context.Context, tx *sql.Tx, worldID, origin string) (string, error) {
	var controller string
	err := tx.QueryRowContext(ctx, "SELECT controller FROM occupied_towns WHERE world_id=? AND origin=?", worldID, origin).Scan(&controller)
	if errors.Is(err, sql.ErrNoRows) {
		return origin, nil
	}
	return controller, err
}

func knownSiegeTargets(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]world.SiegeTarget, error) {
	army, err := loadArmy(ctx, tx, founderRuler(scope))
	if err != nil {
		return nil, err
	}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT f.ruler_id, r.ruler_id,r.display_name,f.q,f.r,
		json_extract(CAST(t.document AS TEXT),'$.name')
		FROM frontier_settlements f JOIN town_economies t ON t.world_id=f.world_id AND t.ruler_id=f.ruler_id
		JOIN frontier_known k ON k.world_id=f.world_id AND k.ruler_id=? AND k.q=f.q AND k.r=f.r
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
		JOIN rulers r ON r.world_id=f.world_id AND r.ruler_id=COALESCE(o.controller,f.ruler_id)
		WHERE f.world_id=? AND COALESCE(json_extract(CAST(t.document AS TEXT), '$.ruins'),0)=0 AND r.ruler_id<>? AND NOT EXISTS(
			SELECT 1 FROM sieges s WHERE s.world_id=f.world_id AND s.site_key=f.ruler_id AND s.active=1)`,
		scope.RulerID, scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []world.SiegeTarget{}
	for rows.Next() {
		var target world.SiegeTarget
		if err := rows.Scan(&target.Origin, &target.Ruler.ID, &target.Ruler.Name, &target.At.Q, &target.At.R, &target.Name); err != nil {
			return nil, err
		}
		for id, g := range army.Groups {
			if battleGroupAvailable(g) && region.Adjacent(g.At, target.At) && g.At != target.At {
				row := target
				row.Army = id
				targets = append(targets, row)
			}
		}
	}
	slices.SortFunc(targets, func(a, b world.SiegeTarget) int { return strings.Compare(a.Origin+"/"+a.Army, b.Origin+"/"+b.Army) })
	return targets, rows.Err()
}

func occupiedTownViews(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]world.OccupiedTown, error) {
	rows, err := tx.QueryContext(ctx, `SELECT origin,controller,former,q,r,battle_id,taken_ns FROM occupied_towns
		WHERE world_id=? AND (controller=? OR former=?) ORDER BY taken_ns DESC,origin`, scope.WorldID, scope.RulerID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	var positions []world.OccupiedTown
	for rows.Next() {
		var row world.OccupiedTown
		var at int64
		if err := rows.Scan(&row.Origin, &row.Controller, &row.FormerOwner, &row.At.Q, &row.At.R, &row.Battle, &at); err != nil {
			rows.Close()
			return nil, err
		}
		row.ConqueredAt = time.Unix(0, at).UTC()
		positions = append(positions, row)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range positions {
		row := &positions[i]
		state, err := loadTown(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: row.Origin})
		if err != nil {
			return nil, err
		}
		row.Name = state.Name
		if row.Controller == scope.RulerID {
			row.Stores = state.Stores
		}
	}
	return positions, nil
}

func recordOccupation(ctx context.Context, tx *sql.Tx, worldID, origin, newOwner, oldOwner, battle string, at travel.Hex, when time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO occupied_towns(world_id,origin,controller,former,battle_id,q,r,taken_ns)
		VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(world_id,origin) DO UPDATE SET controller=excluded.controller,
		former=excluded.former,battle_id=excluded.battle_id,taken_ns=excluded.taken_ns`, worldID, origin, newOwner, oldOwner, battle, at.Q, at.R, when.UnixNano())
	return err
}
