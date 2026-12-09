package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"time"

	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/world"
)

func (s *store) interveneOccupation(ctx context.Context, tx *sql.Tx, scope world.Scope, cmd world.CivicCommand, at time.Time) error {
	record, err := loadOccupation(ctx, tx, scope.WorldID, cmd.Origin)
	if err != nil {
		return err
	}
	if record.Origin == "" || record.Controller == scope.RulerID || record.Phase != civic.Burning || record.Battle != "" ||
		!damagedSiteKnown(ctx, tx, scope, record.Origin) {
		return civic.ErrDemolition
	}
	targets, err := knownSiegeTargets(ctx, tx, scope)
	if err != nil {
		return err
	}
	var possible bool
	for _, t := range targets {
		if t.Origin == record.Origin && t.Army == cmd.Army {
			possible = true
			break
		}
	}
	if !possible {
		return siege.ErrSite
	}
	key := founderRuler(scope)
	army, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	g, found := army.Groups[cmd.Army]
	if !found || g.Task == formation.Besiege {
		return siege.ErrSite
	}
	st := siege.State{ID: "intervene:" + rand.Text(), TownOrigin: record.Origin, Attacker: scope.RulerID, Defender: record.Controller,
		Town: record.Name, TownAt: record.At, Camp: g.At, Army: g.ID, Phase: siege.Ready, Begun: at, Checkpoint: at}
	g.Pause(at)
	g.Task = formation.Besiege
	army.Groups[g.ID] = g
	army.Revision++
	if err := detachEscort(ctx, tx, scope, g.ID); err != nil {
		return err
	}
	if err := saveArmy(ctx, tx, key, army); err != nil {
		return err
	}
	if err := saveSiege(ctx, tx, scope.WorldID, st); err != nil {
		return err
	}
	return s.stormTown(ctx, tx, scope, &st, cmd.IncludeCompany, at)
}

func pauseOccupationBattle(ctx context.Context, tx *sql.Tx, worldID, origin, battle string, at time.Time) (civic.Occupation, error) {
	st, err := loadOccupation(ctx, tx, worldID, origin)
	if err != nil || st.Origin == "" {
		return st, err
	}
	st.Pause(at, battle)
	return st, saveOccupation(ctx, tx, worldID, st)
}

func resolveOccupationDefense(ctx context.Context, tx *sql.Tx, worldID, origin string, at time.Time) error {
	st, err := loadOccupation(ctx, tx, worldID, origin)
	if err != nil || st.Origin == "" {
		return err
	}
	st.Pause(at, "")
	return saveOccupation(ctx, tx, worldID, st)
}
