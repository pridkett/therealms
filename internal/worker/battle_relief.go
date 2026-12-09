package worker

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/pridkett/therealms/world"
)

var errBattleRelief = errors.New("choose a ruler with whom you have an active personal pact")

func battlePactActive(ctx context.Context, tx *sql.Tx, worldID, first, second string) (bool, error) {
	var active bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM ruler_pacts WHERE world_id = ? AND a = ? AND b = ? AND status = 'active')`,
		worldID, min(first, second), max(first, second)).Scan(&active)
	return active, err
}

func (s *store) battleRelief(ctx context.Context, scope world.Scope) (world.ReliefCommander, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.ReliefCommander{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.ReliefCommander{}, err
	}
	var chosen world.PublicRuler
	err = tx.QueryRowContext(ctx, `
		SELECT p.delegate, r.display_name FROM westgate_relief_preferences p
		JOIN rulers r ON (r.world_id, r.ruler_id) = (p.world_id, p.delegate)
		WHERE p.world_id = ? AND p.member = ?`, scope.WorldID, scope.RulerID).Scan(&chosen.ID, &chosen.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return world.ReliefCommander{}, tx.Commit()
	}
	if err != nil {
		return world.ReliefCommander{}, err
	}
	return world.ReliefCommander{Ruler: &chosen}, tx.Commit()
}

func (s *store) setBattleRelief(ctx context.Context, req world.ReliefOrder) (world.ReliefCommander, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.ReliefCommander, error) {
			if req.Ruler == "" {
				_, err := tx.ExecContext(ctx, "DELETE FROM westgate_relief_preferences WHERE world_id = ? AND member = ?",
					scope.WorldID, scope.RulerID)
				return world.ReliefCommander{}, err
			}
			if !validID.MatchString(req.Ruler) || req.Ruler == scope.RulerID {
				return world.ReliefCommander{}, errBattleRelief
			}
			approved, err := battlePactActive(ctx, tx, scope.WorldID, scope.RulerID, req.Ruler)
			if err != nil {
				return world.ReliefCommander{}, err
			}
			if !approved {
				return world.ReliefCommander{}, errBattleRelief
			}
			member, err := contact(ctx, tx, scope.WorldID, req.Ruler)
			if err != nil {
				return world.ReliefCommander{}, err
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO westgate_relief_preferences (world_id,member,delegate) VALUES (?,?,?)
				ON CONFLICT (world_id,member) DO UPDATE SET delegate = excluded.delegate`, scope.WorldID, scope.RulerID, req.Ruler)
			return world.ReliefCommander{Ruler: &member}, err
		})
}

func alliedBattleDelegate(ctx context.Context, tx *sql.Tx, member battleMemberClock, members []battleMemberClock, at time.Time) (string, error) {
	if member.online || at.Before(member.reconnectBy()) ||
		!slices.ContainsFunc(members, func(candidate battleMemberClock) bool {
			return candidate.scope.RulerID == member.delegate && candidate.online
		}) {
		return "", nil
	}
	allowed, err := battlePactActive(ctx, tx, member.scope.WorldID, member.scope.RulerID, member.delegate)
	if !allowed || err != nil {
		return "", err
	}
	return member.delegate, nil
}
