package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math"

	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

var errSession = errors.New("session is missing, closed or does not match the requested scope")

func (s *store) startSession(ctx context.Context, ruler world.RulerRef) (world.Scope, error) {
	start, err := s.openSession(ctx, ruler)
	return start.Scope, err
}

func (s *store) openSession(ctx context.Context, ruler world.RulerRef) (world.SessionStart, error) {
	if ruler.WorldID != s.worldID {
		return world.SessionStart{}, errWorld
	}
	if !validID.MatchString(ruler.OwnerID) || (ruler.RulerID != "" && !validID.MatchString(ruler.RulerID)) {
		return world.SessionStart{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.SessionStart{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.SessionStart{}, err
	}
	if ruler.RulerID == "" {
		ruler.RulerID, err = selectOnlyRuler(ctx, tx, ruler.WorldID, ruler.OwnerID)
		if err != nil {
			return world.SessionStart{}, err
		}
	} else {
		var owner string
		err := tx.QueryRowContext(ctx, "SELECT owner_id FROM rulers WHERE world_id = ? AND ruler_id = ?",
			ruler.WorldID, ruler.RulerID).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && owner != ruler.OwnerID) {
			return world.SessionStart{}, errOwner
		}
		if err != nil {
			return world.SessionStart{}, err
		}
	}
	if isCourtSeat(ruler.RulerID) {
		return world.SessionStart{}, errOwner
	}
	owner := world.OwnerRef{WorldID: ruler.WorldID, OwnerID: ruler.OwnerID}
	controller, err := activeAccountController(ctx, tx, owner, calendar)
	if err != nil {
		return world.SessionStart{}, err
	}
	switch controller {
	case world.TerminalController:
		return world.SessionStart{}, errTerminalController
	case world.MCPController:
		return world.SessionStart{}, errMCPController
	}
	resume, err := previousPlay(ctx, tx, world.Scope{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.RulerID, BoardDay: calendar.BoardDay}, calendar)
	if err != nil {
		return world.SessionStart{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET ended_ns = ?, interrupted = presence_required WHERE world_id = ? AND ruler_id = ? AND ended_ns IS NULL`,
		calendar.CampaignTime.UnixNano(), ruler.WorldID, ruler.RulerID); err != nil {
		return world.SessionStart{}, err
	}
	scope := world.Scope{
		WorldID: ruler.WorldID, OwnerID: ruler.OwnerID, RulerID: ruler.RulerID,
		SessionID: rand.Text(), BoardDay: calendar.BoardDay,
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (world_id, session_id, ruler_id, board_day, started_ns, controller_grant, presence_ns, presence_required, connected_ns, play_view)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, scope.WorldID, scope.SessionID, scope.RulerID,
		scope.BoardDay, calendar.CampaignTime.UnixNano(), ruler.ControllerGrant, calendar.CampaignTime.UnixNano(),
		ruler.PresenceLease || ruler.ControllerGrant != "", s.now().UnixNano(), resume.View); err != nil {
		return world.SessionStart{}, err
	}
	if entry := ruler.MailEntry; entry != nil && s.mail != nil {
		if ruler.OwnerID != world.BBSOwnerID(entry.BoardID, entry.PlayerID) {
			return world.SessionStart{}, errOwner
		}
		_, err := s.mail.FirstEntryTx(ctx, tx, world.MailAccount{
			WorldID: ruler.WorldID, OwnerID: ruler.OwnerID, BoardID: entry.BoardID, PlayerID: entry.PlayerID,
		}, entry.CopyToBBS)
		switch {
		case errors.Is(err, realmsmail.ErrWrongBoard):
			return world.SessionStart{}, errOwner
		case errors.Is(err, realmsmail.ErrInvalid):
			return world.SessionStart{}, errInput
		case err != nil:
			return world.SessionStart{}, err
		}
	}
	if *resume == (world.SessionResume{}) {
		resume = nil
	}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return world.SessionStart{}, err
	}
	start := world.SessionStart{Scope: scope, Resume: resume, Location: location}
	if supportedEncounterSite(location.Interior) {
		start.PendingEncounter = location.Interior
	}
	return start, tx.Commit()
}

func selectOnlyRuler(ctx context.Context, tx *sql.Tx, worldID, ownerID string) (string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT ruler_id FROM rulers WHERE world_id = ? AND owner_id = ? LIMIT 2", worldID, ownerID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", errNoRuler
	}
	var id string
	if err := rows.Scan(&id); err != nil {
		return "", err
	}
	if rows.Next() {
		return "", errSelectRuler
	}
	return id, rows.Err()
}

func (s *store) resolveSession(ctx context.Context, tx *sql.Tx, scope *world.Scope, requireActive bool) error {
	if scope.WorldID != s.worldID {
		return errWorld
	}
	if scope.SessionID == "" {
		return errSession
	}
	var owner, ruler, boardDay, grant string
	var ended sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT r.owner_id, s.ruler_id, s.board_day, s.ended_ns, s.controller_grant
		FROM sessions s JOIN rulers r ON (r.world_id, r.ruler_id) = (s.world_id, s.ruler_id)
		WHERE s.world_id = ? AND s.session_id = ?`, scope.WorldID, scope.SessionID).
		Scan(&owner, &ruler, &boardDay, &ended, &grant)
	if errors.Is(err, sql.ErrNoRows) {
		return errSession
	}
	if err != nil {
		return err
	}
	if owner != scope.OwnerID {
		return errOwner
	}
	if (scope.RulerID != "" && ruler != scope.RulerID) || grant != scope.ControllerGrant || (scope.BoardDay != "" && scope.BoardDay != boardDay) || (requireActive && ended.Valid) {
		return errSession
	}
	scope.RulerID, scope.BoardDay = ruler, boardDay
	if requireActive {
		result, err := tx.ExecContext(ctx, `UPDATE sessions SET presence_ns = MAX(presence_ns, ?,
			(SELECT campaign_time_ns FROM board_calendar WHERE world_id = sessions.world_id))
			WHERE world_id = ? AND session_id = ? AND (presence_required = 0 OR presence_ns >
				MAX(?, (SELECT campaign_time_ns FROM board_calendar WHERE world_id = sessions.world_id)) - ?)`,
			s.now().UnixNano(), scope.WorldID, scope.SessionID, s.now().UnixNano(), int64(battlePresenceTimeout))
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err == nil && updated == 0 {
			return errSession
		}
		return err
	}
	return nil
}

func (s *store) endSession(ctx context.Context, scope world.Scope) error {
	return s.leaveSession(ctx, world.SessionExit{Scope: scope})
}

func (s *store) leaveSession(ctx context.Context, exit world.SessionExit) error {
	scope := exit.Scope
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
	ended, err := tx.ExecContext(ctx, `
		UPDATE sessions SET ended_ns = ?, interrupted = ? WHERE world_id = ? AND session_id = ? AND ended_ns IS NULL`,
		calendar.CampaignTime.UnixNano(), exit.Interrupted, scope.WorldID, scope.SessionID)
	if err != nil {
		return err
	}
	number, err := ended.RowsAffected()
	if err != nil {
		return err
	}
	if number != 0 {
		if err := clearRendezvousOnLogout(ctx, tx, scope); err != nil {
			return err
		}
		if err := s.advanceBattleDeadlines(ctx, tx, calendar); err != nil {
			return err
		}
		if err := s.advanceDuelClocks(ctx, tx, calendar.CampaignTime); err != nil {
			return err
		}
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
		receipt.Outcome = world.ExpeditionAdvanced
		return recordExpeditionAdvance(ctx, tx, snapshot, command.Seconds)
	})
}

func recordExpeditionAdvance(ctx context.Context, tx *sql.Tx, snapshot *world.Snapshot, seconds int64) error {
	if seconds > math.MaxInt64-snapshot.ExpeditionSeconds {
		return errInput
	}
	snapshot.ExpeditionRevision++
	snapshot.ExpeditionSeconds += seconds
	_, err := tx.ExecContext(ctx, `
		INSERT INTO expedition_time (world_id, ruler_id, revision, seconds) VALUES (?, ?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO UPDATE SET revision = excluded.revision, seconds = excluded.seconds`,
		snapshot.WorldID, snapshot.RulerID, snapshot.ExpeditionRevision, snapshot.ExpeditionSeconds)
	return err
}
