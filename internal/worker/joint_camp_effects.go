package worker

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) applyJointCampEffects(ctx context.Context, tx *sql.Tx, scope world.Scope, ground *jointCampGround, rosters map[string][]camp.Member, before camp.Group, saved jointCamp, action camp.Action) error {
	group := saved.state
	if action == camp.Skip && group.Last.Kind == "skipped" && group.LastRuler == scope.RulerID {
		next, events, err := expedition.LeaveCampCompany(ground.scene.state, scope.RulerID)
		if err != nil {
			return fmt.Errorf("%w: %s", camp.ErrAction, err)
		}
		if err := clearRendezvousOnLogout(ctx, tx, scope); err != nil {
			return err
		}
		return s.writeJointCampScene(ctx, tx, scope, ground, next, events, true)
	}
	if action != camp.Step {
		return nil
	}
	if seconds := group.Elapsed - before.Elapsed; seconds > 0 {
		for _, member := range ground.members {
			if !slices.ContainsFunc(group.Companies, func(company camp.SiteCompany) bool {
				return company.RulerID == member.RulerID && company.Attendance == camp.Staying
			}) {
				continue
			}
			snapshot, err := readSnapshot(ctx, tx, member)
			if err != nil {
				return err
			}
			if err := recordExpeditionAdvance(ctx, tx, &snapshot, seconds); err != nil {
				return err
			}
		}
	}
	switch group.Last.Kind {
	case "ambush":
		next, events, err := expedition.CampAmbush(ground.scene.state, ground.scene.revision+1, group.Last.Text)
		if err != nil {
			return err
		}
		return s.writeJointCampScene(ctx, tx, scope, ground, next, events, true)
	case "cure", "rest":
		return s.saveJointRecovery(ctx, tx, scope, ground, rosters, group.Last)
	default:
		return nil
	}
}

func (s *store) saveJointRecovery(ctx context.Context, tx *sql.Tx, scope world.Scope, ground *jointCampGround, rosters map[string][]camp.Member, event camp.Event) error {
	next := ground.scene.state
	for _, member := range ground.members {
		company := ground.companies[member.RulerID]
		party := rosters[member.RulerID]
		changed := false
		for _, recipient := range party {
			actor, ok := next.Actor(recipient.ID)
			if !ok {
				return fmt.Errorf("shared camp recipient %q is absent", recipient.ID)
			}
			index := slices.IndexFunc(company.Heroes, func(hero founder.Hero) bool { return hero.ID == actor.SavedHeroID() })
			if index < 0 {
				return fmt.Errorf("shared camp recipient %q has no saved hero", recipient.ID)
			}
			hero := &company.Heroes[index]
			if hero.HP != recipient.HP || !slices.Equal(hero.Prepared, recipient.Prepared) {
				hero.HP, hero.Prepared = recipient.HP, recipient.Prepared
				changed = true
			}
		}
		if changed {
			if _, err := founder.Save(ctx, tx, founderRuler(member), company); err != nil {
				return err
			}
		}
		next = expedition.ApplyCamp(next, party)
	}
	events := []expedition.Event{{Kind: "camp_" + event.Kind, Actor: event.Healer, Target: event.Target, Amount: event.Amount, Text: event.Text}}
	if event.Kind == "cure" {
		events[0].Cue = "spell"
	}
	ground.rosters = rosters
	return s.writeJointCampScene(ctx, tx, scope, ground, next, events, false)
}

func (s *store) writeJointCampScene(ctx context.Context, tx *sql.Tx, scope world.Scope, ground *jointCampGround, next expedition.State, events []expedition.Event, tactical bool) error {
	current := ground.scene
	if tactical {
		if err := claimSiteProperty(ctx, tx, scope, current.site, current.state, &next); err != nil {
			return err
		}
		if next.Result != nil {
			if err := s.settleSharedWestgate(ctx, tx, current.cycle, !current.site.freight && next.Result.FreightReady, ground.members, next); err != nil {
				return err
			}
		}
		for _, member := range ground.members {
			if err := saveCompanyConsequences(ctx, tx, member, current.state, next); err != nil {
				return err
			}
			id := member.RulerID
			var remaining []camp.Member
			for _, recipient := range ground.rosters[id] {
				if actor, found := next.Actor(recipient.ID); found && !actor.Escaped && !actor.Destroyed {
					recipient.HP = actor.HP
					remaining = append(remaining, recipient)
				}
			}
			ground.rosters[id] = remaining
		}
		if err := saveSharedWestgateLocations(ctx, tx, ground.members, next, false); err != nil {
			return err
		}
	}
	var err error
	current.site, err = writeSiteAction(ctx, tx, scope, current.site, next)
	if err != nil {
		return err
	}
	current.state, current.revision = next, current.revision+1
	current.recent = nil
	if err := current.save(ctx, tx, scope); err != nil {
		return err
	}
	if err := recordWestgateObservations(ctx, tx, scope, current, events); err != nil {
		return err
	}
	ground.scene = current
	return nil
}
