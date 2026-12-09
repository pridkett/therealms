package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func (s *store) siegeSupplyOrder(ctx context.Context, tx *sql.Tx, state *tradeCommandState, in world.TradeCommand) error {
	st, err := loadSiege(ctx, tx, state.scope.WorldID, in.Site)
	if err != nil {
		return err
	}
	if st.Attacker != state.scope.RulerID || !st.Active() || st.Phase == siege.Storming || st.Phase == siege.Relief {
		return siege.ErrEnded
	}
	w, found := state.ledger.Wagons[in.Wagon]
	if !found || w.Owner != state.scope.RulerID || !w.Ready(state.home) || in.Grain < 1 || in.Grain > caravan.Capacity {
		return siege.ErrWagon
	}
	path, err := knownTradeRoute(ctx, tx, state.scope, state.region, state.home, st.Camp, in.Path)
	if err != nil {
		return err
	}
	if err := w.Dispatch(caravan.Supplies, path, state.now, state.region); err != nil {
		return err
	}
	if err := state.town.Debit(town.Goods{Grain: in.Grain}); err != nil {
		return err
	}
	w.Voyage = &outpost.Voyage{Purpose: outpost.SiegeSupply, Site: st.ID, Grain: in.Grain, Started: state.now}
	state.ledger.Wagons[w.ID] = w
	return nil
}

func (s *store) receiveSiegeSupply(ctx context.Context, tx *sql.Tx, w *caravan.Wagon, at time.Time) error {
	st, err := loadSiege(ctx, tx, s.worldID, w.Voyage.Site)
	if err != nil {
		return err
	}
	key := founder.Key{WorldID: s.worldID, RulerID: st.Attacker}
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	g, exists := army.Groups[st.Army]
	if !st.Active() || !exists || g.At != w.At || w.At != st.Camp || g.Task != formation.Besiege {
		w.Voyage.Purpose = outpost.Return
		return nil
	}
	g.Grain += w.Voyage.Grain
	w.Voyage = nil
	paused := st.Phase == siege.Dry
	if paused {
		st.FundDay(at, len(g.Units), &g.Grain)
	}
	army.Groups[g.ID] = g
	army.Revision++
	if err := saveArmy(ctx, tx, key, army); err != nil {
		return err
	}
	if err := saveSiege(ctx, tx, s.worldID, st); err != nil {
		return err
	}
	if paused && st.Phase == siege.Maintaining {
		return s.siegeNotice(ctx, tx, st, "resumed-"+fmt.Sprint(at.UnixNano()), "Siege supply restored", at)
	}
	return nil
}

func (s *store) nextSiegeDay(ctx context.Context, tx *sql.Tx, until time.Time) (string, time.Time, error) {
	var id string
	var due int64
	err := tx.QueryRowContext(ctx, "SELECT id,due_ns FROM sieges WHERE world_id=? AND due_ns<=? ORDER BY due_ns,id LIMIT 1",
		s.worldID, until.UnixNano()).Scan(&id, &due)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, nil
	}
	return id, time.Unix(0, due).UTC(), err
}
