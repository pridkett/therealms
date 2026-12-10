package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pridkett/therealms/world"
)

const sessionResumeMigration = `
	ALTER TABLE sessions ADD COLUMN play_view TEXT NOT NULL DEFAULT '';
	ALTER TABLE sessions ADD COLUMN interrupted INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE sessions ADD COLUMN connected_ns INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX sessions_ruler_history ON sessions(world_id, ruler_id, started_ns DESC);
`

var (
	errTerminalController = errors.New("Your terminal session is active in this realm.")
	errMCPController      = errors.New("Your MCP agent is active in this realm.")
)

func activeAccountController(ctx context.Context, tx *sql.Tx, owner world.OwnerRef, calendar world.Calendar) (string, error) {
	var grant string
	err := tx.QueryRowContext(ctx, `
		SELECT s.controller_grant FROM rulers r JOIN sessions s USING (world_id, ruler_id)
		WHERE r.world_id = ? AND r.owner_id = ? AND s.ended_ns IS NULL
			AND s.presence_required = 1 AND s.presence_ns > ?
		ORDER BY s.started_ns DESC, s.rowid DESC LIMIT 1`,
		owner.WorldID, owner.OwnerID, calendar.CampaignTime.UnixNano()-int64(battlePresenceTimeout)).Scan(&grant)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", err
	case grant != "":
		return world.MCPController, nil
	default:
		return world.TerminalController, nil
	}
}

func previousPlay(ctx context.Context, tx *sql.Tx, scope world.Scope, calendar world.Calendar) (*world.SessionResume, error) {
	resume := &world.SessionResume{}
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(NULLIF(s.play_view, ''),
			CASE WHEN s.presence_required = 1 AND t.revision > 0 AND m.revision > 0 THEN 'overland' ELSE '' END),
			s.interrupted OR (s.ended_ns IS NULL AND s.presence_required = 1 AND s.presence_ns <= ?)
		FROM sessions s LEFT JOIN travel_locations t USING (world_id, ruler_id)
		LEFT JOIN movement m USING (world_id, ruler_id, board_day)
		WHERE s.world_id = ? AND s.ruler_id = ? AND s.board_day = ?
		ORDER BY s.started_ns DESC, s.rowid DESC LIMIT 1`,
		calendar.CampaignTime.UnixNano()-int64(battlePresenceTimeout), scope.WorldID, scope.RulerID, scope.BoardDay).
		Scan(&resume.View, &resume.Interrupted)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return resume, err
}

func accountActivity(ctx context.Context, tx *sql.Tx, owner world.OwnerRef, calendar world.Calendar) (world.RealmActivity, error) {
	var activity world.RealmActivity
	var err error
	activity.Controller, err = activeAccountController(ctx, tx, owner, calendar)
	if err != nil {
		return activity, err
	}
	var day, view string
	var connected int64
	err = tx.QueryRowContext(ctx, `
		SELECT s.board_day, COALESCE(NULLIF(s.play_view, ''),
			CASE WHEN s.presence_required = 1 AND t.revision > 0 AND m.revision > 0 THEN 'overland' ELSE '' END),
			COALESCE(NULLIF(s.connected_ns, 0), s.started_ns),
			s.interrupted OR (s.ended_ns IS NULL AND s.presence_required = 1 AND s.presence_ns <= ?),
			COALESCE(t.interior, '')
		FROM rulers r JOIN sessions s USING (world_id, ruler_id)
		LEFT JOIN travel_locations t USING (world_id, ruler_id)
		LEFT JOIN movement m ON (m.world_id, m.ruler_id, m.board_day) = (s.world_id, s.ruler_id, s.board_day)
		WHERE r.world_id = ? AND r.owner_id = ?
		ORDER BY s.started_ns DESC, s.rowid DESC LIMIT 1`,
		calendar.CampaignTime.UnixNano()-int64(battlePresenceTimeout), owner.WorldID, owner.OwnerID).
		Scan(&day, &view, &connected, &activity.Interrupted, &activity.Interior)
	if errors.Is(err, sql.ErrNoRows) {
		return activity, nil
	}
	if err != nil {
		return activity, err
	}
	activity.LastConnected = time.Unix(0, connected).UTC()
	activity.PlayedToday = day == calendar.BoardDay
	activity.Overland = activity.PlayedToday && (view == world.ViewOverland || view == world.ViewAmbushReport)
	return activity, nil
}

func (s *store) saveSessionView(ctx context.Context, checkpoint world.SessionCheckpoint) error {
	if checkpoint.View != world.ViewRuler && checkpoint.View != world.ViewOverland {
		return errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &checkpoint.Scope, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET play_view = ? WHERE world_id = ? AND session_id = ?`,
		checkpoint.View, checkpoint.WorldID, checkpoint.SessionID); err != nil {
		return err
	}
	return tx.Commit()
}
