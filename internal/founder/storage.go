package founder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Migration is applied alongside the worker's other world-schema migrations.
const Migration = `
	CREATE TABLE founder_rosters (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		state BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;`

type Key struct {
	WorldID string
	RulerID string
}

// Load returns the persisted founding editor state for an authorized ruler.
// The worker owns the transaction and must resolve the ruler before calling.
func Load(ctx context.Context, tx *sql.Tx, key Key) (State, error) {
	if key.WorldID == "" || key.RulerID == "" {
		return State{}, invalid("identify the ruler and world")
	}
	var revision int64
	var encoded []byte
	err := tx.QueryRowContext(ctx, `
		SELECT revision, state FROM founder_rosters WHERE world_id = ? AND ruler_id = ?`,
		key.WorldID, key.RulerID).Scan(&revision, &encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(encoded, &state); err != nil {
		return State{}, fmt.Errorf("decode founder roster: %w", err)
	}
	if state.Revision != revision {
		return State{}, fmt.Errorf("founder roster revision does not match its saved version")
	}
	return state, nil
}

// Save writes one accepted founder state at its next revision. Callers can
// commit their command receipt in the same transaction.
func Save(ctx context.Context, tx *sql.Tx, key Key, state State) (State, error) {
	if key.WorldID == "" || key.RulerID == "" {
		return state, invalid("identify the ruler and world")
	}
	if state.Revision < 0 || state.Revision == math.MaxInt64 {
		return state, ErrRevision
	}
	next := state
	next.Revision++
	encoded, err := json.Marshal(next)
	if err != nil {
		return state, err
	}
	var written sql.Result
	if state.Revision == 0 {
		written, err = tx.ExecContext(ctx, `
			INSERT INTO founder_rosters (world_id, ruler_id, revision, state) VALUES (?, ?, ?, ?)
			ON CONFLICT (world_id, ruler_id) DO NOTHING`, key.WorldID, key.RulerID, next.Revision, encoded)
	} else {
		written, err = tx.ExecContext(ctx, `
			UPDATE founder_rosters SET revision = ?, state = ?
			WHERE world_id = ? AND ruler_id = ? AND revision = ?`,
			next.Revision, encoded, key.WorldID, key.RulerID, state.Revision)
	}
	if err != nil {
		return state, err
	}
	rows, err := written.RowsAffected()
	if err != nil {
		return state, err
	}
	if rows != 1 {
		return state, ErrRevision
	}
	return next, nil
}
