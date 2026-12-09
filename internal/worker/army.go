package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

var errArmyRevision = errors.New("army orders have changed; read the current roster and route first")

const armyMigration = `
	CREATE TABLE ruler_armies (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		next_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id, ruler_id),
		FOREIGN KEY(world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX army_due ON ruler_armies(world_id, next_ns, ruler_id);
	CREATE TABLE wagon_escorts (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		group_id TEXT NOT NULL,
		wagon_id TEXT NOT NULL,
		PRIMARY KEY(world_id, ruler_id, group_id),
		FOREIGN KEY(world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX wagon_escort_lookup ON wagon_escorts(world_id, wagon_id);`

func loadArmy(ctx context.Context, tx *sql.Tx, key founder.Key) (formation.State, error) {
	state := formation.Empty()
	var blob []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM ruler_armies WHERE world_id = ? AND ruler_id = ?",
		key.WorldID, key.RulerID).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(blob, &state)
	}
	return state, err
}

func saveArmy(ctx context.Context, tx *sql.Tx, key founder.Key, state formation.State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	var next any
	if due := state.Next(); !due.IsZero() {
		next = due.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ruler_armies(world_id, ruler_id, next_ns, document)
		VALUES (?, ?, ?, ?) ON CONFLICT(world_id, ruler_id) DO UPDATE
		SET next_ns=excluded.next_ns, document=excluded.document`, key.WorldID, key.RulerID, next, data)
	return err
}

type armyPlanning struct {
	ControlsTown bool
	formation.State
	townKey founder.Key
	Town    town.State
	Home    travel.Hex
	Now     time.Time
	Region  frontier.Region
}

func (s *store) armyPlan(ctx context.Context, tx *sql.Tx, scope world.Scope) (armyPlanning, error) {
	var plan armyPlanning
	var err error
	key := founderRuler(scope)
	if plan.State, err = loadArmy(ctx, tx, key); err != nil {
		return plan, err
	}
	if plan.townKey, err = courtTownKey(ctx, tx, scope); err != nil {
		return plan, err
	}
	if plan.Town, err = loadTown(ctx, tx, plan.townKey); err != nil {
		return plan, err
	}
	if plan.Home, err = settlementAtOrigin(ctx, tx, scope.WorldID, plan.townKey.RulerID); err != nil {
		return plan, err
	}
	if plan.Region, err = loadRegion(ctx, tx, scope.WorldID); err != nil {
		return plan, err
	}
	controller, err := settlementController(ctx, tx, scope.WorldID, plan.townKey.RulerID)
	if err != nil {
		return plan, err
	}
	plan.ControlsTown = controller == scope.RulerID
	cal, err := s.loadCalendar(ctx, tx)
	plan.Now = cal.CampaignTime
	return plan, err
}

func (p armyPlanning) hasPasture() bool {
	switch p.Region.At(p.Home).Terrain {
	case "plains", "farmland":
		return true
	default:
		return false
	}
}

func (p armyPlanning) view() world.ArmyView {
	view := world.ArmyView{Revision: p.Revision, Home: p.Home, Catalog: formation.Catalog(),
		Barracks: p.ControlsTown && slices.Contains(p.Town.Completed, "barracks"), Pasture: p.hasPasture(), AsOf: p.Now,
		Units: []world.ArmyUnit{}, Groups: []world.ArmyGroup{}}
	for _, unit := range p.Units {
		rules, _ := formation.Rules(unit.Kind)
		view.Units = append(view.Units, world.ArmyUnit{Unit: unit, Rank: unit.Grade(), Strength: unit.Figures(),
			MaxHP: rules.MaxHP(), Multiplier: unit.AttackMultiplier()})
	}
	for _, group := range p.Groups {
		view.Groups = append(view.Groups, world.ArmyGroup{Group: group, Speed: p.RoadSpeed(group)})
	}
	slices.SortFunc(view.Units, func(a, b world.ArmyUnit) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(view.Groups, func(a, b world.ArmyGroup) int { return strings.Compare(a.ID, b.ID) })
	return view
}

func (s *store) inspectArmy(ctx context.Context, scope world.Scope) (world.ArmyView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ArmyView{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.ArmyView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.ArmyView{}, err
	}
	plan, err := s.armyPlan(ctx, tx, scope)
	if err != nil {
		return world.ArmyView{}, err
	}
	return plan.view(), tx.Commit()
}

func (s *store) orderArmy(ctx context.Context, in world.ArmyOrder) (world.ArmyReceipt, error) {
	payload := struct {
		world.ArmyOrder
		Family string `json:"family"`
	}{in, "army"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.ArmyReceipt, error) {
		p, err := s.armyPlan(ctx, tx, scope)
		if err != nil {
			return world.ArmyReceipt{}, err
		}
		if p.Revision != in.Revision {
			return world.ArmyReceipt{}, errArmyRevision
		}
		townRev := p.Town.Revision
		if err := applyArmyOrder(ctx, tx, scope, &p, in.Order); err != nil {
			return world.ArmyReceipt{}, err
		}
		p.Revision++
		if townRev != p.Town.Revision {
			if err := saveTown(ctx, tx, p.townKey, p.Town); err != nil {
				return world.ArmyReceipt{}, err
			}
		}
		if err := saveArmy(ctx, tx, founderRuler(scope), p.State); err != nil {
			return world.ArmyReceipt{}, err
		}
		return world.ArmyReceipt{CommandID: in.CommandID, View: p.view()}, nil
	})
}

func applyArmyOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, p *armyPlanning, order world.ArmyCommand) error {
	switch order.Directive {
	case "muster":
		return p.muster(scope.RulerID, order)
	case "assemble":
		p.Sequence++
		_, err := p.Company(fmt.Sprintf("army-%06d", p.Sequence), order.Units)
		return err
	}
	group, found := p.Groups[order.Group]
	if !found {
		return formation.ErrUnit
	}
	if group.Engagement != "" || group.Task == formation.Besiege {
		return formation.ErrOrders
	}
	previous := group.Task
	switch order.Directive {
	case "commit_company":
		loc, err := loadLocation(ctx, tx, scope)
		if err != nil {
			return err
		}
		if loc.Interior != "" || loc.Hex.At != group.At {
			return errFieldSite
		}
		group.CompanyDefense = true
	case "release_company":
		group.CompanyDefense = false
	case "garrison":
		group.Pause(p.Now)
		if err := detachEscort(ctx, tx, scope, group.ID); err != nil {
			return err
		}
	case "resupply":
		if !p.ControlsTown || group.At != p.Home || order.Grain < 1 || order.Grain > 1000 {
			return formation.ErrSupplies
		}
		if err := p.Town.Debit(town.Goods{Grain: order.Grain}); err != nil {
			return err
		}
		group.Grain += order.Grain
		group.Short = group.Grain < len(group.Units)
	case "march", "withdraw":
		if err := planArmyMarch(ctx, tx, scope, p, &group, order); err != nil {
			return err
		}
	case "escort":
		if err := planArmyEscort(ctx, tx, scope, p, &group, order.Wagon); err != nil {
			return err
		}
	default:
		return errInput
	}
	p.Groups[group.ID] = group
	if previous != group.Task {
		updateUnitRest(&p.State, group, p.Now)
	}
	return nil
}

func (p *armyPlanning) muster(ruler string, order world.ArmyCommand) error {
	if !p.ControlsTown || !slices.Contains(p.Town.Completed, "barracks") {
		return formation.ErrBarracks
	}
	def, ok := formation.Rules(order.Kind)
	if !ok {
		return formation.ErrUnit
	}
	if def.Kind == formation.Scouts && !p.hasPasture() {
		return formation.ErrPasture
	}
	name := strings.TrimSpace(order.Name)
	if name == "" {
		name = def.Name
	}
	if !validRulerName(name) {
		return errInput
	}
	p.Sequence++
	id := fmt.Sprintf("formation-%06d", p.Sequence)
	jobID := "muster:" + id
	if ruler != p.townKey.RulerID {
		jobID = "muster:" + ruler + ":" + id
	}
	job := town.Project{ID: jobID, Name: "Muster " + name, Cost: def.Muster, WorkDays: def.Days}
	if err := p.Town.FundWork(job, p.Now); err != nil {
		return err
	}
	p.Units[id] = formation.Unit{ID: id, Kind: def.Kind, Name: name, At: p.Home, HP: def.MaxHP()}
	return nil
}

func planArmyMarch(ctx context.Context, tx *sql.Tx, scope world.Scope, p *armyPlanning, group *formation.Group, order world.ArmyCommand) error {
	task := formation.March
	var dest travel.Hex
	switch {
	case order.Directive == "withdraw":
		dest, task = p.Home, formation.Withdraw
		if group.Task == formation.Escort {
			group.Pause(p.Now)
			if err := detachEscort(ctx, tx, scope, group.ID); err != nil {
				return err
			}
		}
	case order.Destination != nil:
		dest = *order.Destination
	case len(order.Route) > 1:
		dest = order.Route[len(order.Route)-1]
	default:
		return formation.ErrRoute
	}
	path, err := knownTradeRoute(ctx, tx, scope, p.Region, group.At, dest, order.Route)
	if task == formation.Withdraw && errors.Is(err, caravan.ErrRoute) {
		path = caravanPath(p.Region, group.At, p.Home)
		err = nil
	}
	if err != nil {
		return err
	}
	return p.OrderMarch(group, task, path, p.Now, p.Region)
}

func planArmyEscort(ctx context.Context, tx *sql.Tx, scope world.Scope, p *armyPlanning, group *formation.Group, id string) error {
	if !p.CanMarch(*group) {
		return formation.ErrSupplies
	}
	if group.Task != formation.Garrison {
		return formation.ErrOrders
	}
	ledger, err := loadTrade(ctx, tx, scope.WorldID)
	if err != nil {
		return err
	}
	wagon, exists := ledger.Wagons[id]
	if !exists || wagon.Owner != scope.RulerID || wagon.At != group.At {
		return formation.ErrOrders
	}
	group.StartEscort(id, p.Now)
	_, err = tx.ExecContext(ctx, `INSERT INTO wagon_escorts(world_id,ruler_id,group_id,wagon_id) VALUES(?,?,?,?)
		ON CONFLICT(world_id,ruler_id,group_id) DO UPDATE SET wagon_id=excluded.wagon_id`,
		scope.WorldID, scope.RulerID, group.ID, id)
	return err
}

func detachEscort(ctx context.Context, tx *sql.Tx, scope world.Scope, group string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM wagon_escorts WHERE world_id=? AND ruler_id=? AND group_id=?",
		scope.WorldID, scope.RulerID, group)
	return err
}

func (s *store) completeMuster(ctx context.Context, tx *sql.Tx, key founder.Key, id string, at time.Time) error {
	if separator := strings.LastIndexByte(id, ':'); separator >= 0 {
		key.RulerID, id = id[:separator], id[separator+1:]
	}
	state, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	u, exists := state.Units[id]
	if !exists || u.Ready {
		return formation.ErrUnit
	}
	u.Ready, u.NextPay, u.QuietSince = true, at.Add(town.Day), at
	state.Units[id] = u
	state.Revision++
	if err := saveArmy(ctx, tx, key, state); err != nil {
		return err
	}
	return s.tradeNotice(ctx, tx, key.RulerID, "army:muster:"+id, "Formation mustered",
		u.Name+" is ready to take orders and garrisons your home hex.", at)
}

func (s *store) runArmies(ctx context.Context, tx *sql.Tx, until time.Time) error {
	for {
		var armyAt, townAt sql.NullInt64
		var ruler string
		err := tx.QueryRowContext(ctx, `SELECT ruler_id, next_ns FROM ruler_armies WHERE world_id=? AND next_ns<=?
			ORDER BY next_ns,ruler_id LIMIT 1`, s.worldID, until.UnixNano()).Scan(&ruler, &armyAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT MIN(next_ns) FROM town_economies WHERE world_id=? AND next_ns <= ?",
			s.worldID, until.UnixNano()).Scan(&townAt); err != nil {
			return err
		}
		if !armyAt.Valid && !townAt.Valid {
			return nil
		}
		if townAt.Valid && (!armyAt.Valid || townAt.Int64 <= armyAt.Int64) {
			if err := s.runTownProduction(ctx, tx, time.Unix(0, townAt.Int64).UTC()); err != nil {
				return err
			}
			continue
		}
		if err := s.advanceArmy(ctx, tx, ruler, time.Unix(0, armyAt.Int64).UTC()); err != nil {
			return err
		}
	}
}

func (s *store) advanceArmy(ctx context.Context, tx *sql.Tx, ruler string, at time.Time) error {
	key := founder.Key{WorldID: s.worldID, RulerID: ruler}
	state, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	townKey, err := courtTownKey(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: ruler})
	if err != nil {
		return err
	}
	stores, err := loadTown(ctx, tx, townKey)
	if err != nil {
		return err
	}
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	controller, err := settlementController(ctx, tx, s.worldID, townKey.RulerID)
	if err != nil {
		return err
	}
	townAtStart := stores.Revision
	var units []string
	for id, unit := range state.Units {
		if unit.NextPay.Equal(at) {
			units = append(units, id)
		}
	}
	slices.Sort(units)
	for _, id := range units {
		unit := state.Units[id]
		unit.PayOwed++
		if controller == ruler {
			if err := stores.Debit(town.Goods{Gold: unit.PayOwed}); err == nil {
				unit.PayOwed = 0
			}
		}
		unit.Quiet(unit.Group == "" || (state.Groups[unit.Group].Task == formation.Garrison && state.Groups[unit.Group].Engagement == ""), at)
		unit.NextPay = at.Add(town.Day)
		state.Units[id] = unit
	}
	for id, group := range state.Groups {
		previous := group.Task
		due := group.NextRation.Equal(at)
		funded := group.Grain >= len(group.Units)
		group.Ration(at)
		if !due || funded || group.Task == formation.Withdraw {
			state.Cross(&group, region, at)
		}
		if !group.NextMove.IsZero() && due && group.Short && group.Task == formation.March {
			group.Pause(at)
		}
		if group.Task == formation.Escort && group.Short {
			group.Pause(at)
			if err := detachEscort(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: ruler}, id); err != nil {
				return err
			}
		}
		state.Groups[id] = group
		if previous != group.Task {
			updateUnitRest(&state, group, at)
		}
	}
	if stores.Revision != townAtStart {
		if err := saveTown(ctx, tx, townKey, stores); err != nil {
			return err
		}
	}
	state.Revision++
	return saveArmy(ctx, tx, key, state)
}

func updateUnitRest(state *formation.State, group formation.Group, at time.Time) {
	for _, id := range group.Units {
		unit := state.Units[id]
		unit.Quiet(group.Task == formation.Garrison && group.Engagement == "", at)
		state.Units[id] = unit
	}
}

func (s *store) moveEscorts(ctx context.Context, tx *sql.Tx, wagon caravan.Wagon, from travel.Hex, at time.Time) error {
	rows, err := tx.QueryContext(ctx, "SELECT ruler_id, group_id FROM wagon_escorts WHERE world_id = ? AND wagon_id = ? ORDER BY ruler_id, group_id",
		s.worldID, wagon.ID)
	if err != nil {
		return err
	}
	type escort struct{ ruler, group string }
	var escorts []escort
	for rows.Next() {
		var pair escort
		if err := rows.Scan(&pair.ruler, &pair.group); err != nil {
			rows.Close()
			return err
		}
		escorts = append(escorts, pair)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, e := range escorts {
		key := founder.Key{WorldID: s.worldID, RulerID: e.ruler}
		state, err := loadArmy(ctx, tx, key)
		if err != nil {
			return err
		}
		group, found := state.Groups[e.group]
		if !found || group.Task != formation.Escort || group.At != from || group.Short {
			if found && group.Task == formation.Escort {
				group.Pause(at)
				state.Groups[e.group] = group
				updateUnitRest(&state, group, at)
				state.Revision++
				if err := saveArmy(ctx, tx, key, state); err != nil {
					return err
				}
			}
			if err := detachEscort(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: e.ruler}, e.group); err != nil {
				return err
			}
			continue
		}
		state.ShiftGroup(&group, wagon.At)
		state.Groups[e.group] = group
		state.Revision++
		if err := saveArmy(ctx, tx, key, state); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) armyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/army", westgateHandler(s.inspectArmy))
	mux.HandleFunc("POST /v1/army/order", westgateHandler(s.orderArmy))
}

func (s *store) registerArmyTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_army", "Read your formations, grades, upkeep, campaign grain and published muster choices.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.ArmyView, error) {
			view, err := s.inspectArmy(ctx, mcpScope(c, in.Session))
			return view, mcpGameError(err)
		})
	doormcp.AddTool(server, "army_order", "Muster, assemble, garrison, resupply, march, withdraw or escort with your current army revision.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string            `json:"command_id"`
			Revision  int64             `json:"expected_revision"`
			Order     world.ArmyCommand `json:"order"`
		}) (world.ArmyReceipt, error) {
			out, err := s.orderArmy(ctx, world.ArmyOrder{Scope: mcpScope(c, in.Session), CommandID: in.CommandID,
				Revision: in.Revision, Order: in.Order})
			return out, mcpGameError(err)
		})
}
