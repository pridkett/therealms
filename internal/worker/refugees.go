package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type refugeeDestination struct {
	origin, keeper string
	at             travel.Hex
	distance       int
	friendly       bool
}

func (s *store) routeRefugees(ctx context.Context, tx *sql.Tx, r *civic.Refugees, when time.Time) error {
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	distance := region.Distances(r.At, 24)
	rows, err := tx.QueryContext(ctx, `SELECT f.ruler_id,COALESCE(o.controller,f.ruler_id),f.q,f.r
		FROM frontier_settlements f JOIN town_economies t ON t.world_id=f.world_id AND t.ruler_id=f.ruler_id
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
		LEFT JOIN civic_occupations c ON c.world_id=f.world_id AND c.origin=f.ruler_id
		WHERE f.world_id=? AND f.ruler_id<>? AND COALESCE(json_extract(CAST(t.document AS TEXT),'$.ruins'),0)=0
		AND COALESCE(json_extract(CAST(c.document AS TEXT),'$.phase'),'')<>'burning'
		AND NOT EXISTS(SELECT 1 FROM sieges s WHERE s.world_id=f.world_id AND s.site_key=f.ruler_id AND s.active=1)`, s.worldID, r.Origin)
	if err != nil {
		return err
	}
	var options []refugeeDestination
	for rows.Next() {
		var candidate refugeeDestination
		if err := rows.Scan(&candidate.origin, &candidate.keeper, &candidate.at.Q, &candidate.at.R); err != nil {
			rows.Close()
			return err
		}
		if d, ok := distance[candidate.at]; ok && !slices.Contains(r.Rejected, candidate.origin) {
			candidate.distance = d
			options = append(options, candidate)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range options {
		m := &options[i]
		m.friendly, err = tradePactActive(ctx, tx, s.worldID, r.Former, m.keeper)
		if err != nil {
			return err
		}
	}
	slices.SortFunc(options, func(a, b refugeeDestination) int {
		if a.friendly != b.friendly {
			if a.friendly {
				return -1
			}
			return 1
		}
		if a.distance != b.distance {
			return a.distance - b.distance
		}
		return strings.Compare(a.origin, b.origin)
	})
	if len(options) == 0 {
		r.Host, r.Status, r.Arrive = "", civic.Stranded, time.Time{}
		return saveRefugees(ctx, tx, s.worldID, *r)
	}
	stop := options[0]
	r.Host, r.Status, r.Friendly = stop.origin, civic.Travelling, stop.friendly
	r.Arrive = when.Add(time.Duration(max(1, stop.distance)) * 12 * time.Hour)
	return saveRefugees(ctx, tx, s.worldID, *r)
}

func (s *store) arriveRefugees(ctx context.Context, tx *sql.Tx, id string, at time.Time) error {
	group, err := loadRefugees(ctx, tx, s.worldID, id)
	if err != nil {
		return err
	}
	if group.Status != civic.Travelling || !group.Arrive.Equal(at) {
		return nil
	}
	key := founder.Key{WorldID: s.worldID, RulerID: group.Host}
	town, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	if town.Ruins {
		group.Rejected = append(group.Rejected, group.Host)
		return s.routeRefugees(ctx, tx, &group, at)
	}
	keeper, err := settlementController(ctx, tx, s.worldID, group.Host)
	if err != nil {
		return err
	}
	group.At, err = settledAt(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: group.Host})
	if err != nil {
		return err
	}
	group.Status = civic.Waiting
	if group.Friendly, err = tradePactActive(ctx, tx, s.worldID, group.Former, keeper); err != nil {
		return err
	}
	if err := saveRefugees(ctx, tx, s.worldID, group); err != nil {
		return err
	}
	cost := group.Cost()
	return s.tradeNotice(ctx, tx, keeper, group.ID+":arrive:"+group.Host, "Displaced households seek shelter",
		fmt.Sprintf("%d households from %s reached %s. Welcoming them costs %d grain and %d timber.", group.Households,
			group.Source, town.Name, cost.Grain, cost.Timber), at)
}

func (s *store) decideHouseholds(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.CivicCommand, at time.Time) error {
	r, err := loadRefugees(ctx, tx, scope.WorldID, cmd.Community)
	if err != nil {
		return err
	}
	host := r.Host
	switch {
	case cmd.Action == "parley_rebels" && r.Status == civic.LocalRebels:
		controller, err := settlementController(ctx, tx, scope.WorldID, r.Origin)
		if err != nil {
			return err
		}
		if scope.RulerID != controller && scope.RulerID != r.Former {
			return civic.ErrControl
		}
		host = scope.RulerID
	case r.Status == civic.Waiting && cmd.Action != "parley_rebels":
		controller, err := settlementController(ctx, tx, scope.WorldID, r.Host)
		if err != nil {
			return err
		}
		if controller != scope.RulerID {
			return civic.ErrControl
		}
	default:
		return civic.ErrRefugees
	}
	if cmd.Action == "refuse" {
		r.Rejected = append(r.Rejected, r.Host)
		return s.routeRefugees(ctx, tx, &r, at)
	}
	key := founder.Key{WorldID: scope.WorldID, RulerID: host}
	controller, err := settlementController(ctx, tx, scope.WorldID, host)
	if err != nil {
		return err
	}
	if controller != scope.RulerID {
		return civic.ErrControl
	}
	stock, err := loadTown(ctx, tx, key)
	if err != nil {
		return err
	}
	if err := stock.Debit(r.Cost()); err != nil {
		return err
	}
	stock.Welcomes(r.Origin, r.Households)
	if err := saveTown(ctx, tx, key, stock); err != nil {
		return err
	}
	r.Status, r.Host = civic.Sheltered, host
	if cmd.Action == "parley_rebels" {
		land, err := loadOccupation(ctx, tx, scope.WorldID, r.Origin)
		if err != nil {
			return err
		}
		if land.Origin != "" {
			land.Rebels = max(0, land.Rebels-r.Households)
			if err := saveOccupation(ctx, tx, scope.WorldID, land); err != nil {
				return err
			}
		}
	}
	return saveRefugees(ctx, tx, scope.WorldID, r)
}
