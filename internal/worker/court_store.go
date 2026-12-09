package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const courtMigration = `
	CREATE TABLE court_rules (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		days INTEGER NOT NULL CHECK(days BETWEEN 1 AND 30)
	) STRICT;
	CREATE TABLE ruler_courts (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		primary_seat TEXT NOT NULL,
		due_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id,ruler_id),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE INDEX court_due ON ruler_courts(world_id,due_ns,ruler_id);
	CREATE TABLE court_trade_credits (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL,
		grain INTEGER NOT NULL, timber INTEGER NOT NULL, stone INTEGER NOT NULL, gold INTEGER NOT NULL,
		PRIMARY KEY(world_id,ruler_id),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;`

func loadCourt(ctx context.Context, tx *sql.Tx, key founder.Key) (court.State, error) {
	var blob []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM ruler_courts WHERE world_id=? AND ruler_id=?", key.WorldID, key.RulerID).Scan(&blob)
	state := court.State{Reserve: []court.Reserve{}}
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(blob, &state)
	}
	return state, err
}

func saveCourt(ctx context.Context, tx *sql.Tx, key founder.Key, state court.State) error {
	blob, err := json.Marshal(state)
	if err != nil {
		return err
	}
	var due any
	if at := state.Next(); !at.IsZero() {
		due = at.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ruler_courts(world_id,ruler_id,primary_seat,due_ns,document) VALUES(?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id) DO UPDATE SET primary_seat=excluded.primary_seat,due_ns=excluded.due_ns,document=excluded.document`,
		key.WorldID, key.RulerID, state.Primary, due, blob)
	return err
}

func homeOrigin(ctx context.Context, tx *sql.Tx, worldID, ruler string) (string, error) {
	seat := ruler
	err := tx.QueryRowContext(ctx, `SELECT primary_seat FROM ruler_courts WHERE world_id=? AND ruler_id=? AND primary_seat<>''`, worldID, ruler).Scan(&seat)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return seat, err
}

func courtTownKey(ctx context.Context, tx *sql.Tx, scope world.Scope) (founder.Key, error) {
	seat, err := homeOrigin(ctx, tx, scope.WorldID, scope.RulerID)
	return founder.Key{WorldID: scope.WorldID, RulerID: seat}, err
}

func courtDays(ctx context.Context, tx *sql.Tx, worldID string) (int, error) {
	days := court.DefaultDays
	err := tx.QueryRowContext(ctx, "SELECT days FROM court_rules WHERE world_id=?", worldID).Scan(&days)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return days, err
}

func courtHoldings(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]court.Site, error) {
	rows, err := tx.QueryContext(ctx, `SELECT f.ruler_id,f.q,f.r,json_extract(CAST(t.document AS TEXT),'$.name'),
			json_extract(CAST(t.document AS TEXT),'$.resource'),'town'
		FROM frontier_settlements f JOIN town_economies t ON t.world_id=f.world_id AND t.ruler_id=f.ruler_id
		LEFT JOIN occupied_towns o ON o.world_id=f.world_id AND o.origin=f.ruler_id
		WHERE f.world_id=? AND COALESCE(o.controller,f.ruler_id)=? AND COALESCE(json_extract(CAST(t.document AS TEXT),'$.ruins'),0)=0
		UNION ALL
		SELECT id,q,r,json_extract(CAST(document AS TEXT),'$.name'),json_extract(CAST(document AS TEXT),'$.resource'),'outpost'
		FROM outposts WHERE world_id=? AND ruler_id=? AND substr(json_extract(CAST(document AS TEXT),'$.matured_at'),1,4)<>'0001'
		ORDER BY 6 DESC,1`, scope.WorldID, scope.RulerID, scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []court.Site{}
	for rows.Next() {
		var site court.Site
		if err := rows.Scan(&site.ID, &site.At.Q, &site.At.R, &site.Name, &site.Resource, &site.Kind); err != nil {
			return nil, err
		}
		if site.Kind == "outpost" {
			site.ID = "outpost:" + site.ID
		}
		out = append(out, site)
	}
	return out, rows.Err()
}

func hasCourtTown(sites []court.Site) bool {
	return slices.ContainsFunc(sites, func(site court.Site) bool { return site.Kind == "town" })
}

func courtSiteByID(ctx context.Context, tx *sql.Tx, scope world.Scope, id string) (court.Site, error) {
	holdings, err := courtHoldings(ctx, tx, scope)
	if err != nil {
		return court.Site{}, err
	}
	for _, site := range holdings {
		if site.ID == id {
			return site, nil
		}
	}
	return court.Site{}, court.ErrHolding
}

func isCourtSeat(id string) bool { return strings.HasPrefix(id, "seat:") }

func (s *store) setCourtDelay(ctx context.Context, in world.CourtSettings) (world.CourtSettings, error) {
	if in.WorldID != s.worldID {
		return world.CourtSettings{}, errWorld
	}
	if in.Days < 1 || in.Days > 30 {
		return world.CourtSettings{}, court.ErrDays
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO court_rules(world_id,days) VALUES(?,?)
		ON CONFLICT(world_id) DO UPDATE SET days=excluded.days`, in.WorldID, in.Days)
	return in, err
}
