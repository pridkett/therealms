package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) observeCourtCapture(ctx context.Context, tx *sql.Tx, claim siege.State, at time.Time) error {
	former := world.Scope{WorldID: s.worldID, RulerID: claim.Defender}
	keeper := world.Scope{WorldID: s.worldID, RulerID: claim.Attacker}
	lost := court.Site{ID: claim.TownOrigin, Name: claim.Town, At: claim.TownAt, Kind: "town"}
	if err := s.evacuateCourt(ctx, tx, former, lost, at); err != nil {
		return err
	}
	return s.restoreCourtAt(ctx, tx, keeper, lost, at)
}

func (s *store) evacuateCourt(ctx context.Context, tx *sql.Tx, former world.Scope, lost court.Site, at time.Time) error {
	key := founderRuler(former)
	state, err := loadCourt(ctx, tx, key)
	if err != nil {
		return err
	}
	holdings, err := courtHoldings(ctx, tx, former)
	if err != nil {
		return err
	}
	region, err := loadRegion(ctx, tx, former.WorldID)
	if err != nil {
		return err
	}
	safe, ok := closestCourtSite(region, lost.At, holdings)
	if !ok {
		safe, err = alliedShelter(ctx, tx, former, region, lost)
		if err != nil {
			return err
		}
	}
	for i := range state.Reserve {
		r := &state.Reserve[i]
		goingThere := r.GoingTo != nil && r.GoingTo.ID == lost.ID
		if (r.Site != lost.ID || r.Status != court.Stationed) && !goingThere {
			continue
		}
		r.At = reservePosition(region, *r, at)
		destination, reachable := closestCourtSite(region, r.At, holdings)
		if !reachable {
			destination = safe
		}
		beginReserveJourney(region, r, destination, court.Evacuating, at)
	}
	primary, err := homeOrigin(ctx, tx, s.worldID, former.RulerID)
	if err != nil {
		return err
	}
	towns := slices.DeleteFunc(slices.Clone(holdings), func(site court.Site) bool { return site.Kind != "town" })
	moveSeat := primary == lost.ID && len(towns) > 0
	if moveSeat {
		next, reachable := closestCourtSite(region, lost.At, towns)
		if !reachable {
			next = towns[0]
		}
		state.Primary = next.ID
	}
	if !hasCourtTown(holdings) && !state.Exile.Active() {
		days, err := courtDays(ctx, tx, s.worldID)
		if err != nil {
			return err
		}
		y, m, d := at.In(s.clock.zone).Date()
		base := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		if at.Before(s.clock.atReset(base)) {
			base = base.AddDate(0, 0, -1)
		}
		state.Exile = court.Exile{Begun: at, ReadyAt: s.clock.atReset(base.AddDate(0, 0, days)), TownLost: lost}
		if err := s.tradeNotice(ctx, tx, former.RulerID, fmt.Sprintf("exile:%d:begun", at.UnixNano()), "The court is in exile",
			"Your field company stays together. Resettlement opens "+state.Exile.ReadyAt.In(s.clock.zone).Format("Jan 2 15:04 MST")+
				" if you still hold no town.", at); err != nil {
			return err
		}
	}
	if err := saveCourt(ctx, tx, key, state); err != nil || !moveSeat {
		return err
	}
	if err := releaseCourtTradeCredits(ctx, tx, former); err != nil {
		return err
	}
	return wakeOutpostSupplies(ctx, tx, former.WorldID, former.RulerID, at)
}

func closestCourtSite(region frontier.Region, from travel.Hex, sites []court.Site) (court.Site, bool) {
	distance := region.Distances(from, 24)
	var chosen court.Site
	best := 25
	for _, site := range sites {
		d, found := distance[site.At]
		if found && (d < best || d == best && site.ID < chosen.ID) {
			best, chosen = d, site
		}
	}
	return chosen, chosen.ID != ""
}

func alliedShelter(ctx context.Context, tx *sql.Tx, former world.Scope, region frontier.Region, lost court.Site) (court.Site, error) {
	rows, err := tx.QueryContext(ctx, `SELECT f.ruler_id,f.q,f.r,json_extract(CAST(t.document AS TEXT),'$.name')
		FROM frontier_settlements f JOIN town_economies t ON f.world_id=t.world_id AND f.ruler_id=t.ruler_id
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
		WHERE f.world_id=? AND f.ruler_id<>? AND COALESCE(json_extract(CAST(t.document AS TEXT),'$.ruins'),0)=0 AND EXISTS(
			SELECT 1 FROM ruler_pacts p WHERE p.world_id=f.world_id AND p.status='active' AND
			((p.a=? AND p.b=COALESCE(o.controller,f.ruler_id)) OR (p.b=? AND p.a=COALESCE(o.controller,f.ruler_id))))`,
		former.WorldID, lost.ID, former.RulerID, former.RulerID)
	if err != nil {
		return court.Site{}, err
	}
	defer rows.Close()
	var shelters []court.Site
	for rows.Next() {
		var place court.Site
		if err := rows.Scan(&place.ID, &place.At.Q, &place.At.R, &place.Name); err != nil {
			return court.Site{}, err
		}
		place.Kind = "allied shelter"
		shelters = append(shelters, place)
	}
	if err := rows.Err(); err != nil {
		return court.Site{}, err
	}
	if chosen, ok := closestCourtSite(region, lost.At, shelters); ok {
		return chosen, nil
	}
	for _, near := range frontier.Neighborhood(lost.At) {
		if region.At(near).Passable {
			return court.Site{ID: fmt.Sprintf("evacuation:%d:%d", near.Q, near.R), Name: "Temporary court camp", At: near, Kind: "camp"}, nil
		}
	}
	return court.Site{ID: "evacuation:" + lost.ID, Name: "Temporary court camp", At: lost.At, Kind: "camp"}, nil
}

func (s *store) restoreCourtAt(ctx context.Context, tx *sql.Tx, scope world.Scope, place court.Site, at time.Time) error {
	key := founderRuler(scope)
	c, err := loadCourt(ctx, tx, key)
	if err != nil || !c.Exile.Active() {
		return err
	}
	c.Exile.ClosedAt = at
	c.Primary = place.ID
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	returnReserves(region, &c, place, at)
	if err := saveCourt(ctx, tx, key, c); err != nil {
		return err
	}
	if err := releaseCourtTradeCredits(ctx, tx, scope); err != nil {
		return err
	}
	return wakeOutpostSupplies(ctx, tx, scope.WorldID, scope.RulerID, at)
}

func returnReserves(region frontier.Region, c *court.State, place court.Site, at time.Time) {
	ordinal := 0
	for i := range c.Reserve {
		r := &c.Reserve[i]
		if r.Status == court.Stationed {
			continue
		}
		r.At = reservePosition(region, *r, at)
		beginReserveJourney(region, r, place, court.Returning, at.Add(time.Duration(ordinal)*6*time.Hour))
		ordinal++
	}
}

func beginReserveJourney(region frontier.Region, reserve *court.Reserve, destination court.Site, status court.Status, depart time.Time) {
	length := len(caravanPath(region, reserve.At, destination.At)) - 1
	hours := 48
	if length >= 0 {
		hours = min(48, max(24, length*8))
	}
	if reserve.At == destination.At {
		hours = 1
	}
	reserve.Status, reserve.GoingTo, reserve.Departed = status, &destination, depart
	reserve.ETA = depart.Add(time.Duration(hours) * time.Hour)
}

func reservePosition(region frontier.Region, reserve court.Reserve, at time.Time) travel.Hex {
	if reserve.GoingTo == nil || !at.After(reserve.Departed) || !reserve.ETA.After(reserve.Departed) {
		return reserve.At
	}
	if !at.Before(reserve.ETA) {
		return reserve.GoingTo.At
	}
	path := caravanPath(region, reserve.At, reserve.GoingTo.At)
	if len(path) == 0 {
		return reserve.At
	}
	steps := int(at.Sub(reserve.Departed) * time.Duration(len(path)-1) / reserve.ETA.Sub(reserve.Departed))
	return path[steps]
}
