package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// settlementViews filters real settlements and potential town sites to the known
// hexes. Pass the seat separately so a traveler retains their home reference.
func settlementViews(ctx context.Context, tx *sql.Tx, scope world.Scope, known map[travel.Hex]bool,
	region frontier.Region, occupied []travel.Hex, seat string,
) (map[travel.Hex]world.Settlement, *world.Settlement, error) {
	views := make(map[travel.Hex]world.Settlement)
	for at := range known {
		if offer, eligible := region.OutpostOffer(at, occupied); eligible {
			views[at] = world.Settlement{ID: offer.ID, At: at, Name: offer.Name, Kind: world.SettlementFounding,
				Relation: world.SettlementUnclaimed, Resource: offer.Resource}
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT f.ruler_id,f.q,f.r,
		COALESCE(o.controller,f.ruler_id),COALESCE(NULLIF(r.display_name,''),'Founding ruler'),
		COALESCE(json_extract(CAST(p.state AS TEXT),'$.town.id'),''),
		COALESCE(NULLIF(json_extract(CAST(t.document AS TEXT),'$.name'),''),json_extract(CAST(p.state AS TEXT),'$.town.name'),''),
		COALESCE(json_extract(CAST(p.state AS TEXT),'$.town.output'),''),
		COALESCE(json_extract(CAST(p.state AS TEXT),'$.confirmed'),0),
		COALESCE(o.battle_id<>'resettlement' AND o.controller<>f.ruler_id,0),
		COALESCE(json_extract(CAST(t.document AS TEXT),'$.ruins'),0),
		COALESCE(json_extract(CAST(p.state AS TEXT),'$.town.services'),'[]'),
		COALESCE(json_extract(CAST(t.document AS TEXT),'$.damaged_services'),'[]'),
		COALESCE(pact.status='active',0),COALESCE(pact.chest,0)
	FROM frontier_settlements f
	LEFT JOIN founder_rosters p ON p.world_id=f.world_id AND p.ruler_id=f.ruler_id
	LEFT JOIN town_economies t ON t.world_id=f.world_id AND t.ruler_id=f.ruler_id
	LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
	JOIN rulers r ON r.world_id=f.world_id AND r.ruler_id=COALESCE(o.controller,f.ruler_id)
	LEFT JOIN ruler_pacts pact ON pact.world_id=f.world_id AND pact.status='active'
		AND pact.a=MIN(?1,r.ruler_id) AND pact.b=MAX(?1,r.ruler_id)
	WHERE f.world_id=?2 ORDER BY f.ruler_id`, scope.RulerID, scope.WorldID)
	if err != nil {
		return nil, nil, err
	}
	var home *world.Settlement
	defer rows.Close()
	for rows.Next() {
		var id, services, damage string
		var confirmed, ruins, allied, chest bool
		var view world.Settlement
		var ruler world.PublicRuler
		if err := rows.Scan(&id, &view.At.Q, &view.At.R, &ruler.ID, &ruler.Name, &view.ID, &view.Name, &view.Resource,
			&confirmed, &view.Occupied, &ruins, &services, &damage, &allied, &chest); err != nil {
			return nil, nil, err
		}
		if (!known[view.At] && id != seat) || view.Name == "" {
			continue
		}
		view.PrimarySeat = id == seat
		if err := describeTownSettlement(&view, scope.RulerID, ruler, confirmed, ruins, allied, chest, services, damage); err != nil {
			return nil, nil, err
		}
		if view.PrimarySeat && confirmed {
			home = &view
		}
		if known[view.At] {
			current, exists := views[view.At]
			if !exists || view.PrimarySeat || (!current.PrimarySeat && current.Kind == world.SettlementFounding) {
				views[view.At] = view
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	if err := describeOutpostSettlements(ctx, tx, scope, known, views); err != nil {
		return nil, nil, err
	}
	return views, home, nil
}

func describeTownSettlement(view *world.Settlement, visitor string, ruler world.PublicRuler,
	confirmed, ruins, allied, chest bool, services, damage string,
) error {
	if !confirmed {
		view.Kind, view.Relation = world.SettlementFounding, world.SettlementReserved
		return nil
	}
	view.Kind, view.Relation, view.Controller = world.SettlementTown, world.SettlementNeutral, &ruler
	switch {
	case ruler.ID == visitor:
		view.Relation = world.SettlementControlled
	case allied:
		view.Relation = world.SettlementFriendly
	}
	if ruins {
		view.Kind = world.SettlementRuins
		return nil
	}
	var damaged []string
	if err := json.Unmarshal([]byte(services), &view.Services); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(damage), &damaged); err != nil {
		return err
	}
	view.Services = slices.DeleteFunc(view.Services, func(service string) bool { return slices.Contains(damaged, service) })
	if view.Relation != world.SettlementNeutral {
		view.Temple = slices.Contains(view.Services, "temple")
		view.Guild = slices.Contains(view.Services, "guild")
		view.Chest = view.Relation == world.SettlementControlled || chest
	}
	return nil
}

func describeOutpostSettlements(ctx context.Context, tx *sql.Tx, scope world.Scope, known map[travel.Hex]bool, views map[travel.Hex]world.Settlement) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.q,p.r,p.ruler_id,COALESCE(NULLIF(r.display_name,''),'Founding ruler'),
		COALESCE(json_extract(CAST(p.document AS TEXT),'$.name'),''),COALESCE(json_extract(CAST(p.document AS TEXT),'$.resource'),''),
		COALESCE(substr(json_extract(CAST(p.document AS TEXT),'$.matured_at'),1,4)<>'0001',0),
		COALESCE(pact.status='active',0)
	FROM outposts p JOIN rulers r ON r.world_id=p.world_id AND r.ruler_id=p.ruler_id
	LEFT JOIN ruler_pacts pact ON pact.world_id=p.world_id AND pact.status='active'
		AND pact.a=MIN(?1,r.ruler_id) AND pact.b=MAX(?1,r.ruler_id)
	WHERE p.world_id=?2`, scope.RulerID, scope.WorldID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var view world.Settlement
		var ruler world.PublicRuler
		var mature, allied bool
		if err := rows.Scan(&view.ID, &view.At.Q, &view.At.R, &ruler.ID, &ruler.Name, &view.Name, &view.Resource, &mature, &allied); err != nil {
			return err
		}
		if !known[view.At] || views[view.At].Kind != "" || view.Name == "" {
			continue
		}
		view.Kind, view.Relation, view.Controller, view.Developing = world.SettlementOutpost, world.SettlementNeutral, &ruler, !mature
		if mature {
			view.Kind = world.SettlementTown
		}
		switch {
		case scope.RulerID == ruler.ID:
			view.Relation = world.SettlementControlled
		case allied:
			view.Relation = world.SettlementFriendly
		}
		views[view.At] = view
	}
	return rows.Err()
}

func localTownOrigin(ctx context.Context, tx *sql.Tx, scope world.Scope, location world.Location) (string, error) {
	if location.Interior != "" {
		return "", nil
	}
	seat, err := homeOrigin(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return "", err
	}
	var origin string
	err = tx.QueryRowContext(ctx, `SELECT f.ruler_id FROM frontier_settlements f LEFT JOIN founder_rosters p
		ON p.world_id=f.world_id AND p.ruler_id=f.ruler_id
		WHERE f.world_id=? AND f.q=? AND f.r=? AND COALESCE(json_extract(CAST(p.state AS TEXT),'$.confirmed'),0)=1
		ORDER BY f.ruler_id=? DESC,f.ruler_id LIMIT 1`, scope.WorldID, location.Hex.At.Q, location.Hex.At.R, seat).Scan(&origin)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return origin, err
}

func addTravelSettlements(ctx context.Context, tx *sql.Tx, scope world.Scope, region frontier.Region, view world.TravelView) (world.TravelView, error) {
	seat, err := homeOrigin(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.TravelView{}, err
	}
	occupied, err := occupiedSettlements(ctx, tx, scope.WorldID)
	if err != nil {
		return world.TravelView{}, err
	}
	known := map[travel.Hex]bool{view.Location.Hex.At: true}
	for _, neighbor := range view.Neighbors {
		known[neighbor.At] = true
	}
	views, home, err := settlementViews(ctx, tx, scope, known, region, occupied, seat)
	if err != nil {
		return world.TravelView{}, err
	}
	view.Home = home
	if current, ok := views[view.Location.Hex.At]; ok {
		view.Location.Hex.Name = current.Name
		if view.Location.Interior == "" {
			view.Settlement = &current
		}
	}
	for i, neighbor := range view.Neighbors {
		if near, ok := views[neighbor.At]; ok {
			view.Neighbors[i].Name = near.Name
		}
	}
	return view, nil
}
