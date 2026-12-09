package worker

import (
	"context"
	"database/sql"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func dungeonMovement(ctx context.Context, tx *sql.Tx, scope world.Scope, cost int) (world.Snapshot, error) {
	player, err := readSnapshot(ctx, tx, scope)
	if err == nil && cost > player.RemainingMovement {
		err = errWestgateNoMovement
	}
	return player, err
}

func explorationMovement(state expedition.State, order expedition.Command) (int, error) {
	if state.Exploration == nil {
		return 0, nil
	}
	switch order.Kind {
	case expedition.Move:
		step, err := expedition.PreviewMove(state, order.At)
		return step.Cost, err
	case expedition.OpenDoor, expedition.DisarmTrap:
		return 1, nil
	default:
		return 0, nil
	}
}

func applyWestgateOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, state expedition.State, order expedition.Command) (expedition.State, []expedition.Event, error) {
	cost, err := explorationMovement(state, order)
	if err != nil {
		return state, nil, err
	}
	if cost > 0 {
		player, err := dungeonMovement(ctx, tx, scope, cost)
		if err != nil {
			return state, nil, err
		}
		if err := spendTravel(ctx, tx, &player, cost); err != nil {
			return state, nil, err
		}
	}
	return expedition.Apply(state, order)
}
