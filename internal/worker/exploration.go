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

func applyWestgateOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, state expedition.State, order expedition.Command) (expedition.State, []expedition.Event, error) {
	if state.Exploration != nil && order.Kind == expedition.Move {
		step, err := expedition.PreviewMove(state, order.At)
		if err != nil {
			return state, nil, err
		}
		player, err := dungeonMovement(ctx, tx, scope, step.Cost)
		if err != nil {
			return state, nil, err
		}
		if err := spendTravel(ctx, tx, &player, step.Cost); err != nil {
			return state, nil, err
		}
	}
	return expedition.Apply(state, order)
}
