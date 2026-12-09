package worker

import (
	"context"
	"database/sql"
	"slices"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (g *campGround) apply(ctx context.Context, tx *sql.Tx, scope world.Scope, party []camp.Member, rest camp.Event, revision int64) error {
	ambush := rest.Kind == "ambush"
	if g.encounter.revision > 0 {
		current := g.encounter
		previous := current.state
		next := expedition.ApplyCamp(previous, party)
		events := []expedition.Event{{Kind: "camp_" + rest.Kind, Actor: rest.Healer, Target: rest.Target, Amount: rest.Amount, Text: rest.Text}}
		if rest.Kind == "cure" {
			events[0].Cue = "spell"
		}
		if ambush {
			var err error
			next, events, err = expedition.CampAmbush(expedition.WithCompanyPerception(next, g.company.Heroes), revision, rest.Text)
			if err != nil {
				return err
			}
		}
		var err error
		current.site, err = writeSiteAction(ctx, tx, scope, current.site, next)
		if err != nil {
			return err
		}
		if next.Result != nil {
			dest := travel.PumpHouse
			if next.Result.Reprieved != "" {
				dest = travel.Home
			}
			location, err := saveLocation(ctx, tx, scope, g.location, dest, "")
			if err != nil {
				return err
			}
			g.anchor.Travel = location.Revision
		}
		current.state = next
		current.revision++
		current.recent = append(current.recent, events...)
		current.recent = slices.Clone(current.recent[max(0, len(current.recent)-24):])
		if err := current.save(ctx, tx, scope); err != nil {
			return err
		}
		if err := recordObservation(ctx, tx, scope, current.revision, events); err != nil {
			return err
		}
		g.anchor.Encounter = current.revision
		// The patrol may strike before the first player activation. That damage
		// is tactical, so use the same wound/reward write-back as other strikes.
		if ambush && g.company.Confirmed {
			if err := saveCompanyConsequences(ctx, tx, scope, previous, next); err != nil {
				return err
			}
			state, err := founder.Load(ctx, tx, founderRuler(scope))
			if err != nil {
				return err
			}
			g.anchor.Company = state.Revision
		}
		for i := range party {
			if actor, ok := next.Actor(party[i].ID); ok {
				party[i].HP = actor.HP
			}
		}
	}
	if g.company.Confirmed && !ambush {
		for i := range g.company.Heroes {
			hero := &g.company.Heroes[i]
			if j := slices.IndexFunc(party, func(m camp.Member) bool { return m.ID == hero.ID }); j >= 0 {
				hero.HP, hero.Prepared = party[j].HP, party[j].Prepared
			}
		}
		company, err := founder.Save(ctx, tx, founderRuler(scope), g.company)
		if err != nil {
			return err
		}
		g.anchor.Company = company.Revision
	}
	g.party = party
	return nil
}
