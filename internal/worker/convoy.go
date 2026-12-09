package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const convoyMigration = `
	CREATE TABLE convoy_watches (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		wagon_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		withdraw_percent INTEGER NOT NULL CHECK(withdraw_percent BETWEEN 0 AND 90),
		PRIMARY KEY(world_id, ruler_id, wagon_id),
		FOREIGN KEY(world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE INDEX convoy_watched_wagons ON convoy_watches(world_id, wagon_id, q, r);
	CREATE TABLE convoy_decisions (
		world_id TEXT NOT NULL,
		battle_id TEXT NOT NULL,
		due_ns INTEGER NOT NULL,
		PRIMARY KEY(world_id, battle_id),
		FOREIGN KEY(world_id, battle_id) REFERENCES army_battles(world_id, id)
	) STRICT;
	CREATE INDEX convoy_decision_due ON convoy_decisions(world_id, due_ns, battle_id);`

const convoyDecisionTime = 90 * time.Second

var errConvoyWatch = errors.New("assign a nearby company to guard your wagon or one owned by a current ally")

func tradePactActive(ctx context.Context, tx *sql.Tx, worldID, a, b string) (bool, error) {
	if a == b {
		return true, nil
	}
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ruler_pacts WHERE world_id=? AND a=? AND b=? AND status='active')`,
		worldID, min(a, b), max(a, b)).Scan(&allowed)
	return allowed, err
}

func watchConvoy(ctx context.Context, tx *sql.Tx, state *tradeCommandState, in world.TradeCommand) error {
	worldID, ruler := state.scope.WorldID, state.scope.RulerID
	if in.Directive == "release_wagon" {
		_, err := tx.ExecContext(ctx, "DELETE FROM convoy_watches WHERE world_id=? AND ruler_id=? AND wagon_id=?",
			worldID, ruler, in.Wagon)
		return err
	}
	wagon, exists := state.ledger.Wagons[in.Wagon]
	if !exists || state.loc.Interior != "" || in.RetreatAt < 0 || in.RetreatAt > 90 {
		return errConvoyWatch
	}
	allied, err := tradePactActive(ctx, tx, worldID, ruler, wagon.Owner)
	if err != nil {
		return err
	}
	if !allied {
		return errConvoyWatch
	}
	// The watch is on this hex. It never moves the company with the wagon.
	at := state.loc.Hex.At
	_, err = tx.ExecContext(ctx, `INSERT INTO convoy_watches(world_id,ruler_id,wagon_id,q,r,withdraw_percent) VALUES(?,?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id,wagon_id) DO UPDATE SET q=excluded.q,r=excluded.r,withdraw_percent=excluded.withdraw_percent`,
		worldID, ruler, wagon.ID, at.Q, at.R, in.RetreatAt)
	return err
}

func convoyWatches(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]world.ConvoyWatch, error) {
	rows, err := tx.QueryContext(ctx, `SELECT wagon_id,q,r,withdraw_percent FROM convoy_watches
		WHERE world_id=? AND ruler_id=? ORDER BY wagon_id`, scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []world.ConvoyWatch{}
	for rows.Next() {
		var w world.ConvoyWatch
		if err := rows.Scan(&w.Wagon, &w.At.Q, &w.At.R, &w.RetreatAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

type convoyGuard struct {
	ruler   string
	at      travel.Hex
	percent int
}

func availableConvoyWatch(ctx context.Context, tx *sql.Tx, worldID string, wagon caravan.Wagon, attacker string) (convoyGuard, error) {
	rows, err := tx.QueryContext(ctx, `SELECT ruler_id,q,r,withdraw_percent FROM convoy_watches
		WHERE world_id=? AND wagon_id=? AND q=? AND r=? AND ruler_id<>?
		ORDER BY CASE WHEN ruler_id=? THEN 0 ELSE 1 END,ruler_id`,
		worldID, wagon.ID, wagon.At.Q, wagon.At.R, attacker, wagon.Owner)
	if err != nil {
		return convoyGuard{}, err
	}
	var guards []convoyGuard
	for rows.Next() {
		var v convoyGuard
		if err := rows.Scan(&v.ruler, &v.at.Q, &v.at.R, &v.percent); err != nil {
			rows.Close()
			return convoyGuard{}, err
		}
		guards = append(guards, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return convoyGuard{}, err
	}
	for _, v := range guards {
		allowed, err := tradePactActive(ctx, tx, worldID, v.ruler, wagon.Owner)
		if err != nil {
			return convoyGuard{}, err
		}
		if !allowed {
			continue
		}
		scope := world.Scope{WorldID: worldID, RulerID: v.ruler}
		pos, err := loadLocation(ctx, tx, scope)
		if err != nil {
			return convoyGuard{}, err
		}
		if pos.Interior != "" || pos.Hex.At != v.at {
			continue
		}
		company, err := founder.Load(ctx, tx, founderRuler(scope))
		if err != nil {
			return convoyGuard{}, err
		}
		for _, hero := range company.Heroes {
			if hero.Condition() == founder.Conscious {
				return v, nil
			}
		}
	}
	return convoyGuard{}, nil
}

func convoyFormation(army formation.State, wagon caravan.Wagon) formation.Group {
	var group formation.Group
	for _, g := range army.Groups {
		if g.At != wagon.At || !battleGroupAvailable(g) {
			continue
		}
		switch {
		case g.Task == formation.Escort && g.Wagon == wagon.ID:
			if group.Task != formation.Escort || g.ID < group.ID {
				group = g
			}
		case g.Task == formation.Garrison:
			if group.Task != formation.Escort && (group.ID == "" || g.ID < group.ID) {
				group = g
			}
		}
	}
	return group
}

func (s *store) interceptConvoy(ctx context.Context, tx *sql.Tx, state *tradeCommandState, wagon caravan.Wagon) error {
	worldID := state.scope.WorldID
	if wagon.Battle != "" {
		return errFieldUnavailable
	}
	d := world.Scope{WorldID: worldID, RulerID: wagon.Owner}
	defense, err := loadArmy(ctx, tx, founderRuler(d))
	if err != nil {
		return err
	}
	guard, err := availableConvoyWatch(ctx, tx, worldID, wagon, state.scope.RulerID)
	if err != nil {
		return err
	}
	group := convoyFormation(defense, wagon)
	if group.ID == "" && guard.ruler == "" {
		return s.captureTrade(ctx, tx, state, wagon)
	}
	if group.ID == "" {
		d.RulerID = guard.ruler
		defense, err = loadArmy(ctx, tx, founderRuler(d))
		if err != nil {
			return err
		}
		group.At = wagon.At
	}
	attacking, err := loadArmy(ctx, tx, founderRuler(state.scope))
	if err != nil {
		return err
	}
	ag := convoyFormation(attacking, wagon)
	if ag.ID == "" {
		ag.At = wagon.At
	}
	fighting, err := s.openFieldBattle(ctx, tx, state.scope, d, &attacking, &defense, ag, group, true, guard.ruler == d.RulerID || group.CompanyDefense)
	if err != nil {
		return err
	}
	fighting.Wagon, fighting.Decision = wagon.ID, state.now.Add(convoyDecisionTime)
	fighting.ConvoyEscort = group.Task == formation.Escort
	fighting.DefendRetreat = 25
	if guard.ruler == d.RulerID {
		fighting.DefendRetreat = guard.percent
	}
	wagon.Battle, wagon.PausedLeg, wagon.Next = fighting.ID, max(time.Second, wagon.Next.Sub(state.now)), time.Time{}
	state.ledger.Wagons[wagon.ID] = wagon
	return saveFieldBattle(ctx, tx, worldID, fighting)
}

func convoyDeadline(ctx context.Context, tx *sql.Tx, worldID string, field savedFieldBattle) error {
	if field.Wagon == "" && field.Siege == "" {
		return nil
	}
	if field.Scene.Winner != "" {
		_, err := tx.ExecContext(ctx, "DELETE FROM convoy_decisions WHERE world_id=? AND battle_id=?", worldID, field.ID)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO convoy_decisions(world_id,battle_id,due_ns) VALUES(?,?,?)
		ON CONFLICT(world_id,battle_id) DO UPDATE SET due_ns=excluded.due_ns`, worldID, field.ID, field.Decision.UnixNano())
	return err
}

func (s *store) nextConvoyDecision(ctx context.Context, tx *sql.Tx, until time.Time) (string, string, time.Time, error) {
	var id, ruler string
	var due int64
	err := tx.QueryRowContext(ctx, `SELECT c.battle_id,a.defender,c.due_ns FROM convoy_decisions c JOIN army_battles a
		ON a.world_id=c.world_id AND a.id=c.battle_id WHERE c.world_id=? AND c.due_ns<=?
		ORDER BY c.due_ns,c.battle_id LIMIT 1`, s.worldID, until.UnixNano()).Scan(&id, &ruler, &due)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", time.Time{}, nil
	}
	return id, ruler, time.Unix(0, due).UTC(), err
}

func (s *store) advanceConvoyDecision(ctx context.Context, tx *sql.Tx, id, ruler string, due time.Time) error {
	scope := world.Scope{WorldID: s.worldID, RulerID: ruler}
	field, err := loadFieldBattle(ctx, tx, scope, id)
	if err != nil {
		return err
	}
	threshold := 25
	if field.Scene.Active == armybattle.Defender {
		threshold = field.DefendRetreat
	}
	next, err := armybattle.Fallback(field.Scene, threshold)
	if err != nil {
		return err
	}
	if next.Round > 12 && next.Winner == "" {
		next.Winner = armybattle.Defender
		next.Events = append(next.Events, armybattle.Event{Text: "The defense held the ford through the closing round."})
	}
	field.Scene, field.Revision, field.Decision = next, field.Revision+1, due.Add(convoyDecisionTime)
	if next.Winner != "" {
		if err := s.settleFieldBattleAt(ctx, tx, field, due); err != nil {
			return err
		}
		if field.Wagon != "" {
			if err := s.settleConvoy(ctx, tx, field, due); err != nil {
				return err
			}
		}
		if field.Siege != "" {
			if err := s.settleSiegeBattle(ctx, tx, field, due); err != nil {
				return err
			}
		}
	}
	return saveFieldBattle(ctx, tx, s.worldID, field)
}

func (s *store) settleConvoy(ctx context.Context, tx *sql.Tx, field savedFieldBattle, at time.Time) error {
	ledger, err := loadTrade(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	w, exists := ledger.Wagons[field.Wagon]
	if !exists || w.Battle != field.ID {
		return errFieldUnavailable
	}
	w.Battle = ""
	switch field.Scene.Winner {
	case armybattle.Defender:
		w.Next = at.Add(w.PausedLeg)
		w.PausedLeg = 0
		ledger.Wagons[w.ID] = w
		if field.ConvoyEscort {
			if err := restoreConvoyEscort(ctx, tx, s.worldID, field, w, at); err != nil {
				return err
			}
		}
		if err := s.tradeNotice(ctx, tx, w.Owner, field.ID+":saved", "Caravan saved",
			"The defenders held the road. "+w.ID+" is continuing with its recorded manifest.", at); err != nil {
			return err
		}
	case armybattle.Attacker:
		raider := world.Scope{WorldID: s.worldID, RulerID: field.Scene.Attacker}
		home, err := settledAt(ctx, tx, raider)
		if err != nil {
			return err
		}
		w.PausedLeg = 0
		if err := s.captureTrade(ctx, tx, &tradeCommandState{scope: raider, home: home, now: at, ledger: &ledger}, w); err != nil {
			return err
		}
	}
	return saveTrade(ctx, tx, s.worldID, ledger)
}

func restoreConvoyEscort(ctx context.Context, tx *sql.Tx, worldID string, field savedFieldBattle, wagon caravan.Wagon, at time.Time) error {
	scope := world.Scope{WorldID: worldID, RulerID: field.Scene.Defender}
	key := founderRuler(scope)
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	group, exists := army.Groups[field.Defending]
	if !exists || !army.CanMarch(group) {
		return nil
	}
	group.StartEscort(wagon.ID, at)
	army.Groups[group.ID] = group
	updateUnitRest(&army, group, at)
	army.Revision++
	if err := saveArmy(ctx, tx, key, army); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO wagon_escorts(world_id,ruler_id,group_id,wagon_id) VALUES(?,?,?,?)", worldID, scope.RulerID, group.ID, wagon.ID)
	return err
}

// Resolve timed battle turns between the same dated economic checkpoints as
// convoy movement. Each result can resume a held wagon before the next turn.
func (s *store) runConvoyOperations(ctx context.Context, tx *sql.Tx, until time.Time) error {
	for {
		id, ruler, due, err := s.nextConvoyDecision(ctx, tx, until)
		if err != nil {
			return err
		}
		siegeID, siegeAt, err := s.nextSiegeDay(ctx, tx, until)
		if err != nil {
			return err
		}
		if siegeID != "" && (id == "" || !siegeAt.After(due)) {
			if err := s.runCaravans(ctx, tx, siegeAt); err != nil {
				return err
			}
			if err := s.advanceSiege(ctx, tx, siegeID, siegeAt); err != nil {
				return err
			}
			continue
		}
		if id == "" {
			return s.runCaravans(ctx, tx, until)
		}
		if err := s.runCaravans(ctx, tx, due); err != nil {
			return err
		}
		if err := s.advanceConvoyDecision(ctx, tx, id, ruler, due); err != nil {
			return err
		}
	}
}
