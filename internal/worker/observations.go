package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const observationMigration = `
	CREATE TABLE westgate_observations (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		events BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id, revision),
		FOREIGN KEY (world_id, ruler_id) REFERENCES westgate_encounters(world_id, ruler_id)
	) STRICT;
	INSERT INTO westgate_observations(world_id, ruler_id, revision, events)
	SELECT world_id, ruler_id, revision, recent_events FROM westgate_encounters
	WHERE json_array_length(CAST(recent_events AS TEXT)) > 0;
`

var errFutureObservation = errors.New("cursor is newer than this scene; call get_scene and resume from its revision")

func recordObservation(ctx context.Context, tx *sql.Tx, scope world.Scope, revision int64, events []expedition.Event) error {
	if len(events) == 0 {
		return nil
	}
	payload, err := json.Marshal(events)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO westgate_observations(world_id, ruler_id, revision, events) VALUES (?, ?, ?, ?)`,
		scope.WorldID, scope.RulerID, revision, payload)
	return err
}

func (s *store) observations(ctx context.Context, scope world.Scope, cursor int64, limit int) (world.ObservedEvents, error) {
	if cursor < 0 || limit < 0 || limit > 100 {
		return world.ObservedEvents{}, errInput
	}
	if limit == 0 {
		limit = 25
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ObservedEvents{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.ObservedEvents{}, err
	}
	out := world.ObservedEvents{Site: world.WestgateSite, Batches: []world.EventBatch{}}
	current, err := loadWestgate(ctx, tx, scope)
	if err != nil {
		return world.ObservedEvents{}, err
	}
	out.Revision = current.revision
	if cursor > out.Revision {
		return world.ObservedEvents{}, errFutureObservation
	}

	var rows *sql.Rows
	if len(current.state.Participants) > 0 {
		rows, err = tx.QueryContext(ctx, `
			SELECT revision, events FROM westgate_shared_observations
			WHERE world_id = ? AND leader = ? AND cycle = ? AND viewer = ? AND revision > ?
			ORDER BY revision LIMIT ?`, scope.WorldID, current.leader, current.cycle, scope.RulerID, cursor, limit+1)
	} else {
		rows, err = tx.QueryContext(ctx, `
			SELECT revision, events FROM westgate_observations
			WHERE world_id = ? AND ruler_id = ? AND revision > ?
			ORDER BY revision LIMIT ?`, scope.WorldID, scope.RulerID, cursor, limit+1)
	}
	if err != nil {
		return world.ObservedEvents{}, err
	}
	defer rows.Close()
	out.Next = out.Revision
	for rows.Next() {
		if len(out.Batches) == limit {
			out.More = true
			out.Next = out.Batches[limit-1].Revision
			break
		}
		var part world.EventBatch
		var payload []byte
		if err := rows.Scan(&part.Revision, &payload); err != nil {
			return world.ObservedEvents{}, err
		}
		var events []expedition.Event
		if err := json.Unmarshal(payload, &events); err != nil {
			return world.ObservedEvents{}, err
		}
		for i, event := range events {
			part.Events = append(part.Events, world.ObservedEvent{
				ID: fmt.Sprintf("%d:%d", part.Revision, i+1), Event: event,
			})
		}
		out.Batches = append(out.Batches, part)
	}
	if err := rows.Err(); err != nil {
		return world.ObservedEvents{}, err
	}
	if err := rows.Close(); err != nil {
		return world.ObservedEvents{}, err
	}
	return out, tx.Commit()
}

func observedMap(scene world.WestgateScene, from, to *expedition.Point) (world.ObservedMap, error) {
	if scene.Revision == 0 {
		return world.ObservedMap{}, errWestgateMissing
	}
	first, last := expedition.Point{X: 1, Y: 1}, expedition.Point{X: expedition.Width, Y: expedition.Height}
	if from != nil {
		first = *from
	}
	if to != nil {
		last = *to
	}
	if first.X < 1 || first.Y < 1 || last.X > expedition.Width || last.Y > expedition.Height || first.X > last.X || first.Y > last.Y {
		return world.ObservedMap{}, errInput
	}
	visible := make([][]expedition.Tile, 0, last.Y-first.Y+1)
	for _, row := range scene.Tiles[first.Y-1 : last.Y] {
		visible = append(visible, row[first.X-1:last.X])
	}
	return world.ObservedMap{Site: world.WestgateSite, Revision: scene.Revision, Origin: first, Tiles: visible}, nil
}
