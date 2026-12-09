package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/world"
)

const siegeMigration = `
	CREATE TABLE siege_rules (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		days INTEGER NOT NULL CHECK(days BETWEEN 1 AND 30)
	) STRICT;
	CREATE TABLE sieges (
		world_id TEXT NOT NULL REFERENCES world(id),
		id TEXT NOT NULL,
		attacker TEXT NOT NULL,
		defender TEXT NOT NULL,
		army_id TEXT NOT NULL,
		site_key TEXT NOT NULL,
		active INTEGER NOT NULL,
		due_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id,id)
	) STRICT;
	CREATE UNIQUE INDEX siege_one_town ON sieges(world_id,site_key) WHERE active=1;
	CREATE UNIQUE INDEX siege_one_army ON sieges(world_id,attacker,army_id) WHERE active=1;
	CREATE INDEX siege_due ON sieges(world_id,due_ns,id);
	CREATE TABLE occupied_towns (
		world_id TEXT NOT NULL REFERENCES world(id),
		origin TEXT NOT NULL,
		controller TEXT NOT NULL,
		former TEXT NOT NULL,
		battle_id TEXT NOT NULL,
		q INTEGER NOT NULL,
		r INTEGER NOT NULL,
		taken_ns INTEGER NOT NULL,
		PRIMARY KEY(world_id,origin),
		UNIQUE(world_id,q,r)
	) STRICT;`

func siegeDays(ctx context.Context, tx *sql.Tx, worldID string) (int, error) {
	days := siege.DefaultDays
	err := tx.QueryRowContext(ctx, "SELECT days FROM siege_rules WHERE world_id=?", worldID).Scan(&days)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return days, err
}

func saveSiege(ctx context.Context, tx *sql.Tx, worldID string, st siege.State) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	var due any
	if t := st.Due(); !t.IsZero() {
		due = t.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sieges(world_id,id,attacker,defender,army_id,site_key,active,due_ns,document)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(world_id,id) DO UPDATE SET
		active=excluded.active,due_ns=excluded.due_ns,document=excluded.document`,
		worldID, st.ID, st.Attacker, st.Defender, st.Army, st.TownOrigin, st.Active(), due, data)
	return err
}

func loadSiege(ctx context.Context, tx *sql.Tx, worldID, id string) (siege.State, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM sieges WHERE world_id=? AND id=?", worldID, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return siege.State{}, siege.ErrEnded
	}
	var result siege.State
	if err == nil {
		err = json.Unmarshal(data, &result)
	}
	return result, err
}

func activeSiegeForArmy(ctx context.Context, tx *sql.Tx, worldID, ruler, army string) (siege.State, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM sieges WHERE world_id=? AND attacker=? AND army_id=? AND active=1",
		worldID, ruler, army).Scan(&data)
	var result siege.State
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &result)
	}
	return result, err
}

func siegeProjection(ctx context.Context, tx *sql.Tx, worldID string, state siege.State, now time.Time) (world.SiegeProjection, error) {
	out := world.SiegeProjection{State: state, Elapsed: state.Progress(now)}
	if state.Phase == siege.Maintaining || state.Phase == siege.Ready {
		out.EarliestAssault = state.Earliest(now)
	}
	key := founder.Key{WorldID: worldID, RulerID: state.Attacker}
	army, err := loadArmy(ctx, tx, key)
	if err == nil {
		group := army.Groups[state.Army]
		out.Grain, out.Formations = group.Grain, len(group.Units)
	}
	return out, err
}

func listSieges(ctx context.Context, tx *sql.Tx, worldID, viewer string) ([]siege.State, error) {
	query := "SELECT document FROM sieges WHERE world_id=? AND active=1 ORDER BY id"
	args := []any{worldID}
	if viewer != "" {
		query = "SELECT document FROM sieges WHERE world_id=? AND (attacker=? OR defender=?) ORDER BY active DESC,rowid DESC LIMIT 40"
		args = append(args, viewer, viewer)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []siege.State
	for rows.Next() {
		var data []byte
		var state siege.State
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, rows.Err()
}

func (s *store) siegeNotice(ctx context.Context, tx *sql.Tx, st siege.State, key, subject string, at time.Time) error {
	body := fmt.Sprintf("%s at %d,%d. %d of %d supplied hours are complete.", st.Town, st.TownAt.Q, st.TownAt.R,
		int(st.Progress(at)/time.Hour), int(st.Required/time.Hour))
	if st.Phase == siege.Maintaining || st.Phase == siege.Ready {
		body += " Earliest storm with continued supplies: " + st.Earliest(at).In(s.clock.zone).Format("Jan 2 15:04 MST") + "."
	}
	if err := s.tradeNotice(ctx, tx, st.Defender, st.ID+":"+key, subject, body, at); err != nil {
		return err
	}
	return s.tradeNotice(ctx, tx, st.Attacker, st.ID+":"+key, subject, body, at)
}

func (s *store) siegeRollover(ctx context.Context, tx *sql.Tx, day string, at time.Time) error {
	active, err := listSieges(ctx, tx, s.worldID, "")
	if err != nil {
		return err
	}
	for _, st := range active {
		if err := s.siegeNotice(ctx, tx, st, "rollover:"+day, "Daily siege report", at); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) setSiegeDays(ctx context.Context, in world.SiegeSettings) (world.SiegeSettings, error) {
	if in.WorldID != s.worldID {
		return world.SiegeSettings{}, errWorld
	}
	if in.Days < 1 || in.Days > 30 {
		return world.SiegeSettings{}, siege.ErrDuration
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO siege_rules(world_id,days) VALUES(?,?)
		ON CONFLICT(world_id) DO UPDATE SET days=excluded.days`, in.WorldID, in.Days)
	return in, err
}
