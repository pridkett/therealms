package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func (s *store) inspectSieges(ctx context.Context, scope world.Scope) (world.SiegeView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.SiegeView{}, err
	}
	defer tx.Rollback()
	cal, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.SiegeView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.SiegeView{}, err
	}
	view := world.SiegeView{Sieges: []world.SiegeProjection{}, Targets: []world.SiegeTarget{}, Conquests: []world.OccupiedTown{}}
	view.DefaultDays, err = siegeDays(ctx, tx, scope.WorldID)
	if err != nil {
		return view, err
	}
	entries, err := listSieges(ctx, tx, scope.WorldID, scope.RulerID)
	if err != nil {
		return view, err
	}
	for _, st := range entries {
		row, err := siegeProjection(ctx, tx, scope.WorldID, st, cal.CampaignTime)
		if err != nil {
			return view, err
		}
		if !row.EarliestAssault.IsZero() {
			row.EarliestAssault = row.EarliestAssault.In(s.clock.zone)
		}
		view.Sieges = append(view.Sieges, row)
	}
	view.Targets, err = knownSiegeTargets(ctx, tx, scope)
	if err != nil {
		return view, err
	}
	view.Conquests, err = occupiedTownViews(ctx, tx, scope)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *store) orderSiege(ctx context.Context, in world.SiegeOrder) (world.SiegeReceipt, error) {
	payload := struct {
		world.SiegeOrder
		Family string `json:"family"`
	}{in, "siege"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.SiegeReceipt, error) {
		cal, err := s.loadCalendar(ctx, tx)
		if err != nil {
			return world.SiegeReceipt{}, err
		}
		var state siege.State
		if in.Order.Directive == "declare" {
			state, err = s.declareSiege(ctx, tx, scope, in.Order, cal.CampaignTime)
		} else {
			state, err = loadSiege(ctx, tx, scope.WorldID, in.Order.ID)
			if err == nil && state.Attacker != scope.RulerID {
				err = siege.ErrEnded
			}
			if err == nil {
				switch in.Order.Directive {
				case "storm":
					err = s.stormTown(ctx, tx, scope, &state, in.Order.Heroes, cal.CampaignTime)
				case "lift":
					err = s.liftSiege(ctx, tx, scope, &state, cal.CampaignTime)
				default:
					err = errInput
				}
			}
		}
		if err != nil {
			return world.SiegeReceipt{}, err
		}
		out, err := siegeProjection(ctx, tx, scope.WorldID, state, cal.CampaignTime)
		if !out.EarliestAssault.IsZero() {
			out.EarliestAssault = out.EarliestAssault.In(s.clock.zone)
		}
		return world.SiegeReceipt{CommandID: in.CommandID, Siege: out}, err
	})
}

func (s *store) declareSiege(ctx context.Context, tx *sql.Tx, scope world.Scope, order world.SiegeCommand, at time.Time) (siege.State, error) {
	targets, err := knownSiegeTargets(ctx, tx, scope)
	if err != nil {
		return siege.State{}, err
	}
	var selected world.SiegeTarget
	for _, target := range targets {
		if target.Ruler.ID == order.Target && target.Army == order.Army && (order.Origin == "" || order.Origin == target.Origin) {
			selected = target
			break
		}
	}
	if selected.Ruler.ID == "" {
		return siege.State{}, siege.ErrSite
	}
	key := founderRuler(scope)
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return siege.State{}, err
	}
	g := army.Groups[order.Army]
	if !battleGroupAvailable(g) || g.Task == formation.Besiege {
		return siege.State{}, siege.ErrSite
	}
	days, err := siegeDays(ctx, tx, scope.WorldID)
	if err != nil {
		return siege.State{}, err
	}
	st := siege.State{ID: "siege:" + rand.Text(), Attacker: scope.RulerID, Defender: order.Target, Town: selected.Name,
		TownOrigin: selected.Origin, TownAt: selected.At, Camp: g.At, Army: g.ID, Begun: at, Phase: siege.Dry, Required: time.Duration(days) * town.Day, Checkpoint: at}
	g.Pause(at)
	g.Task = formation.Besiege
	if err := detachEscort(ctx, tx, scope, g.ID); err != nil {
		return siege.State{}, err
	}
	updateUnitRest(&army, g, at)
	st.FundDay(at, len(g.Units), &g.Grain)
	army.Groups[g.ID] = g
	army.Revision++
	if err := saveArmy(ctx, tx, key, army); err != nil {
		return st, err
	}
	if err := saveSiege(ctx, tx, scope.WorldID, st); err != nil {
		return st, err
	}
	if err := s.siegeNotice(ctx, tx, st, "declared", "Your town is besieged", at); err != nil {
		return st, err
	}
	return st, nil
}

func (s *store) liftSiege(ctx context.Context, tx *sql.Tx, scope world.Scope, st *siege.State, at time.Time) error {
	if !st.Active() || st.Phase == siege.Storming || st.Phase == siege.Relief {
		return siege.ErrEnded
	}
	st.Pause(at, siege.Lifted)
	key := founderRuler(scope)
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	if g, exists := army.Groups[st.Army]; exists {
		g.Pause(at)
		army.Groups[g.ID] = g
		updateUnitRest(&army, g, at)
		army.Revision++
		if err := saveArmy(ctx, tx, key, army); err != nil {
			return err
		}
	}
	if err := saveSiege(ctx, tx, scope.WorldID, *st); err != nil {
		return err
	}
	return s.siegeNotice(ctx, tx, *st, "lifted", "The siege was lifted", at)
}

func (s *store) advanceSiege(ctx context.Context, tx *sql.Tx, id string, at time.Time) error {
	st, err := loadSiege(ctx, tx, s.worldID, id)
	if err != nil {
		return err
	}
	key := founder.Key{WorldID: s.worldID, RulerID: st.Attacker}
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	g, exists := army.Groups[st.Army]
	st.Advance(at)
	if !exists || g.At != st.Camp || g.Task != formation.Besiege {
		st.Pause(at, siege.Lifted)
	} else {
		st.FundDay(at, len(g.Units), &g.Grain)
		army.Groups[g.ID] = g
		army.Revision++
		if err := saveArmy(ctx, tx, key, army); err != nil {
			return err
		}
	}
	if err := saveSiege(ctx, tx, s.worldID, st); err != nil {
		return err
	}
	switch st.Phase {
	case siege.Dry:
		return s.siegeNotice(ctx, tx, st, "dry-"+fmt.Sprint(at.UnixNano()), "Siege supplies interrupted", at)
	case siege.Ready:
		return s.siegeNotice(ctx, tx, st, "ready", "The assault can begin", at)
	case siege.Lifted:
		return s.siegeNotice(ctx, tx, st, "expelled", "The besieging army is gone", at)
	}
	return nil
}

func (s *store) siegeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/sieges", westgateHandler(s.inspectSieges))
	mux.HandleFunc("POST /v1/sieges/order", westgateHandler(s.orderSiege))
	mux.HandleFunc("POST /v1/admin/siege", westgateHandler(s.setSiegeDays))
}

func (s *store) registerSiegeTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_sieges", "Read adjacent known targets, supplied siege time, final assaults, and occupied towns.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.SiegeView, error) {
			out, err := s.inspectSieges(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "siege_order", "Declare a siege, lift it, or storm once the requirement is met. Deliver grain through route_order supply_siege.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID    string             `json:"command_id"`
			Order world.SiegeCommand `json:"order"`
		}) (world.SiegeReceipt, error) {
			out, err := s.orderSiege(ctx, world.SiegeOrder{Scope: mcpScope(c, in.Session), CommandID: in.ID, Order: in.Order})
			return out, mcpGameError(err)
		})
}
