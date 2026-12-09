package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func loadCivicView(ctx context.Context, tx *sql.Tx, scope world.Scope, at time.Time) (world.CivicView, error) {
	view := world.CivicView{At: at, Towns: []world.TownCondition{}, Refugees: []civic.Refugees{}}
	rows, err := tx.QueryContext(ctx, `SELECT c.document FROM civic_occupations c JOIN occupied_towns o ON o.world_id=c.world_id AND o.origin=c.origin
		WHERE c.world_id=? AND (o.controller=? OR o.former=? OR EXISTS(
		 SELECT 1 FROM frontier_known k WHERE k.world_id=o.world_id AND k.ruler_id=? AND k.q=o.q AND k.r=o.r))
		ORDER BY c.origin`, scope.WorldID, scope.RulerID, scope.RulerID, scope.RulerID)
	if err != nil {
		return view, err
	}
	for rows.Next() {
		var data []byte
		var st world.TownCondition
		if err := rows.Scan(&data); err != nil {
			rows.Close()
			return view, err
		}
		if err := json.Unmarshal(data, &st.Occupation); err != nil {
			rows.Close()
			return view, err
		}
		view.Towns = append(view.Towns, st)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return view, err
	}
	for i := range view.Towns {
		item := &view.Towns[i]
		state, err := loadTown(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: item.Origin})
		if err != nil {
			return view, err
		}
		item.Households, item.Citizens = state.Households, state.Citizens
	}
	rows, err = tx.QueryContext(ctx, `SELECT f.document FROM civic_refugees f
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=json_extract(CAST(f.document AS TEXT),'$.destination_town_origin')
		WHERE f.world_id=? AND (json_extract(CAST(f.document AS TEXT),'$.former_controller_id')=? OR
			COALESCE(o.controller,json_extract(CAST(f.document AS TEXT),'$.destination_town_origin'))=? OR
			(json_extract(CAST(f.document AS TEXT),'$.status')='local_rebels' AND EXISTS(
			 SELECT 1 FROM occupied_towns z WHERE z.world_id=f.world_id AND z.origin=json_extract(CAST(f.document AS TEXT),'$.origin_settlement') AND z.controller=?)))
		ORDER BY f.id`, scope.WorldID, scope.RulerID, scope.RulerID, scope.RulerID)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		var r civic.Refugees
		if err := rows.Scan(&data); err != nil {
			return view, err
		}
		if err := json.Unmarshal(data, &r); err != nil {
			return view, err
		}
		view.Refugees = append(view.Refugees, r)
	}
	return view, rows.Err()
}

func (s *store) inspectCivic(ctx context.Context, scope world.Scope) (world.CivicView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.CivicView{}, err
	}
	defer tx.Rollback()
	cal, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.CivicView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.CivicView{}, err
	}
	view, err := loadCivicView(ctx, tx, scope, cal.CampaignTime)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *store) orderCivic(ctx context.Context, in world.CivicOrder) (world.CivicReceipt, error) {
	payload := struct {
		world.CivicOrder
		Family string `json:"family"`
	}{in, "civic"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.CivicReceipt, error) {
		cal, err := s.loadCalendar(ctx, tx)
		if err != nil {
			return world.CivicReceipt{}, err
		}
		at := cal.CampaignTime
		cmd := in.Order
		switch cmd.Action {
		case "admit", "refuse", "parley_rebels":
			err = s.decideHouseholds(ctx, tx, scope, cmd, at)
		case "intervene":
			err = s.interveneOccupation(ctx, tx, scope, cmd, at)
		default:
			err = s.orderDemolition(ctx, tx, scope, cmd, at)
		}
		if err != nil {
			return world.CivicReceipt{}, err
		}
		view, err := loadCivicView(ctx, tx, scope, at)
		return world.CivicReceipt{CommandID: in.CommandID, View: view}, err
	})
}

func (s *store) orderDemolition(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.CivicCommand, at time.Time) error {
	land, err := loadOccupation(ctx, tx, scope.WorldID, cmd.Origin)
	if err != nil {
		return err
	}
	if land.Origin == "" || land.Controller != scope.RulerID {
		return civic.ErrControl
	}
	switch cmd.Action {
	case "raze", "continue":
		if err := land.Continue(at); err != nil {
			return err
		}
		if err := s.tradeNotice(ctx, tx, land.Previous, fmt.Sprintf("raze:%s:%d", land.Origin, at.UnixNano()),
			"A captured town is burning", land.Name+" is under demolition. The first remaining loss is due "+land.NextLoss.Format(time.RFC3339)+".", at); err != nil {
			return err
		}
	case "keep":
		if err := land.Keep(at); err != nil {
			return err
		}
	case "repair":
		key := founder.Key{WorldID: scope.WorldID, RulerID: land.Origin}
		state, err := loadTown(ctx, tx, key)
		if err != nil {
			return err
		}
		if !state.WorkshopsDamaged || land.Phase == civic.Burning || land.Phase == civic.Ruins ||
			slices.ContainsFunc(state.Queue, func(j town.FundedProject) bool { return j.Project.ID == "repair-damage" }) {
			return civic.ErrDemolition
		}
		if err := state.FundWork(town.Project{ID: "repair-damage", Name: "Repair damaged buildings", Cost: town.Goods{Timber: 6, Stone: 4, Gold: 20}, WorkDays: 1}, at); err != nil {
			return err
		}
		return saveTown(ctx, tx, key, state)
	default:
		return errInput
	}
	return saveOccupation(ctx, tx, scope.WorldID, land)
}

func (s *store) civicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/civic", westgateHandler(s.inspectCivic))
	mux.HandleFunc("POST /v1/civic/order", westgateHandler(s.orderCivic))
}

func (s *store) registerCivicTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_civic", "See known town damage, rebuild deadlines, residents and displaced communities available to your ruler.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.CivicView, error) {
			out, err := s.inspectCivic(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "civic_order", "Raze, keep, continue, repair, intervene, admit, refuse, or parley_rebels.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID    string             `json:"command_id"`
			Order world.CivicCommand `json:"order"`
		}) (world.CivicReceipt, error) {
			out, err := s.orderCivic(ctx, world.CivicOrder{Scope: mcpScope(c, in.Session), CommandID: in.ID, Order: in.Order})
			return out, mcpGameError(err)
		})
}
