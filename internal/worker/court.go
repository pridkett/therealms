package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) inspectCourt(ctx context.Context, scope world.Scope) (world.CourtView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.CourtView{}, err
	}
	defer tx.Rollback()
	cal, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.CourtView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.CourtView{}, err
	}
	view, err := s.courtView(ctx, tx, scope, cal.CampaignTime)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *store) courtView(ctx context.Context, tx *sql.Tx, scope world.Scope, at time.Time) (world.CourtView, error) {
	st, err := loadCourt(ctx, tx, founderRuler(scope))
	view := world.CourtView{State: st, AsOf: at, Offers: []court.Site{}}
	if err != nil {
		return view, err
	}
	view.Days, err = courtDays(ctx, tx, scope.WorldID)
	if err != nil {
		return view, err
	}
	view.Holdings, err = courtHoldings(ctx, tx, scope)
	if err != nil {
		return view, err
	}
	if view.Primary == "" && slices.ContainsFunc(view.Holdings, func(site court.Site) bool { return site.ID == scope.RulerID }) {
		view.Primary = scope.RulerID
	}
	if st.Exile.Active() && !at.Before(st.Exile.ReadyAt) && !hasCourtTown(view.Holdings) {
		view.Offers, err = s.recoverySites(ctx, tx, scope)
	}
	return view, err
}

func (s *store) recoverySites(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]court.Site, error) {
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return nil, err
	}
	offers, err := foundingOffers(ctx, tx, scope.WorldID, region)
	if err != nil {
		return nil, err
	}
	out := []court.Site{}
	for _, offer := range offers {
		out = append(out, court.Site{ID: offer.ID, At: offer.At, Name: offer.Name, Kind: "frontier", Resource: offer.Resource})
	}
	st, err := readSite(ctx, tx, scope.WorldID)
	if err != nil {
		return nil, err
	}
	var occupied bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM frontier_settlements WHERE world_id=? AND q=? AND r=?)`,
		scope.WorldID, travel.PumpHouse.Q, travel.PumpHouse.R).Scan(&occupied)
	if err != nil {
		return nil, err
	}
	if st.freight && !occupied {
		out = append(out, court.Site{ID: "cleared-westgate-court", At: travel.PumpHouse, Name: "Westgate Wheel Court", Kind: "cleared interior", Resource: "timber"})
	}
	return out, nil
}

func (s *store) orderCourt(ctx context.Context, in world.CourtOrder) (world.CourtReceipt, error) {
	payload := struct {
		world.CourtOrder
		Family string `json:"family"`
	}{in, "court"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.CourtReceipt, error) {
		cal, err := s.loadCalendar(ctx, tx)
		if err != nil {
			return world.CourtReceipt{}, err
		}
		key := founderRuler(scope)
		state, err := loadCourt(ctx, tx, key)
		if err != nil {
			return world.CourtReceipt{}, err
		}
		at := cal.CampaignTime
		switch in.Order.Action {
		case "station", "field":
			err = transferCourtHero(ctx, tx, scope, &state, in.Order)
		case "found":
			err = s.foundRecoveryCourt(ctx, tx, scope, &state, in.Order.Site, at)
		default:
			err = errInput
		}
		if err != nil {
			return world.CourtReceipt{}, err
		}
		if err := saveCourt(ctx, tx, key, state); err != nil {
			return world.CourtReceipt{}, err
		}
		if in.Order.Action == "found" {
			if err := releaseCourtTradeCredits(ctx, tx, scope); err != nil {
				return world.CourtReceipt{}, err
			}
			if err := wakeOutpostSupplies(ctx, tx, scope.WorldID, scope.RulerID, at); err != nil {
				return world.CourtReceipt{}, err
			}
		}
		view, err := s.courtView(ctx, tx, scope, at)
		return world.CourtReceipt{CommandID: in.CommandID, View: view}, err
	})
}

func transferCourtHero(ctx context.Context, tx *sql.Tx, scope world.Scope, state *court.State, cmd world.CourtCommand) error {
	if err := ensureCourtRosterFree(ctx, tx, scope); err != nil {
		return err
	}
	place, err := courtSiteByID(ctx, tx, scope, cmd.Site)
	if err != nil {
		return err
	}
	loc, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return err
	}
	if loc.Interior != "" || loc.Hex.At != place.At {
		return court.ErrReserve
	}
	key := founderRuler(scope)
	company, err := founder.Load(ctx, tx, key)
	if err != nil {
		return err
	}
	if !company.Confirmed {
		return court.ErrReserve
	}
	switch cmd.Action {
	case "station":
		i := slices.IndexFunc(company.Heroes, func(hero founder.Hero) bool { return hero.ID == cmd.Hero })
		if i < 0 || len(company.Heroes) < 2 || len(state.Reserve) >= 12 {
			return court.ErrReserve
		}
		hero := company.Heroes[i]
		var fighting bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM army_battles b,
			json_each(CAST(b.document AS TEXT),'$.scene.pieces') AS p
			WHERE b.world_id=? AND (b.attacker=? OR b.defender=?) AND json_extract(CAST(b.document AS TEXT),'$.scene.winner') IS NULL
			AND json_extract(p.value,'$.ruler_id')=? AND json_extract(p.value,'$.saved_id')=? AND json_type(p.value,'$.hero') IS NOT NULL)`,
			scope.WorldID, scope.RulerID, scope.RulerID, scope.RulerID, hero.ID).Scan(&fighting)
		if err != nil {
			return err
		}
		if fighting {
			return errRosterLocked
		}
		if hero.Condition() == founder.Gone {
			return court.ErrReserve
		}
		hero.Location = place.ID
		state.Reserve = append(state.Reserve, court.Reserve{Hero: hero, Status: court.Stationed, Site: place.ID, SiteName: place.Name, At: place.At})
		company.Heroes = slices.Delete(company.Heroes, i, i+1)
	case "field":
		i := slices.IndexFunc(state.Reserve, func(reserve court.Reserve) bool {
			return reserve.Hero.ID == cmd.Hero && reserve.Status == court.Stationed && reserve.Site == place.ID
		})
		if i < 0 || len(company.Heroes) >= founder.MaxHeroes {
			return court.ErrReserve
		}
		company.Heroes = append(company.Heroes, state.Reserve[i].Hero)
		state.Reserve = slices.Delete(state.Reserve, i, i+1)
	}
	_, err = founder.Save(ctx, tx, key, company)
	return err
}

func (s *store) foundRecoveryCourt(ctx context.Context, tx *sql.Tx, scope world.Scope, state *court.State, site string, at time.Time) error {
	if !state.Exile.Active() || at.Before(state.Exile.ReadyAt) {
		return court.ErrGrant
	}
	holdings, err := courtHoldings(ctx, tx, scope)
	if err != nil {
		return err
	}
	if hasCourtTown(holdings) {
		return court.ErrGrant
	}
	offers, err := s.recoverySites(ctx, tx, scope)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(offers, func(candidate court.Site) bool { return candidate.ID == site })
	if i < 0 {
		return court.ErrGrant
	}
	from, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return err
	}
	if from.Interior != "" {
		return errTravelInterior
	}
	place := offers[i]
	place.ID = "seat:" + rand.Text()
	if err := installCourtSeat(ctx, tx, scope, place, at); err != nil {
		return err
	}
	state.Primary, state.Exile.GrantedSite, state.Exile.ClosedAt = place.ID, place.ID, at
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return err
	}
	returnReserves(region, state, place, at)
	if _, err := saveLocation(ctx, tx, scope, from, place.At, ""); err != nil {
		return err
	}
	return s.tradeNotice(ctx, tx, scope.RulerID, fmt.Sprintf("exile:%d:granted", state.Exile.Begun.UnixNano()), "The court has a new seat",
		place.Name+" is founded. Displaced reserves return in separate journeys.", at)
}

func installCourtSeat(ctx context.Context, tx *sql.Tx, scope world.Scope, place court.Site, at time.Time) error {
	// A seat has a durable physical key independent of its ruler's login.
	// It uses the existing town tables and has no controller account.
	if _, err := tx.ExecContext(ctx, `INSERT INTO rulers(world_id,ruler_id,owner_id) VALUES(?,?,?)`, scope.WorldID, place.ID, "reserved-seat"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO frontier_settlements(world_id,ruler_id,q,r) VALUES(?,?,?,?)`, scope.WorldID, place.ID, place.At.Q, place.At.R); err != nil {
		return err
	}
	if err := recordOccupation(ctx, tx, scope.WorldID, place.ID, scope.RulerID, scope.RulerID, "resettlement", place.At, at); err != nil {
		return err
	}
	settlement := founder.Town{TownOffer: founder.TownOffer{ID: place.ID, Name: place.Name, Output: place.Resource}, Services: []string{"temple", "guild", "market"}}
	key := founder.Key{WorldID: scope.WorldID, RulerID: place.ID}
	if _, err := founder.Save(ctx, tx, key, founder.State{Confirmed: true, Town: &settlement}); err != nil {
		return err
	}
	stores := town.New(settlement, at)
	stores.Households, stores.Citizens = 6, 6
	stores.Stores = town.Goods{Grain: 8, Timber: 4, Stone: 2, Gold: 30}
	if err := saveTown(ctx, tx, key, stores); err != nil {
		return err
	}
	return recordExploration(ctx, tx, scope, place.At)
}

func (s *store) courtRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/court", westgateHandler(s.inspectCourt))
	mux.HandleFunc("POST /v1/court/order", westgateHandler(s.orderCourt))
	mux.HandleFunc("POST /v1/admin/court", westgateHandler(s.setCourtDelay))
}

func (s *store) registerCourtTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_court", "Read the reserve station or journey for each adventurer, current holdings and resettlement availability.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.CourtView, error) {
			out, err := s.inspectCourt(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "court_order", "Station a field hero, field a reserve, or found one of your eligible new court sites.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID    string             `json:"command_id"`
			Order world.CourtCommand `json:"order"`
		}) (world.CourtReceipt, error) {
			out, err := s.orderCourt(ctx, world.CourtOrder{Scope: mcpScope(c, in.Session), CommandID: in.ID, Order: in.Order})
			return out, mcpGameError(err)
		})
}

func ensureCourtRosterFree(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	state, err := loadCourt(ctx, tx, founderRuler(scope))
	if err != nil {
		return err
	}
	if state.Exile.Active() {
		return court.ErrExile
	}
	return ensureDuelRosterFree(ctx, tx, scope)
}

func (s *store) runCourtOperations(ctx context.Context, tx *sql.Tx, until time.Time) error {
	for {
		var ruler string
		var stamp int64
		const next = `SELECT ruler_id,due_ns FROM ruler_courts WHERE world_id=? AND due_ns<=?
			ORDER BY due_ns,ruler_id LIMIT 1`
		err := tx.QueryRowContext(ctx, next, s.worldID, until.UnixNano()).Scan(&ruler, &stamp)
		if errors.Is(err, sql.ErrNoRows) {
			if err := s.runDistrictOperations(ctx, tx, until); err != nil {
				return err
			}
			err = tx.QueryRowContext(ctx, next, s.worldID, until.UnixNano()).Scan(&ruler, &stamp)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
		}
		if err != nil {
			return err
		}
		at := time.Unix(0, stamp).UTC()
		if err := s.runDistrictOperations(ctx, tx, at); err != nil {
			return err
		}
		if err := s.advanceCourt(ctx, tx, ruler, at); err != nil {
			return err
		}
	}
}

func (s *store) advanceCourt(ctx context.Context, tx *sql.Tx, ruler string, at time.Time) error {
	scope := world.Scope{WorldID: s.worldID, RulerID: ruler}
	key := founderRuler(scope)
	c, err := loadCourt(ctx, tx, key)
	if err != nil {
		return err
	}
	if c.Exile.Active() && !c.Exile.Notified && !c.Exile.ReadyAt.After(at) {
		c.Exile.Notified = true
		if err := s.tradeNotice(ctx, tx, ruler, fmt.Sprintf("exile:%d:ready", c.Exile.Begun.UnixNano()), "Resettlement is available",
			"Open Court and reserves to choose a viable seat. The offer stays available while your ruler holds no town.", at); err != nil {
			return err
		}
	}
	holdings, err := courtHoldings(ctx, tx, scope)
	if err != nil {
		return err
	}
	for i := range c.Reserve {
		reserve := &c.Reserve[i]
		if reserve.GoingTo == nil || reserve.ETA.IsZero() || reserve.ETA.After(at) {
			continue
		}
		site := *reserve.GoingTo
		reserve.At, reserve.Site, reserve.ETA, reserve.GoingTo = site.At, site.ID, time.Time{}, nil
		reserve.Departed, reserve.SiteName = time.Time{}, site.Name
		if slices.ContainsFunc(holdings, func(candidate court.Site) bool { return candidate.ID == site.ID }) {
			reserve.Status = court.Stationed
		} else {
			reserve.Status = court.Displaced
		}
		reserve.Hero.Location = site.ID
	}
	return saveCourt(ctx, tx, key, c)
}
