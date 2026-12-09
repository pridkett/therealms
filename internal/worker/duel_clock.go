package worker

import (
	"context"
	"database/sql"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func duelMemberPresence(ctx context.Context, tx *sql.Tx, member world.Scope, id string, now time.Time) (battleMemberClock, error) {
	out := battleMemberClock{scope: member}
	var lost int64
	err := tx.QueryRowContext(ctx, `SELECT grace_ns,lost_ns FROM duel_presence
		WHERE world_id=? AND duel_id=? AND ruler_id=?`, member.WorldID, id, member.RulerID).Scan(&out.grace, &lost)
	if err != nil {
		return out, err
	}
	var ended sql.NullInt64
	out.online, ended, err = rulerBattlePresence(ctx, tx, member, now)
	if err != nil {
		return out, err
	}
	grace, loss := remainingBattleGrace(now, out.online, ended, out.grace, lost)
	if grace != out.grace || loss != lost {
		if _, err := tx.ExecContext(ctx, `UPDATE duel_presence SET grace_ns=?,lost_ns=?
			WHERE world_id=? AND duel_id=? AND ruler_id=?`, int64(grace), loss, member.WorldID, id, member.RulerID); err != nil {
			return out, err
		}
	}
	out.grace = grace
	if loss != 0 {
		out.lost = time.Unix(0, loss).UTC()
	}
	return out, nil
}

func duelReconnectClocks(ctx context.Context, tx *sql.Tx, worldID, id string, now time.Time) ([]world.ReconnectDeadline, error) {
	rows, err := tx.QueryContext(ctx, `SELECT ruler_id,lost_ns+grace_ns FROM duel_presence
		WHERE world_id=? AND duel_id=? AND lost_ns>0 ORDER BY ruler_id`, worldID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pending []world.ReconnectDeadline
	for rows.Next() {
		var deadline world.ReconnectDeadline
		var due int64
		if err := rows.Scan(&deadline.RulerID, &due); err != nil {
			return nil, err
		}
		deadline.Seconds = secondsUntil(now, time.Unix(0, due))
		pending = append(pending, deadline)
	}
	return pending, rows.Err()
}

func (s *store) advanceDuelClocks(ctx context.Context, tx *sql.Tx, now time.Time) error {
	duels, err := duelRows(ctx, tx, `SELECT document,due_ns FROM party_duels WHERE world_id=? AND status='live' ORDER BY rowid`, s.worldID)
	if err != nil {
		return err
	}
	for _, d := range duels {
		if err := s.advanceDuelClock(ctx, tx, d, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) advanceDuelClock(ctx context.Context, tx *sql.Tx, d savedDuel, now time.Time) error {
	var players [2]battleMemberClock
	for i, party := range d.Parties {
		var err error
		players[i], err = duelMemberPresence(ctx, tx, duelScope(s.worldID, party.Profile.Ruler.ID), d.ID, now)
		if err != nil {
			return err
		}
	}
	absentExpired := func(i int) bool {
		return !players[i].online && !now.Before(players[i].reconnectBy())
	}
	active, _ := d.Battle.ActiveController()
	var loser string
	var draw, idle bool
	switch {
	case absentExpired(0) && absentExpired(1):
		draw = true
	case absentExpired(0) && players[1].online:
		loser = players[0].scope.RulerID
	case absentExpired(1) && players[0].online:
		loser = players[1].scope.RulerID
	case active == players[0].scope.RulerID && !players[0].online ||
		active == players[1].scope.RulerID && !players[1].online:
		if !d.Due.IsZero() {
			d.Due = time.Time{}
			return d.save(ctx, tx, s.worldID)
		}
		return nil
	case !players[0].online && !players[1].online:
		return nil
	case d.Due.IsZero():
		d.Due = now.Add(s.decisionWindow())
		return d.save(ctx, tx, s.worldID)
	case !now.Before(d.Due):
		current := duelScope(s.worldID, active)
		if err := endBattleSession(ctx, tx, current, d.Due); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE duel_presence SET lost_ns=?,grace_ns=0
			WHERE world_id=? AND duel_id=? AND ruler_id=?`, d.Due.UnixNano(), s.worldID, d.ID, active); err != nil {
			return err
		}
		if !players[0].online || !players[1].online {
			d.Due = time.Time{}
			return d.save(ctx, tx, s.worldID)
		}
		loser, idle = active, true
	default:
		return nil
	}

	var next expedition.State
	var events []expedition.Event
	var err error
	if draw {
		next, events, err = expedition.DrawDuel(d.Battle)
	} else {
		next, events, err = expedition.YieldDuel(d.Battle, loser)
		if next.Result != nil {
			next.Result.Duel.Reason = "disconnected"
			if idle {
				next.Result.Duel.Reason = "decision_timeout"
			}
		}
	}
	if err != nil {
		return err
	}
	d.Revision++
	if err := s.applyDuel(ctx, tx, s.worldID, &d, next, events, now); err != nil {
		return err
	}
	return d.save(ctx, tx, s.worldID)
}
