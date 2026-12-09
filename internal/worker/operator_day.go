package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pridkett/therealms/world"
)

const operatorDayMigration = `
	ALTER TABLE board_calendar ADD COLUMN advance_days INTEGER NOT NULL DEFAULT 0 CHECK (advance_days >= 0);
	CREATE TABLE operator_day_receipts (
		world_id TEXT NOT NULL REFERENCES world(id),
		request_id TEXT NOT NULL,
		board_day TEXT NOT NULL,
		operation TEXT NOT NULL CHECK (operation IN ('reset', 'advance')),
		receipt BLOB NOT NULL,
		PRIMARY KEY (world_id, request_id)
	) STRICT;`

var errStaleBoardDay = errors.New("the board day has changed; reopen the setting and confirm again")

func (s *store) operatorDayRoutes(mux *http.ServeMux) {
	for _, operation := range []string{"reset", "advance"} {
		mux.HandleFunc("POST /v1/admin/day/"+operation, func(w http.ResponseWriter, r *http.Request) {
			var req world.OperatorDayRequest
			if err := decode(w, r, &req); err != nil {
				writeResponse(w, nil, err)
				return
			}
			calendar, err := s.changeOperatorDay(r.Context(), operation, req)
			if errors.Is(err, errStaleBoardDay) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(world.RemoteError{Code: "stale_board_day", Message: err.Error()})
				return
			}
			writeResponse(w, calendar, err)
		})
	}
}

func (s *store) changeOperatorDay(ctx context.Context, operation string, req world.OperatorDayRequest) (world.Calendar, error) {
	if req.WorldID != s.worldID {
		return world.Calendar{}, errWorld
	}
	if _, err := time.Parse(time.DateOnly, req.BoardDay); err != nil || !validID.MatchString(req.RequestID) {
		return world.Calendar{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Calendar{}, err
	}
	defer tx.Rollback()
	var savedDay, savedOperation string
	var receipt []byte
	err = tx.QueryRowContext(ctx, `
		SELECT board_day, operation, receipt FROM operator_day_receipts WHERE world_id = ? AND request_id = ?`,
		s.worldID, req.RequestID).Scan(&savedDay, &savedOperation, &receipt)
	if err == nil {
		if req.BoardDay != savedDay || operation != savedOperation {
			return world.Calendar{}, errCommandID
		}
		var calendar world.Calendar
		if err := json.Unmarshal(receipt, &calendar); err != nil {
			return world.Calendar{}, err
		}
		return calendar, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return world.Calendar{}, err
	}
	calendar, offset, err := s.loadCalendarState(ctx, tx)
	if err != nil {
		return world.Calendar{}, err
	}
	now := s.now().UTC()
	if req.BoardDay != calendar.BoardDay || !calendar.NextRollover.After(s.clock.logicalTime(now, offset)) {
		return world.Calendar{}, errStaleBoardDay
	}
	if operation == "reset" {
		err = s.resetDayMovement(ctx, tx, calendar.BoardDay)
	} else {
		calendar, err = s.advanceBoardDay(ctx, tx, calendar, now, offset+1)
	}
	if err != nil {
		return world.Calendar{}, err
	}
	receipt, err = json.Marshal(calendar)
	if err != nil {
		return world.Calendar{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO operator_day_receipts(world_id, request_id, board_day, operation, receipt) VALUES (?, ?, ?, ?, ?)`,
		s.worldID, req.RequestID, req.BoardDay, operation, receipt); err != nil {
		return world.Calendar{}, err
	}
	return calendar, tx.Commit()
}

func (s *store) resetDayMovement(ctx context.Context, tx *sql.Tx, day string) error {
	rules, err := rulesOn(ctx, tx, s.worldID, day)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO movement(world_id, ruler_id, board_day, revision, remaining)
		SELECT world_id, ruler_id, ?, 1, ? FROM rulers WHERE world_id = ? AND ruler_id NOT GLOB 'seat:*'
		ON CONFLICT(world_id, ruler_id, board_day) DO UPDATE SET
			revision = movement.revision + 1, remaining = MAX(movement.remaining, excluded.remaining)`,
		day, rules.Allowance(), s.worldID)
	return err
}

func (s *store) advanceBoardDay(ctx context.Context, tx *sql.Tx, calendar world.Calendar, now time.Time, offset int) (world.Calendar, error) {
	effective := s.clock.logicalTime(now, offset)
	if effective.Before(calendar.NextRollover) {
		// Keep the next logical day reachable even if the wall clock was set back.
		effective = calendar.NextRollover
	}
	day, err := time.Parse(time.DateOnly, calendar.BoardDay)
	if err != nil {
		return world.Calendar{}, err
	}
	if !validInstant(effective) || !validInstant(s.clock.atReset(day.AddDate(0, 0, 2))) {
		return world.Calendar{}, errInput
	}
	if _, err := tx.ExecContext(ctx, "UPDATE board_calendar SET advance_days = ? WHERE world_id = ?", offset, s.worldID); err != nil {
		return world.Calendar{}, err
	}
	return s.catchUpAt(ctx, tx, calendar, effective, offset)
}
