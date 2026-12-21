package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

const townMigration = `
	CREATE TABLE town_economies (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		next_ns INTEGER NOT NULL,
		document BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX town_production_due ON town_economies(world_id, next_ns, ruler_id);`

func loadTown(ctx context.Context, tx *sql.Tx, key founder.Key) (town.State, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT document FROM town_economies WHERE world_id = ? AND ruler_id = ?`,
		key.WorldID, key.RulerID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return town.State{}, town.ErrUnfounded
	}
	var state town.State
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func saveTown(ctx context.Context, tx *sql.Tx, key founder.Key, state town.State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	next := int64(math.MaxInt64)
	if due := state.Next(); !due.IsZero() {
		next = due.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO town_economies(world_id, ruler_id, next_ns, document)
		VALUES (?, ?, ?, ?) ON CONFLICT (world_id, ruler_id) DO UPDATE
		SET next_ns = excluded.next_ns, document = excluded.document`,
		key.WorldID, key.RulerID, next, data)
	return err
}

func (s *store) initializeTownEconomies(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT roster.ruler_id, roster.state FROM founder_rosters roster
		WHERE roster.world_id = ? AND NOT EXISTS (
			SELECT 1 FROM town_economies town WHERE town.world_id = roster.world_id AND town.ruler_id = roster.ruler_id)`, s.worldID)
	if err != nil {
		return err
	}
	ready := make(map[string]founder.Town)
	for rows.Next() {
		var ruler string
		var data []byte
		var company founder.State
		if err := rows.Scan(&ruler, &data); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(data, &company); err != nil {
			rows.Close()
			return err
		}
		if company.Confirmed && company.Town != nil {
			ready[ruler] = *company.Town
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for ruler, settlement := range ready {
		newState := town.New(settlement, calendar.CampaignTime)
		if err := saveTown(ctx, tx, founder.Key{WorldID: s.worldID, RulerID: ruler}, newState); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func townView(ctx context.Context, tx *sql.Tx, key founder.Key, state town.State, now time.Time) (world.TownView, error) {
	company, err := founder.Load(ctx, tx, key)
	return world.TownView{CampaignTime: now, State: state, Estimates: state.Estimates(), Purse: company.Purse, Projects: town.Catalog()}, err
}

func (s *store) inspectTown(ctx context.Context, scope world.Scope) (world.TownView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.TownView{}, err
	}
	defer tx.Rollback()
	cal, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.TownView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.TownView{}, err
	}
	key, err := courtTownKey(ctx, tx, scope)
	if err != nil {
		return world.TownView{}, err
	}
	controller, err := settlementController(ctx, tx, key.WorldID, key.RulerID)
	if err != nil {
		return world.TownView{}, err
	}
	if controller != scope.RulerID {
		return world.TownView{}, errTownOccupied
	}
	state, err := loadTown(ctx, tx, key)
	if err != nil {
		return world.TownView{}, err
	}
	view, err := townView(ctx, tx, founderRuler(scope), state, cal.CampaignTime)
	if err != nil {
		return world.TownView{}, err
	}
	return view, tx.Commit()
}

func (s *store) orderTown(ctx context.Context, in world.TownOrder) (world.TownReceipt, error) {
	payload := struct {
		world.TownOrder
		Family string `json:"family"`
	}{in, "town"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.TownReceipt, error) {
			key, err := courtTownKey(ctx, tx, scope)
			if err != nil {
				return world.TownReceipt{}, err
			}
			controller, err := settlementController(ctx, tx, key.WorldID, key.RulerID)
			if err != nil {
				return world.TownReceipt{}, err
			}
			if controller != scope.RulerID {
				return world.TownReceipt{}, errTownOccupied
			}
			state, err := loadTown(ctx, tx, key)
			if err != nil {
				return world.TownReceipt{}, err
			}
			if in.Revision != state.Revision {
				return world.TownReceipt{}, town.ErrRevision
			}
			cal, err := s.loadCalendar(ctx, tx)
			if err != nil {
				return world.TownReceipt{}, err
			}
			switch in.Directive {
			case "fund":
				if err := state.Fund(in.Project, cal.CampaignTime); err != nil {
					return world.TownReceipt{}, err
				}
			case "prioritize":
				if err := state.Prioritize(in.Project); err != nil {
					return world.TownReceipt{}, err
				}
			case "reserves":
				if err := state.Reserve(in.Reserves); err != nil {
					return world.TownReceipt{}, err
				}
			case "standing_order":
				if err := state.StandingOrder(in.Project); err != nil {
					return world.TownReceipt{}, err
				}
			default:
				return world.TownReceipt{}, errInput
			}
			if err := saveTown(ctx, tx, key, state); err != nil {
				return world.TownReceipt{}, err
			}
			view, err := townView(ctx, tx, founderRuler(scope), state, cal.CampaignTime)
			return world.TownReceipt{CommandID: in.CommandID, View: view}, err
		})
}

func (s *store) runTownProduction(ctx context.Context, tx *sql.Tx, until time.Time) error {
	for {
		key := founder.Key{WorldID: s.worldID}
		err := tx.QueryRowContext(ctx, `SELECT ruler_id FROM town_economies WHERE world_id = ? AND next_ns <= ?
			ORDER BY next_ns, ruler_id LIMIT 1`, s.worldID, until.UnixNano()).Scan(&key.RulerID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		state, err := loadTown(ctx, tx, key)
		if err != nil {
			return err
		}
		for _, event := range state.Step(state.Next()) {
			if err := s.recordTownEvent(ctx, tx, key, state, event); err != nil {
				return err
			}
		}
		if err := saveTown(ctx, tx, key, state); err != nil {
			return err
		}
	}
}

func (s *store) recordTownEvent(ctx context.Context, tx *sql.Tx, key founder.Key, state town.State, event town.Event) error {
	controller, err := settlementController(ctx, tx, key.WorldID, key.RulerID)
	if err != nil {
		return err
	}
	notice := realmsmail.NoticeInput{RulerID: controller, Kind: "campaign", Sender: "Town Governor", Format: doormail.Plain,
		EventKey: fmt.Sprintf("town:%s:%s:%d", event.Kind, event.Project, event.At.UnixNano()), AllowBBSCopy: true}
	switch event.Kind {
	case "project-completed":
		if event.Project == "repair-damage" {
			return completeRepairs(ctx, tx, key)
		}
		if unit, muster := strings.CutPrefix(event.Project, "muster:"); muster {
			return s.completeMuster(ctx, tx, key, unit, event.At)
		}
	}
	switch event.Kind {
	case "grain-shortage":
		notice.Subject = "Grain shortage"
		notice.Body = state.Name + " is short of grain. The governor has suspended construction and standing orders to protect subsistence."
	case "project-completed":
		for _, project := range town.Catalog() {
			if project.ID != event.Project {
				continue
			}
			company, err := founder.Load(ctx, tx, key)
			if err != nil {
				return err
			}
			if company.Town != nil && project.Service != "" && !slices.Contains(company.Town.Services, project.Service) {
				company.Town.Services = append(company.Town.Services, project.Service)
				if _, err := founder.Save(ctx, tx, key, company); err != nil {
					return err
				}
			}
			notice.Subject = "Construction complete"
			notice.Body = state.Name + " has opened " + project.Name + "."
			break
		}
	}
	if s.mail == nil || notice.Subject == "" {
		return nil
	}
	day := event.At.In(s.clock.zone)
	due := s.clock.atReset(day)
	if !due.After(event.At) {
		due = s.clock.atReset(day.AddDate(0, 0, 1))
	}
	return s.mail.QueueForRolloverTx(ctx, tx, due, notice)
}

func (s *store) townRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/town", westgateHandler(s.inspectTown))
	mux.HandleFunc("POST /v1/town/order", westgateHandler(s.orderTown))
}

func availableProjects(view world.TownView) world.TownView {
	view.Projects = slices.DeleteFunc(slices.Clone(view.Projects), func(p town.Project) bool {
		return slices.Contains(view.State.Completed, p.ID) || slices.ContainsFunc(view.State.Queue, func(q town.FundedProject) bool { return q.Project.ID == p.ID })
	})
	return view
}

func (s *store) registerTownTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_town", "Read your governor's ledger, projects, reserves and separate party purse from anywhere. A timber landing adds 1 timber per day at full labor. Tuition draws on town gold above reserves. The party purse pays for temple services and duel wagers.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.TownView, error) {
			view, err := s.inspectTown(ctx, mcpScope(c, in.Session))
			return availableProjects(view), mcpGameError(err)
		})
	doormcp.AddTool(server, "town_order", "Fund a project, move a paid waiting project next, set reserves or give a standing order using the current town ledger revision. An empty project clears a standing order.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string     `json:"command_id"`
			Revision  int64      `json:"expected_revision"`
			Directive string     `json:"directive" jsonschema:"fund, prioritize, reserves, or standing_order"`
			Project   string     `json:"project,omitempty"`
			Reserves  town.Goods `json:"reserves,omitempty"`
		}) (world.TownReceipt, error) {
			receipt, err := s.orderTown(ctx, world.TownOrder{Scope: mcpScope(c, in.Session), CommandID: in.CommandID,
				Revision: in.Revision, Directive: in.Directive, Project: in.Project, Reserves: in.Reserves})
			receipt.View = availableProjects(receipt.View)
			return receipt, mcpGameError(err)
		})
}
