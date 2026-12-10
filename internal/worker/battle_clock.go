package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pridkett/therealms/world"
)

const (
	battlePresenceTimeout = 2 * time.Minute
	battleReconnectGrace  = 2 * time.Minute
	battleDecisionTimeout = 3 * time.Minute
	battleDecisionWarning = time.Minute
)

const battleClockMigration = `
	ALTER TABLE sessions ADD COLUMN presence_ns INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE sessions ADD COLUMN presence_required INTEGER NOT NULL DEFAULT 0 CHECK (presence_required IN (0, 1));
	UPDATE sessions SET presence_ns = started_ns, presence_required = (controller_grant <> '') WHERE ended_ns IS NULL;
	CREATE TABLE westgate_relief_preferences (
		world_id TEXT NOT NULL, member TEXT NOT NULL, delegate TEXT NOT NULL,
		PRIMARY KEY (world_id, member),
		FOREIGN KEY (world_id, member) REFERENCES rulers(world_id, ruler_id),
		FOREIGN KEY (world_id, delegate) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE westgate_battle_members (
		world_id TEXT NOT NULL, leader TEXT NOT NULL, cycle INTEGER NOT NULL,
		member TEXT NOT NULL, board_day TEXT NOT NULL,
		grace_ns INTEGER NOT NULL CHECK (grace_ns >= 0),
		lost_ns INTEGER NOT NULL DEFAULT 0, delegate TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (world_id, leader, cycle, member),
		FOREIGN KEY (world_id, leader) REFERENCES westgate_encounters(world_id, ruler_id),
		FOREIGN KEY (world_id, member) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE westgate_battle_turns (
		world_id TEXT NOT NULL, leader TEXT NOT NULL, cycle INTEGER NOT NULL,
		revision INTEGER NOT NULL, actor TEXT NOT NULL, controller TEXT NOT NULL, due_ns INTEGER NOT NULL,
		PRIMARY KEY (world_id, leader, cycle),
		FOREIGN KEY (world_id, leader) REFERENCES westgate_encounters(world_id, ruler_id)
	) STRICT;
	CREATE TABLE westgate_worker_clock (
		world_id TEXT PRIMARY KEY REFERENCES world(id), heartbeat_ns INTEGER NOT NULL
	) STRICT;
`

type battleMemberClock struct {
	scope    world.Scope
	grace    time.Duration
	lost     time.Time
	online   bool
	delegate string
}

func (m battleMemberClock) reconnectBy() time.Time {
	if m.lost.IsZero() {
		return time.Time{}
	}
	return m.lost.Add(m.grace)
}

type battleTurnClock struct {
	revision   int64
	actor      string
	controller string
	due        time.Time
}

func loadBattleTurnClock(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) (battleTurnClock, error) {
	var clock battleTurnClock
	var due int64
	err := tx.QueryRowContext(ctx, `
		SELECT revision, actor, controller, due_ns FROM westgate_battle_turns WHERE world_id = ? AND leader = ? AND cycle = ?`,
		worldID, scene.leader, scene.cycle).Scan(&clock.revision, &clock.actor, &clock.controller, &due)
	if errors.Is(err, sql.ErrNoRows) {
		return clock, nil
	}
	if due != 0 {
		clock.due = time.Unix(0, due).UTC()
	}
	return clock, err
}

func (clock battleTurnClock) save(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) error {
	due := int64(0)
	if !clock.due.IsZero() {
		due = clock.due.UnixNano()
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO westgate_battle_turns (world_id,leader,cycle,revision,actor,controller,due_ns)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(world_id,leader,cycle) DO UPDATE SET
			revision=excluded.revision, actor=excluded.actor, controller=excluded.controller, due_ns=excluded.due_ns`,
		worldID, scene.leader, scene.cycle, clock.revision, clock.actor, clock.controller, due)
	return err
}

func heartbeatBattleService(ctx context.Context, tx *sql.Tx, worldID string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO westgate_worker_clock (world_id,heartbeat_ns) VALUES (?,?)
		ON CONFLICT(world_id) DO UPDATE SET heartbeat_ns=MAX(heartbeat_ns, excluded.heartbeat_ns)`, worldID, now.UnixNano())
	return err
}

func (s *store) restoreBattleClocks(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	calendar, offset, err := s.loadCalendarState(ctx, tx)
	if err != nil {
		return err
	}
	now := s.clock.logicalTime(s.now(), offset)
	if now.Before(calendar.CampaignTime) {
		now = calendar.CampaignTime
	}
	var last int64
	err = tx.QueryRowContext(ctx, "SELECT heartbeat_ns FROM westgate_worker_clock WHERE world_id = ?", s.worldID).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if gap := now.UnixNano() - last; last > 0 && gap > 0 {
		for _, query := range []string{
			"UPDATE westgate_battle_turns SET due_ns = due_ns + ? WHERE world_id = ? AND due_ns > 0",
			"UPDATE westgate_battle_members SET lost_ns = lost_ns + ? WHERE world_id = ? AND lost_ns > 0",
			"UPDATE sessions SET presence_ns = presence_ns + ? WHERE world_id = ? AND ended_ns IS NULL AND presence_ns > 0",
			"UPDATE party_duels SET due_ns = due_ns + ? WHERE world_id = ? AND status = 'live' AND due_ns > 0",
			"UPDATE duel_presence SET lost_ns = lost_ns + ? WHERE world_id = ? AND lost_ns > 0 AND duel_id IN (SELECT id FROM party_duels WHERE world_id = duel_presence.world_id AND status = 'live')",
		} {
			if _, err := tx.ExecContext(ctx, query, gap, s.worldID); err != nil {
				return err
			}
		}
	}
	if err := heartbeatBattleService(ctx, tx, s.worldID, now); err != nil {
		return err
	}
	return tx.Commit()
}

func battleScopes(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) ([]world.Scope, error) {
	if len(scene.state.Participants) > 0 {
		return westgateMemberScopes(ctx, tx, worldID, scene.leader, scene.cycle)
	}
	scope := world.Scope{WorldID: worldID, RulerID: scene.leader}
	err := tx.QueryRowContext(ctx, "SELECT owner_id FROM rulers WHERE world_id = ? AND ruler_id = ?", worldID, scene.leader).Scan(&scope.OwnerID)
	return []world.Scope{scope}, err
}

func updateBattleMember(ctx context.Context, tx *sql.Tx, scene savedWestgate, member world.Scope, now world.Calendar) (battleMemberClock, error) {
	out := battleMemberClock{scope: member}
	if member.BoardDay == "" {
		member.BoardDay = now.BoardDay
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO westgate_battle_members (world_id,leader,cycle,member,board_day,grace_ns,delegate)
		VALUES (?,?,?,?,COALESCE((SELECT mission_day FROM westgate_pursuits
			WHERE world_id = ? AND ruler_id = ? AND site_cycle = ?), ?),?,COALESCE(
			(SELECT delegate FROM westgate_relief_preferences WHERE world_id = ? AND member = ?), ''))
		ON CONFLICT (world_id,leader,cycle,member) DO NOTHING`,
		member.WorldID, scene.leader, scene.cycle, member.RulerID,
		member.WorldID, member.RulerID, scene.cycle, member.BoardDay, int64(battleReconnectGrace), member.WorldID, member.RulerID)
	if err != nil {
		return out, err
	}
	var lost int64
	err = tx.QueryRowContext(ctx, `
		SELECT board_day, grace_ns, lost_ns, delegate FROM westgate_battle_members
		WHERE world_id = ? AND leader = ? AND cycle = ? AND member = ?`,
		member.WorldID, scene.leader, scene.cycle, member.RulerID).Scan(&out.scope.BoardDay, &out.grace, &lost, &out.delegate)
	if err != nil {
		return out, err
	}
	var ended sql.NullInt64
	out.online, ended, err = rulerBattlePresence(ctx, tx, member, now.CampaignTime)
	if err != nil {
		return out, err
	}
	previousGrace, previousLost := out.grace, lost
	out.grace, lost = remainingBattleGrace(now.CampaignTime, out.online, ended, out.grace, lost)
	if lost != 0 {
		out.lost = time.Unix(0, lost).UTC()
	}
	if previousGrace != out.grace || previousLost != lost {
		_, err = tx.ExecContext(ctx, `
			UPDATE westgate_battle_members SET grace_ns = ?, lost_ns = ?
			WHERE world_id = ? AND leader = ? AND cycle = ? AND member = ?`,
			int64(out.grace), lost, member.WorldID, scene.leader, scene.cycle, member.RulerID)
	}
	return out, err
}

func (s *store) decisionWindow() time.Duration {
	if s.battleDecisionWindow > 0 {
		return s.battleDecisionWindow
	}
	return battleDecisionTimeout
}

// rulerBattlePresence expires a dropped native or MCP controller at the last
// leased instant, even if the scheduler did not run exactly then.
func rulerBattlePresence(ctx context.Context, tx *sql.Tx, member world.Scope, now time.Time) (bool, sql.NullInt64, error) {
	var ended sql.NullInt64
	var session string
	var last int64
	var required bool
	err := tx.QueryRowContext(ctx, `
		SELECT session_id, presence_ns, ended_ns, presence_required FROM sessions WHERE world_id = ? AND ruler_id = ?
		ORDER BY started_ns DESC, rowid DESC LIMIT 1`, member.WorldID, member.RulerID).Scan(&session, &last, &ended, &required)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, ended, nil
	case err != nil:
		return false, ended, err
	case ended.Valid:
		return false, ended, nil
	case !required || now.Before(time.Unix(0, last).Add(battlePresenceTimeout)):
		return true, ended, nil
	}
	ended = sql.NullInt64{Int64: last + int64(battlePresenceTimeout), Valid: true}
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET ended_ns = ?, interrupted = 1 WHERE world_id = ? AND session_id = ? AND ended_ns IS NULL",
		ended.Int64, member.WorldID, session); err != nil {
		return false, ended, err
	}
	return false, ended, clearRendezvousOnLogout(ctx, tx, member)
}

func remainingBattleGrace(now time.Time, online bool, ended sql.NullInt64, grace time.Duration, lost int64) (time.Duration, int64) {
	switch {
	case online && lost != 0:
		grace = max(0, grace-now.Sub(time.Unix(0, lost)))
		lost = 0
	case !online && lost == 0:
		lost = now.UnixNano()
		if ended.Valid {
			lost = min(lost, ended.Int64)
		}
	}
	return grace, lost
}
