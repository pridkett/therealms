package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/travel"
)

const civicMigration = `
	CREATE TABLE civic_occupations (
		world_id TEXT NOT NULL REFERENCES world(id),
		origin TEXT NOT NULL,
		next_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id,origin)
	) STRICT;
	CREATE INDEX civic_demolition_due ON civic_occupations(world_id,next_ns,origin);
	CREATE TABLE civic_refugees (
		world_id TEXT NOT NULL REFERENCES world(id),
		id TEXT NOT NULL,
		next_ns INTEGER,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id,id)
	) STRICT;
	CREATE INDEX civic_refugee_due ON civic_refugees(world_id,next_ns,id);`

func loadOccupation(ctx context.Context, tx *sql.Tx, worldID, origin string) (civic.Occupation, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM civic_occupations WHERE world_id=? AND origin=?", worldID, origin).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return civic.Occupation{}, nil
	}
	var st civic.Occupation
	if err == nil {
		err = json.Unmarshal(data, &st)
	}
	return st, err
}

func saveOccupation(ctx context.Context, tx *sql.Tx, worldID string, st civic.Occupation) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	var next any
	if st.Phase == civic.Burning && !st.NextLoss.IsZero() {
		next = st.NextLoss.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO civic_occupations(world_id,origin,next_ns,document) VALUES(?,?,?,?)
		ON CONFLICT(world_id,origin) DO UPDATE SET next_ns=excluded.next_ns,document=excluded.document`, worldID, st.Origin, next, data)
	return err
}

func loadRefugees(ctx context.Context, tx *sql.Tx, worldID, id string) (civic.Refugees, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, "SELECT document FROM civic_refugees WHERE world_id=? AND id=?", worldID, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return civic.Refugees{}, civic.ErrRefugees
	}
	var group civic.Refugees
	if err == nil {
		err = json.Unmarshal(data, &group)
	}
	return group, err
}

func saveRefugees(ctx context.Context, tx *sql.Tx, worldID string, r civic.Refugees) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	var next any
	if r.Status == civic.Travelling {
		next = r.Arrive.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO civic_refugees(world_id,id,next_ns,document) VALUES(?,?,?,?)
		ON CONFLICT(world_id,id) DO UPDATE SET next_ns=excluded.next_ns,document=excluded.document`, worldID, r.ID, next, data)
	return err
}

type civicEvent struct {
	id         string
	due        time.Time
	demolition bool
}

func nextCivicEvent(ctx context.Context, tx *sql.Tx, worldID string, until time.Time) (civicEvent, error) {
	var event civicEvent
	var stamp int64
	err := tx.QueryRowContext(ctx, `SELECT id,next_ns,demolition FROM (
		SELECT origin AS id,next_ns,1 AS demolition FROM civic_occupations WHERE world_id=? AND next_ns<=?
		UNION ALL SELECT id,next_ns,0 AS demolition FROM civic_refugees WHERE world_id=? AND next_ns<=?
		) ORDER BY next_ns,demolition DESC,id LIMIT 1`, worldID, until.UnixNano(), worldID, until.UnixNano()).
		Scan(&event.id, &stamp, &event.demolition)
	if errors.Is(err, sql.ErrNoRows) {
		return civicEvent{}, nil
	}
	event.due = time.Unix(0, stamp).UTC()
	return event, err
}

type civicTile struct{ name, memo string }

func civicTiles(ctx context.Context, tx *sql.Tx, worldID string) (map[travel.Hex]civicTile, error) {
	rows, err := tx.QueryContext(ctx, `SELECT q,r,document FROM civic_occupations c JOIN occupied_towns o ON o.world_id=c.world_id AND o.origin=c.origin
		WHERE c.world_id=?`, worldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[travel.Hex]civicTile)
	for rows.Next() {
		var at travel.Hex
		var blob []byte
		var st civic.Occupation
		if err := rows.Scan(&at.Q, &at.R, &blob); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(blob, &st); err != nil {
			return nil, err
		}
		item := civicTile{name: st.Name}
		switch st.Phase {
		case civic.Burning:
			item.memo = "The town is burning. The next loss is due " + st.NextLoss.Format(time.RFC3339) + "."
		case civic.Ruins:
			item.memo = "The settlement has ceased to function."
		default:
			if len(st.Damage) > 0 {
				item.memo = "The town still bears demolition damage."
			}
		}
		out[at] = item
	}
	return out, rows.Err()
}
