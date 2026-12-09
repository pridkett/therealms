package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math"

	"github.com/pridkett/therealms/world"
)

var errSession = errors.New("session is missing, closed or does not match the requested scope")

func (s *store) startSession(ctx context.Context, ruler world.RulerRef) (world.Scope, error) {
	if ruler.WorldID != s.worldID {
		return world.Scope{}, errWorld
	}
	if !validID.MatchString(ruler.OwnerID) || !validID.MatchString(ruler.RulerID) {
		return world.Scope{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Scope{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.Scope{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rulers (world_id, ruler_id, owner_id) VALUES (?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO NOTHING`,
		ruler.WorldID, ruler.RulerID, ruler.OwnerID); err != nil {
		return world.Scope{}, err
	}
	var owner string
	if err := tx.QueryRowContext(ctx, "SELECT owner_id FROM rulers WHERE world_id = ? AND ruler_id = ?",
		ruler.WorldID, ruler.RulerID).Scan(&owner); err != nil {
		return world.Scope{}, err
	}
	if owner != ruler.OwnerID {
		return world.Scope{}, errOwner
	}
	scope := world.Scope{
		WorldID: ruler.WorldID, OwnerID: ruler.OwnerID, RulerID: ruler.RulerID,
		SessionID: rand.Text(), BoardDay: calendar.BoardDay,
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (world_id, session_id, ruler_id, board_day, started_ns)
		VALUES (?, ?, ?, ?, ?)`, scope.WorldID, scope.SessionID, scope.RulerID,
		scope.BoardDay, calendar.CampaignTime.UnixNano()); err != nil {
		return world.Scope{}, err
	}
	return scope, tx.Commit()
}

func (s *store) resolveSession(ctx context.Context, tx *sql.Tx, scope *world.Scope, requireActive bool) error {
	if scope.WorldID != s.worldID {
		return errWorld
	}
	if scope.SessionID == "" {
		return errSession
	}
	var owner, ruler, boardDay string
	var ended sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT r.owner_id, s.ruler_id, s.board_day, s.ended_ns
		FROM sessions s JOIN rulers r ON (r.world_id, r.ruler_id) = (s.world_id, s.ruler_id)
		WHERE s.world_id = ? AND s.session_id = ?`, scope.WorldID, scope.SessionID).
		Scan(&owner, &ruler, &boardDay, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return errSession
	}
	if err != nil {
		return err
	}
	if owner != scope.OwnerID {
		return errOwner
	}
	if ruler != scope.RulerID || (scope.BoardDay != "" && scope.BoardDay != boardDay) || (requireActive && ended.Valid) {
		return errSession
	}
	scope.BoardDay = boardDay
	return nil
}

func (s *store) endSession(ctx context.Context, scope world.Scope) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return err
	}
	if err := s.resolveSession(ctx, tx, &scope, false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET ended_ns = COALESCE(ended_ns, ?) WHERE world_id = ? AND session_id = ?`,
		calendar.CampaignTime.UnixNano(), scope.WorldID, scope.SessionID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) advanceExpedition(ctx context.Context, command world.AdvanceExpedition) (world.Receipt, error) {
	if command.Seconds < 1 || command.ExpectedRevision < 0 {
		return world.Receipt{}, errInput
	}
	return s.commitCommand(ctx, command.Scope, command.CommandID, command, func(tx *sql.Tx, receipt *world.Receipt) error {
		snapshot := &receipt.Snapshot
		if snapshot.ExpeditionRevision != command.ExpectedRevision {
			receipt.Outcome = world.RevisionConflict
			return nil
		}
		if command.Seconds > math.MaxInt64-snapshot.ExpeditionSeconds {
			return errInput
		}
		receipt.Outcome = world.ExpeditionAdvanced
		snapshot.ExpeditionRevision++
		snapshot.ExpeditionSeconds += command.Seconds
		_, err := tx.ExecContext(ctx, `
			INSERT INTO expedition_time (world_id, ruler_id, revision, seconds) VALUES (?, ?, ?, ?)
			ON CONFLICT(world_id, ruler_id) DO UPDATE SET revision = excluded.revision, seconds = excluded.seconds`,
			snapshot.WorldID, snapshot.RulerID, snapshot.ExpeditionRevision, snapshot.ExpeditionSeconds)
		return err
	})
}
