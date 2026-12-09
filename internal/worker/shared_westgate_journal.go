package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const sharedWestgateMigration = `
	CREATE TABLE westgate_shared_observations (
		world_id TEXT NOT NULL,
		leader TEXT NOT NULL,
		cycle INTEGER NOT NULL,
		viewer TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		events BLOB NOT NULL,
		PRIMARY KEY (world_id, leader, cycle, viewer, revision),
		FOREIGN KEY (world_id, leader, cycle, viewer)
			REFERENCES expedition_roster(world_id, leader, cycle, member)
	) STRICT;
`

func recordWestgateObservations(ctx context.Context, tx *sql.Tx, scope world.Scope, current savedWestgate, events []expedition.Event) error {
	if len(current.state.Participants) == 0 {
		return recordObservation(ctx, tx, scope, current.revision, events)
	}
	for _, member := range current.state.Participants {
		observed := current.state.VisibleEventsFor(member.RulerID, events)
		if len(observed) == 0 {
			continue
		}
		encoded, err := json.Marshal(observed)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO westgate_shared_observations(world_id, leader, cycle, viewer, revision, events)
			VALUES (?, ?, ?, ?, ?, ?)`, scope.WorldID, current.leader, current.cycle, member.RulerID, current.revision, encoded); err != nil {
			return err
		}
	}
	return nil
}

func sharedWestgateRecent(ctx context.Context, tx *sql.Tx, worldID string, encounter savedWestgate) ([]expedition.Event, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT events FROM westgate_shared_observations WHERE world_id = ? AND leader = ? AND cycle = ? AND viewer = ?
		ORDER BY revision DESC LIMIT 24`, worldID, encounter.leader, encounter.cycle, encounter.viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var reversed [][]expedition.Event
	for rows.Next() {
		var data []byte
		var events []expedition.Event
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &events); err != nil {
			return nil, err
		}
		reversed = append(reversed, events)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(reversed)
	var recent []expedition.Event
	for _, batch := range reversed {
		recent = append(recent, batch...)
	}
	return recent[max(0, len(recent)-24):], nil
}
