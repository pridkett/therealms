package worker

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func sharedBattleControl(ctx context.Context, tx *sql.Tx, worldID string, scene savedWestgate) (string, string, battleTurnClock, error) {
	original, _ := scene.state.ActiveController()
	turn, err := loadBattleTurnClock(ctx, tx, worldID, scene)
	if err != nil {
		return "", "", turn, err
	}
	if turn.revision == scene.revision && turn.actor == scene.state.Active && turn.controller != "" {
		return original, turn.controller, turn, nil
	}
	return original, original, battleTurnClock{}, nil
}

func authorizeSharedBattle(ctx context.Context, tx *sql.Tx, scope world.Scope, scene savedWestgate) (string, error) {
	original, controller, _, err := sharedBattleControl(ctx, tx, scope.WorldID, scene)
	if err != nil {
		return "", err
	}
	if original == "" || scope.RulerID != controller {
		return "", fmt.Errorf("%w: only the ruler controlling the active figure can give that order", expedition.ErrIllegal)
	}
	return original, nil
}

func decorateBattleDeadlines(ctx context.Context, tx *sql.Tx, scope world.Scope, saved savedWestgate, at time.Time, view *world.WestgateScene) error {
	if len(saved.state.Participants) == 0 || view.Result != nil || view.Revision == 0 {
		return nil
	}
	original, controller, turn, err := sharedBattleControl(ctx, tx, scope.WorldID, saved)
	if err != nil {
		return err
	}
	view.ActiveController = controller
	if scope.RulerID != controller {
		view.Actions = nil
	} else if controller != original {
		view.Actions = expedition.ActionsFor(saved.state, original)
	}
	deadlines := &world.BattleDeadlines{}
	if original != controller {
		deadlines.ActingFor = original
	}
	if !turn.due.IsZero() {
		deadlines.DecisionBy = &turn.due
		deadlines.DecisionSeconds = secondsUntil(at, turn.due)
		deadlines.Warn = turn.due.Sub(at) <= battleDecisionWarning
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT member, lost_ns, grace_ns FROM westgate_battle_members
		WHERE world_id = ? AND leader = ? AND cycle = ? AND lost_ns > 0 ORDER BY member`,
		scope.WorldID, saved.leader, saved.cycle)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var deadline world.ReconnectDeadline
		var lost, grace int64
		if err := rows.Scan(&deadline.RulerID, &lost, &grace); err != nil {
			return err
		}
		deadline.Seconds = secondsUntil(at, time.Unix(0, lost+grace))
		deadlines.Reconnect = append(deadlines.Reconnect, deadline)
	}
	view.BattleDeadlines = deadlines
	return rows.Err()
}

func secondsUntil(now, due time.Time) int64 {
	if !due.After(now) {
		return 0
	}
	return int64((due.Sub(now) + time.Second - 1) / time.Second)
}
