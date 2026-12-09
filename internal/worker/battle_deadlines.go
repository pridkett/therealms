package worker

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (s *store) advanceBattleDeadlines(ctx context.Context, tx *sql.Tx, now world.Calendar) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT ruler_id FROM westgate_encounters WHERE world_id = ?
		AND json_type(CAST(state AS TEXT), '$.result') IS NOT 'object' ORDER BY ruler_id`, s.worldID)
	if err != nil {
		return err
	}
	var leaders []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		leaders = append(leaders, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, leader := range leaders {
		scene, err := loadWestgate(ctx, tx, world.Scope{WorldID: s.worldID, RulerID: leader})
		if err != nil {
			return err
		}
		if scene.leader != leader || scene.revision == 0 || scene.cycle != scene.site.cycle || scene.state.Result != nil {
			continue
		}
		if err := s.advanceBattle(ctx, tx, scene, now); err != nil {
			return err
		}
	}
	return heartbeatBattleService(ctx, tx, s.worldID, now.CampaignTime)
}

func (s *store) advanceBattle(ctx context.Context, tx *sql.Tx, scene savedWestgate, now world.Calendar) error {
	scopes, err := battleScopes(ctx, tx, s.worldID, scene)
	if err != nil {
		return err
	}
	members := make([]battleMemberClock, 0, len(scopes))
	for _, scope := range scopes {
		member, err := updateBattleMember(ctx, tx, scene, scope, now)
		if err != nil {
			return err
		}
		members = append(members, member)
	}
	if len(members) == 1 {
		member := members[0]
		if !member.online && member.scope.BoardDay < now.BoardDay {
			next, events := expedition.Abandon(scene.state, "The disconnected expedition expired at the board-day deadline.")
			return s.settleBattleDeadline(ctx, tx, scene, []world.Scope{member.scope}, next, events)
		}
		return nil
	}
	if len(members) == 0 {
		return nil
	}
	at := now.CampaignTime
	everyoneGone := !slices.ContainsFunc(members, func(member battleMemberClock) bool {
		onField := slices.ContainsFunc(scene.state.Actors, func(actor expedition.Actor) bool {
			return actor.RulerID == member.scope.RulerID && !actor.Escaped && actor.Condition() == expedition.Conscious
		})
		return onField && (member.online || at.Before(member.reconnectBy()))
	})
	if everyoneGone {
		next, events := expedition.Abandon(scene.state, "Both companies exhausted their reconnect grace. The expedition closes without pending loot.")
		return s.settleBattleDeadline(ctx, tx, scene, battleMemberScopes(members), next, events)
	}
	actor, active := scene.state.ActiveController()
	if !active {
		return nil
	}
	i := slices.IndexFunc(members, func(member battleMemberClock) bool { return member.scope.RulerID == actor })
	if i < 0 {
		return errRosterLocked
	}
	member := members[i]
	clock, err := loadBattleTurnClock(ctx, tx, s.worldID, scene)
	if err != nil {
		return err
	}
	campsite, err := loadJointCamp(ctx, tx, s.worldID, scene)
	if err != nil {
		return err
	}
	switch campsite.state.Phase {
	case camp.Proposed, camp.Resting, camp.Paused:
		paused := true
		for _, company := range campsite.state.Companies {
			if company.Attendance == camp.Departed {
				continue
			}
			if slices.ContainsFunc(members, func(m battleMemberClock) bool {
				return m.scope.RulerID == company.RulerID && !m.online && !at.Before(m.reconnectBy())
			}) {
				paused = false
				break
			}
		}
		if paused {
			return battleTurnClock{revision: scene.revision, actor: scene.state.Active}.save(ctx, tx, s.worldID, scene)
		}
		campsite.state.Phase = camp.Closed
		campsite.state.Last = camp.Event{Kind: "closed", Text: "The companies break camp when a controller's reconnect grace expires."}
		campsite.revision++
		if err := campsite.write(ctx, tx, s.worldID, scene); err != nil {
			return err
		}
	}
	controller := actor
	if !member.online {
		if at.Before(member.reconnectBy()) {
			return battleTurnClock{revision: scene.revision, actor: scene.state.Active}.save(ctx, tx, s.worldID, scene)
		}
		controller, err = alliedBattleDelegate(ctx, tx, member, members, at)
		if err != nil {
			return err
		}
		if controller == "" {
			return s.retreatExpiredController(ctx, tx, scene, members, actor)
		}
	}
	if clock.revision != scene.revision || clock.actor != scene.state.Active || clock.controller != controller || clock.due.IsZero() {
		clock = battleTurnClock{revision: scene.revision, actor: scene.state.Active, controller: controller, due: at.Add(s.decisionWindow())}
		return clock.save(ctx, tx, s.worldID, scene)
	}
	if at.Before(clock.due) {
		return nil
	}
	if member.online {
		if err := exhaustDecisionGrace(ctx, tx, scene, member.scope, clock.due); err != nil {
			return err
		}
		member.online, member.lost, member.grace = false, clock.due, 0
		delegate, err := alliedBattleDelegate(ctx, tx, member, members, at)
		if err != nil {
			return err
		}
		if delegate != "" {
			clock.controller, clock.due = delegate, at.Add(s.decisionWindow())
			return clock.save(ctx, tx, s.worldID, scene)
		}
	}
	return s.retreatExpiredController(ctx, tx, scene, members, actor)
}

func battleMemberScopes(members []battleMemberClock) []world.Scope {
	out := make([]world.Scope, 0, len(members))
	for _, member := range members {
		out = append(out, member.scope)
	}
	return out
}

func exhaustDecisionGrace(ctx context.Context, tx *sql.Tx, scene savedWestgate, scope world.Scope, due time.Time) error {
	if err := endBattleSession(ctx, tx, scope, due); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE westgate_battle_members SET lost_ns = ?, grace_ns = 0 WHERE world_id = ? AND leader = ? AND cycle = ? AND member = ?`,
		due.UnixNano(), scope.WorldID, scene.leader, scene.cycle, scope.RulerID)
	return err
}

func endBattleSession(ctx context.Context, tx *sql.Tx, scope world.Scope, due time.Time) error {
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET ended_ns = ? WHERE world_id = ? AND ruler_id = ? AND ended_ns IS NULL",
		due.UnixNano(), scope.WorldID, scope.RulerID); err != nil {
		return err
	}
	return clearRendezvousOnLogout(ctx, tx, scope)
}

func (s *store) retreatExpiredController(ctx context.Context, tx *sql.Tx, scene savedWestgate, members []battleMemberClock, rulerID string) error {
	next, events, err := expedition.FightingRetreat(scene.state, rulerID)
	if err != nil {
		return err
	}
	return s.settleBattleDeadline(ctx, tx, scene, battleMemberScopes(members), next, events)
}

func (s *store) settleBattleDeadline(ctx context.Context, tx *sql.Tx, scene savedWestgate, members []world.Scope, next expedition.State, events []expedition.Event) error {
	leader := members[0]
	previous := scene.state
	if err := discardAbandonedProperty(ctx, tx, leader.WorldID, scene.cycle, previous, next); err != nil {
		return err
	}
	if err := claimSiteProperty(ctx, tx, leader, scene.site, previous, &next); err != nil {
		return err
	}
	firstFreight := !scene.site.freight && next.Result != nil && next.Result.FreightReady
	var err error
	scene.site, err = writeSiteAction(ctx, tx, leader, scene.site, next)
	if err != nil {
		return err
	}
	scene.state, scene.revision = next, scene.revision+1
	scene.recent = append(scene.recent, events...)
	scene.recent = slices.Clone(scene.recent[max(0, len(scene.recent)-24):])
	if len(next.Participants) > 0 {
		scene.recent = nil
	}
	// Save the settled scene before running campaign mail hooks that can catch up
	// the clock within this transaction.
	if err := scene.save(ctx, tx, leader); err != nil {
		return err
	}
	if next.Result != nil {
		if len(next.Participants) > 0 {
			if err := s.settleSharedWestgate(ctx, tx, scene.cycle, firstFreight, members, next); err != nil {
				return err
			}
		} else if err := s.settleWestgateMission(ctx, tx, scene.cycle, *next.Result, firstFreight,
			westgateContribution{scope: leader, awards: next.Result.Awards}); err != nil {
			return err
		}
		if err := scene.save(ctx, tx, leader); err != nil {
			return err
		}
	}
	for _, member := range members {
		if err := saveCompanyConsequences(ctx, tx, member, previous, next); err != nil {
			return err
		}
	}
	if next.Result != nil && next.Result.Outcome == expedition.Abandoned {
		for _, member := range members {
			location, err := loadLocation(ctx, tx, member)
			if err != nil {
				return err
			}
			if location.Interior == world.WestgateSite {
				if _, err := saveLocation(ctx, tx, member, location, travel.PumpHouse, ""); err != nil {
					return err
				}
			}
		}
	} else if len(next.Participants) > 0 {
		if err := saveSharedWestgateLocations(ctx, tx, members, next, false); err != nil {
			return err
		}
	}
	return recordWestgateObservations(ctx, tx, leader, scene, events)
}

func discardAbandonedProperty(ctx context.Context, tx *sql.Tx, worldID string, cycle int64, before, next expedition.State) error {
	for _, claims := range [][3]string{
		{"millwright-hook", before.LockerHolder, next.LockerHolder},
		{"reed-sling", before.SlingHolder, next.SlingHolder},
	} {
		if claims[1] == "" || claims[2] != "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM westgate_property WHERE world_id = ? AND cycle = ? AND item = ? AND holder = ? AND recovered = 0`,
			worldID, cycle, claims[0], claims[1]); err != nil {
			return err
		}
	}
	return nil
}
