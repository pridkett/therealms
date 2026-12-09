package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const westgateCompanyLocation = "westgate-pump-house"

var errUnfoundedCompany = errors.New("confirm your company before taking it to the pump house")

func (s *store) openWestgateParty(ctx context.Context, tx *sql.Tx, scope world.Scope, req world.WestgateStart, seed uint64, pack ...content.Pack) (expedition.State, error) {
	if !req.UseCompany {
		if req.Explore {
			return expedition.Explore(req.Approach, req.PartySize, seed, pack...)
		}
		return expedition.New(req.Approach, req.PartySize, seed, pack...)
	}
	company, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return expedition.State{}, err
	}
	if !company.Confirmed {
		return expedition.State{}, errUnfoundedCompany
	}
	if req.Explore {
		return expedition.ExploreWithCompany(req.Approach, company.Heroes, seed, pack...)
	}
	return expedition.NewWithCompany(req.Approach, company.Heroes, seed, pack...)
}

// saveCompanyConsequences shares the encounter transaction and command receipt.
// Conditions carry after each decision, and awards apply at the first conclusion.
func saveCompanyConsequences(ctx context.Context, tx *sql.Tx, scope world.Scope, previous, next expedition.State) error {
	if !slices.ContainsFunc(next.Actors, func(a expedition.Actor) bool { return westgateFounderOwnedBy(a, scope.RulerID) }) {
		return nil
	}
	key := founderRuler(scope)
	company, err := founder.Load(ctx, tx, key)
	if err != nil {
		return err
	}
	if !company.Confirmed || company.Town == nil {
		return errUnfoundedCompany
	}

	awards := make(map[string]founder.Experience)
	carried := make(map[string][]expedition.Item)
	if previous.Result == nil && next.Result != nil {
		for _, award := range next.Result.Awards {
			awards[award.Actor] = awards[award.Actor].Add(award.TotalExperience())
		}
		for _, item := range next.Result.Items {
			carried[item.Holder] = append(carried[item.Holder], item)
		}
	}
	changed := false
	for _, actor := range next.Actors {
		if !westgateFounderOwnedBy(actor, scope.RulerID) {
			continue
		}
		index := slices.IndexFunc(company.Heroes, func(hero founder.Hero) bool { return hero.ID == actor.SavedHeroID() })
		if index < 0 {
			return fmt.Errorf("founder %q is missing from the saved company", actor.ID)
		}
		hero := &company.Heroes[index]
		if hero.HP != actor.HP || hero.Stabilized != actor.Stabilized || hero.Destroyed != actor.Destroyed {
			hero.HP, hero.Stabilized, hero.Destroyed = actor.HP, actor.Stabilized, actor.Destroyed
			changed = true
		}
		location := next.SiteID()
		if next.Duel {
			location = hero.Location
		} else if actor.Escaped || next.Result != nil {
			location = company.Town.ID
		}
		if hero.Location != location {
			hero.Location = location
			changed = true
		}
		for i := range hero.Prepared {
			use := &hero.Prepared[i]
			left := use.Remaining
			switch use.Spell {
			case founder.Cure:
				left = actor.Cures
			case founder.Binding:
				left = actor.Binds
			default:
				for _, spell := range actor.Spells {
					if founder.Spell(spell.Spell) == use.Spell {
						left = spell.Remaining
						break
					}
				}
			}
			if left != use.Remaining {
				use.Remaining = left
				changed = true
			}
		}
		if before, ok := previous.Actor(actor.ID); ok {
			used := before.Ammunition - actor.Ammunition
			if used > 0 {
				if err := spendFounderAmmunition(hero, actor.Founder.Weapon.Ammunition, used); err != nil {
					return err
				}
				changed = true
			}
		}
		if xp := awards[actor.ID]; xp.Numerator > 0 {
			hero.Experience = hero.Experience.Add(xp)
			changed = true
		}
		for _, item := range carried[actor.ID] {
			if item.ID == founder.LamplightersBow {
				addFounderSupply(hero, founder.Item{ID: "arrow", Name: "Arrows", Quantity: 6})
			}
			addFounderSupply(hero, founder.Item{ID: item.ID, Name: item.Name, Quantity: 1})
			changed = true
		}
	}
	if !changed {
		return nil
	}
	_, err = founder.Save(ctx, tx, key, company)
	return err
}

func addFounderSupply(hero *founder.Hero, item founder.Item) {
	index := slices.IndexFunc(hero.Gear.Pack, func(stack founder.Item) bool { return stack.ID == item.ID })
	if index < 0 {
		hero.Gear.Pack = append(hero.Gear.Pack, item)
	} else {
		hero.Gear.Pack[index].Quantity += item.Quantity
	}
}

func spendFounderAmmunition(hero *founder.Hero, ammunition string, quantity int) error {
	for i := range hero.Gear.Pack {
		stack := &hero.Gear.Pack[i]
		if stack.ID == ammunition {
			used := min(quantity, stack.Quantity)
			stack.Quantity -= used
			quantity -= used
		}
	}
	if quantity > 0 {
		return fmt.Errorf("founder %q has less ammunition than the expedition spent", hero.ID)
	}
	hero.Gear.Pack = slices.DeleteFunc(hero.Gear.Pack, func(item founder.Item) bool {
		return item.ID == ammunition && item.Quantity == 0
	})
	return nil
}

func westgateFounderOwnedBy(actor expedition.Actor, rulerID string) bool {
	return actor.Founder != nil && (actor.RulerID == "" || actor.RulerID == rulerID)
}
