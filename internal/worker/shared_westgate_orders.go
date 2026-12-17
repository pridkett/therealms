package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/camp"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (s *store) orderSharedWestgate(ctx context.Context, tx *sql.Tx, scope world.Scope, current savedWestgate, req world.WestgateOrder) (world.WestgateReceipt, error) {
	rest, err := loadJointCamp(ctx, tx, scope.WorldID, current)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	switch rest.state.Phase {
	case camp.Proposed, camp.Resting, camp.Paused:
		return world.WestgateReceipt{}, fmt.Errorf("%w: break the shared camp before giving a battle order", camp.ErrAction)
	}
	controller, err := authorizeSharedBattle(ctx, tx, scope, current)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	before := current.state
	next, events, err := expedition.ApplyFor(current.state, controller, req.Order)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	if controller != scope.RulerID {
		delegate, err := contact(ctx, tx, scope.WorldID, scope.RulerID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		events = append([]expedition.Event{{
			Kind: "relief_order", Actor: current.state.Active, Text: delegate.Name + " issues an appointed relief order.",
		}}, events...)
	}
	members, err := westgateMemberScopes(ctx, tx, scope.WorldID, current.leader, current.cycle)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	if !slices.EqualFunc(members, current.state.Participants, func(scope world.Scope, member expedition.Participant) bool {
		return scope.RulerID == member.RulerID
	}) {
		return world.WestgateReceipt{}, errRosterLocked
	}
	if err := claimSiteProperty(ctx, tx, scope, current.site, current.state, &next); err != nil {
		return world.WestgateReceipt{}, err
	}
	firstFreight := !current.site.freight && next.Result != nil && next.Result.FreightReady
	current.site, err = writeSiteAction(ctx, tx, scope, current.site, next)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	if next.Result != nil {
		if err := s.settleSharedWestgate(ctx, tx, current.cycle, firstFreight, members, next); err != nil {
			return world.WestgateReceipt{}, err
		}
	}
	for _, member := range members {
		if err := saveCompanyConsequences(ctx, tx, member, current.state, next); err != nil {
			return world.WestgateReceipt{}, err
		}
	}
	if err := saveSharedWestgateLocations(ctx, tx, members, next, false); err != nil {
		return world.WestgateReceipt{}, err
	}

	current.state, current.revision = next, current.revision+1
	current.recent = nil
	if err := current.save(ctx, tx, scope); err != nil {
		return world.WestgateReceipt{}, err
	}
	if err := recordWestgateObservations(ctx, tx, scope, current, events); err != nil {
		return world.WestgateReceipt{}, err
	}
	current.recent, err = sharedWestgateRecent(ctx, tx, scope.WorldID, current)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	player, err := readSnapshot(ctx, tx, scope)
	if err != nil {
		return world.WestgateReceipt{}, err
	}
	view := current.projection(player.RemainingMovement)
	if continuing, active := next.ActiveController(); active && continuing == controller && scope.RulerID != controller {
		view.ActiveController = scope.RulerID
		view.Actions = expedition.ActionsFor(next, controller)
		view.BattleDeadlines = &world.BattleDeadlines{ActingFor: controller}
	}
	return encounterReceipt(req.CommandID, before, current.viewer, view, next.VisibleEventsFor(scope.RulerID, events)), nil
}

func (s *store) settleSharedWestgate(ctx context.Context, tx *sql.Tx, cycle int64, firstFreight bool, members []world.Scope, state expedition.State) error {
	parties := make([]westgateContribution, len(members))
	indexes := make([][]int, len(members))
	for i, member := range members {
		parties[i].scope = member
		for j, award := range state.Result.Awards {
			actor, found := state.Actor(award.Actor)
			if found && actor.RulerID == member.RulerID {
				parties[i].awards = append(parties[i].awards, award)
				indexes[i] = append(indexes[i], j)
			}
		}
	}
	if err := s.settleWestgateMission(ctx, tx, cycle, *state.Result, firstFreight, parties...); err != nil {
		return err
	}
	for i, party := range parties {
		for j, source := range indexes[i] {
			state.Result.Awards[source] = party.awards[j]
		}
	}
	return nil
}
