package worker

import (
	"context"
	"database/sql"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/world"
)

func (s *store) stormTown(ctx context.Context, tx *sql.Tx, scope world.Scope, st *siege.State, heroes bool, at time.Time) error {
	if st.Phase != siege.Ready {
		return siege.ErrClock
	}
	controller, err := settlementController(ctx, tx, scope.WorldID, st.TownOrigin)
	if err != nil {
		return err
	}
	if controller != st.Defender {
		return siege.ErrEnded
	}
	ally := world.Scope{WorldID: scope.WorldID, RulerID: st.Defender}
	attack, err := loadArmy(ctx, tx, founderRuler(scope))
	if err != nil {
		return err
	}
	defense, err := loadArmy(ctx, tx, founderRuler(ally))
	if err != nil {
		return err
	}
	g, exists := attack.Groups[st.Army]
	if !exists || g.Task != formation.Besiege || g.At != st.Camp || g.Engagement != "" || (st.Required > 0 && g.Grain < len(g.Units)) {
		return siege.ErrClock
	}
	protect := convoyFormation(defense, caravan.Wagon{At: st.TownAt, Owner: st.Defender})
	if protect.ID == "" {
		protect = formation.Group{ID: "watch:" + st.TownOrigin, At: st.TownAt, Task: formation.Garrison}
		id := protect.ID + ":spears"
		unit, exists := defense.Units[id]
		if !exists || unit.Lost {
			unit = formation.Unit{ID: id, Kind: formation.Spears, Name: "Town watch", Ready: true, HP: 24, At: st.TownAt}
		}
		unit.Group = protect.ID
		protect.Units = []string{id}
		defense.Units[id] = unit
		defense.Groups[protect.ID] = protect
	}
	field, err := s.openFieldBattle(ctx, tx, scope, ally, &attack, &defense, g, protect, heroes, protect.CompanyDefense)
	if err != nil {
		return err
	}
	field.At, field.Siege, field.Decision = st.TownAt, st.ID, at.Add(convoyDecisionTime)
	field.Scene.PrepareAssault()
	damage, err := pauseOccupationBattle(ctx, tx, scope.WorldID, st.TownOrigin, field.ID, at)
	if err != nil {
		return err
	}
	field.Scene.Assault.Weakened = len(damage.Damage) > 0
	st.Pause(at, siege.Storming)
	st.Battle = field.ID
	if err := saveSiege(ctx, tx, scope.WorldID, *st); err != nil {
		return err
	}
	if err := saveFieldBattle(ctx, tx, scope.WorldID, field); err != nil {
		return err
	}
	return s.siegeNotice(ctx, tx, *st, "storming", "The town assault has begun", at)
}

func (s *store) attachSiegeRelief(ctx context.Context, tx *sql.Tx, worldID string, field *savedFieldBattle) error {
	st, err := activeSiegeForArmy(ctx, tx, worldID, field.Scene.Defender, field.Defending)
	if err != nil || st.ID == "" {
		return err
	}
	if field.At != st.Camp || st.Phase == siege.Storming || st.Phase == siege.Relief {
		return siege.ErrEnded
	}
	cal, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	st.Pause(cal.CampaignTime, siege.Relief)
	st.Battle = field.ID
	field.Siege, field.Decision = st.ID, cal.CampaignTime.Add(convoyDecisionTime)
	if err := saveSiege(ctx, tx, worldID, st); err != nil {
		return err
	}
	if err := saveFieldBattle(ctx, tx, worldID, *field); err != nil {
		return err
	}
	return s.siegeNotice(ctx, tx, st, "relief:"+field.ID, "A relief army has taken the field", cal.CampaignTime)
}

func (s *store) settleSiegeBattle(ctx context.Context, tx *sql.Tx, field savedFieldBattle, at time.Time) error {
	st, err := loadSiege(ctx, tx, s.worldID, field.Siege)
	if err != nil {
		return err
	}
	if st.Battle != field.ID {
		return siege.ErrEnded
	}
	switch {
	case st.Phase == siege.Storming && field.Scene.Winner == armybattle.Attacker:
		st.Pause(at, siege.Conquered)
		if err := s.captureOccupation(ctx, tx, st, field.ID, at); err != nil {
			return err
		}
		if err := saveSiege(ctx, tx, s.worldID, st); err != nil {
			return err
		}
		return s.siegeNotice(ctx, tx, st, "conquered", "The attackers took the town", at)
	case st.Phase == siege.Storming:
		if err := resolveOccupationDefense(ctx, tx, s.worldID, st.TownOrigin, at); err != nil {
			return err
		}
		st.Pause(at, siege.Held)
		if err := saveSiege(ctx, tx, s.worldID, st); err != nil {
			return err
		}
		return s.siegeNotice(ctx, tx, st, "held", "The garrison held the town", at)
	case st.Phase == siege.Relief && field.Scene.Winner == armybattle.Attacker:
		st.Pause(at, siege.Lifted)
		if err := saveSiege(ctx, tx, s.worldID, st); err != nil {
			return err
		}
		return s.siegeNotice(ctx, tx, st, "relieved", "The relief army broke the siege", at)
	case st.Phase == siege.Relief:
		key := founder.Key{WorldID: s.worldID, RulerID: st.Attacker}
		army, err := loadArmy(ctx, tx, key)
		if err != nil {
			return err
		}
		g, found := army.Groups[st.Army]
		if !found {
			st.Pause(at, siege.Lifted)
		} else {
			g.Task = formation.Besiege
			st.Resume(at, len(g.Units), &g.Grain)
			army.Groups[g.ID] = g
			updateUnitRest(&army, g, at)
			army.Revision++
			if err := saveArmy(ctx, tx, key, army); err != nil {
				return err
			}
		}
		return saveSiege(ctx, tx, s.worldID, st)
	}
	return siege.ErrEnded
}
