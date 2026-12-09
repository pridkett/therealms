package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type founderEditor struct {
	ctx      context.Context
	terminal *door.Session
	client   *world.Client
	scope    world.Scope
	state    world.FounderState
	message  string
}

func runFounder(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, state world.FounderState) error {
	editor := founderEditor{ctx: ctx, terminal: terminal, client: client, scope: scope, state: state}
	for ctx.Err() == nil {
		var stay bool
		var err error
		switch {
		case editor.state.Town == nil:
			stay, err = editor.chooseTown()
		case editor.state.Pending != nil:
			stay, err = editor.editDraft()
		default:
			stay, err = editor.roster()
		}
		if err != nil || !stay {
			return err
		}
	}
	return ctx.Err()
}

func (e *founderEditor) order(command founder.Command) error {
	receipt, err := e.client.OrderFounder(e.ctx, world.FounderOrder{
		Scope: e.scope, CommandID: rand.Text(), Revision: e.state.Revision, Order: command,
	})
	if err == nil {
		e.state = receipt.State
		return nil
	}
	var remote *world.RemoteError
	if !errors.As(err, &remote) {
		return err
	}
	switch remote.Code {
	case "founder_revision", "founding_complete", "founding_survey_changed":
		current, err := e.client.Founder(e.ctx, e.scope)
		if err != nil {
			return err
		}
		e.state = current
	case "invalid_founder":
	default:
		return err
	}
	e.message = terminalText(remote.Message)
	return nil
}

func (e *founderEditor) choose(title, subtitle string, info []string, items []screen.Item, focused int) (int, error) {
	if e.message != "" {
		info = append(info, e.message)
		e.message = ""
	}
	return screen.Choose(menuPort{e.terminal}, e.terminal.GetKey, screen.Menu{
		Title: title, Subtitle: subtitle, Info: info, Items: items, Default: focused,
		Theme: screen.Amber, CancelKeys: "Q",
	})
}

func (e *founderEditor) chooseTown() (bool, error) {
	survey, err := e.client.SurveyFrontier(e.ctx, e.scope)
	if err != nil {
		return false, err
	}
	offers := survey.Sites
	items := make([]screen.Item, 0, len(offers)+2)
	for i, offer := range offers {
		detail := fmt.Sprintf("%s, %d hexes to a market. %s", offer.Terrain, offer.Market, offer.Lead)
		items = append(items, choice(byte('1'+i), offer.Name+" ("+offer.Resource+")", detail))
	}
	items = append(items, choice('V', "View surveyed terrain", ""), backChoice("Back to ruler menu"))
	index, err := e.choose("Choose your town", "Each site has a passable road to a market.", nil, items, -1)
	if err != nil || index < 0 || index > len(offers) {
		return false, err
	}
	if index == len(offers) {
		return true, showSurvey(e.terminal, survey.Known, travel.Home, "Founding survey near Westgate")
	}
	return true, e.order(founder.Command{Kind: founder.ChooseTown, TownID: offers[index].ID})
}

func (e *founderEditor) roster() (bool, error) {
	var items []screen.Item
	for i, hero := range e.state.Heroes {
		detail := fmt.Sprintf("%d/%d HP, %s. %s.", hero.HP, hero.MaxHP, hero.Condition(), hero.EquippedWeapon().Name)
		if hero.ReadyToTrain() {
			detail = "Ready to train. " + detail
		}
		items = append(items, choice(byte('1'+i), terminalText(hero.Name)+" ("+classLabel(hero.Class)+")",
			detail))
	}
	if !e.state.Confirmed {
		items = append(items, screen.Item{Key: 'A', Label: "Add hero", Disabled: len(e.state.Heroes) >= founder.MaxHeroes})
	}
	items = append(items, screen.Item{Key: 'O', Label: "Formation and order", Disabled: len(e.state.Heroes) == 0})
	if !e.state.Confirmed {
		items = append(items, screen.Item{Key: 'C', Label: "Confirm company", Disabled: len(e.state.Heroes) == 0})
	}
	items = append(items, backChoice("Back to ruler menu"))
	title := "Found your company"
	if e.state.Confirmed {
		title = "Your party"
	}
	index, err := e.choose(title, e.state.Town.Name,
		[]string{fmt.Sprintf("%d/%d adventurers. Field purse: %d gold.", len(e.state.Heroes), founder.MaxHeroes, e.state.Purse)}, items, 0)
	if err != nil || index < 0 || items[index].Key == 'B' {
		return false, err
	}
	switch items[index].Key {
	case 'A':
		class, picked, err := e.pickClass("")
		if err != nil || !picked {
			return err == nil, err
		}
		return true, e.order(founder.Command{Kind: founder.BeginHero, Class: class})
	case 'O':
		return true, e.formation()
	case 'C':
		confirmed, err := screen.Confirm(menuPort{e.terminal}, e.terminal.GetKey,
			"Confirm company?", "Your starting company is ready to depart.", false)
		if err != nil || !confirmed {
			return err == nil, err
		}
		if err := e.order(founder.Command{Kind: founder.Confirm}); err != nil {
			return false, err
		}
		return !e.state.Confirmed, nil
	default:
		return true, e.inspectHero(e.state.Heroes[index])
	}
}

func (e *founderEditor) inspectHero(hero founder.Hero) error {
	items := []screen.Item{{Key: 'V', Label: "View portrait"}}
	if e.state.Confirmed {
		items = append(items, screen.Item{Key: 'H', Label: "Change appearance"})
	} else {
		items = append(items, screen.Item{Key: 'E', Label: "Edit hero"}, screen.Item{Key: 'D', Label: "Remove from starting lineup"})
	}
	items = append(items, backChoice("Back to lineup"))
	info := sheetLines(hero.Sheet())
	if condition := hero.Condition(); condition != founder.Conscious {
		info = append(info, "Condition "+string(condition)+".")
	}
	if hero.Experience.Denominator > 1 {
		info = append(info, fmt.Sprintf("Experience %d/%d XP.", hero.Experience.Numerator, hero.Experience.Denominator))
	} else {
		info = append(info, fmt.Sprintf("Experience %d XP.", hero.Experience.Numerator))
	}
	for _, use := range hero.Prepared {
		info = append(info, fmt.Sprintf("%s %d/%d prepared uses.", titleWord(string(use.Spell)), use.Remaining, use.Prepared))
	}
	if hero.ReadyToTrain() {
		info = append(info, "Ready to train at a guildhall.")
	}
	if specialty := hero.Specialty; specialty != nil {
		info = append(info, fmt.Sprintf("%s rank %d. Inducted at base level %d.", titleWord(string(specialty.Discipline)), specialty.Rank, specialty.InductedAt))
	}
	index, err := e.choose(terminalText(hero.Name), classLabel(hero.Class), info, items, 0)
	if err != nil || index < 0 {
		return err
	}
	switch items[index].Key {
	case 'V':
		return e.portrait(hero.Name, hero.Class, hero.Ancestry, hero.Gear.ID, hero.Appearance)
	case 'H':
		appearance, changed, err := e.pickAppearance(hero.Appearance)
		if err != nil || !changed {
			return err
		}
		return e.order(founder.Command{Kind: founder.ChangeAppearance, HeroID: hero.ID, Appearance: &appearance})
	case 'E':
		return e.order(founder.Command{Kind: founder.BeginHero, HeroID: hero.ID})
	case 'D':
		return e.order(founder.Command{Kind: founder.RemoveHero, HeroID: hero.ID})
	default:
		return nil
	}
}

func (e *founderEditor) formation() error {
	for {
		var items []screen.Item
		for index, slot := range e.state.Formation() {
			hero := e.state.Heroes[index]
			items = append(items, choice(byte('1'+index), terminalText(hero.Name),
				fmt.Sprintf("Rank %d, file %d.", slot.Rank, slot.File)))
		}
		items = append(items, backChoice("Back to lineup"))
		index, err := e.choose("Formation", "Two adventurers per rank", nil, items, 0)
		if err != nil || index < 0 || items[index].Key == 'B' {
			return err
		}
		action := []screen.Item{
			{Key: 'U', Label: "Earlier", Disabled: index == 0},
			{Key: 'D', Label: "Later", Disabled: index == len(e.state.Heroes)-1},
			backChoice("Back"),
		}
		selected, err := e.choose(terminalText(e.state.Heroes[index].Name), "Move in marching order", nil, action, -1)
		if err != nil {
			return err
		}
		if selected < 0 || selected == 2 {
			continue
		}
		order := make([]string, len(e.state.Heroes))
		for i, hero := range e.state.Heroes {
			order[i] = hero.ID
		}
		target := index - 1
		if selected == 1 {
			target = index + 1
		}
		order[index], order[target] = order[target], order[index]
		if err := e.order(founder.Command{Kind: founder.Reorder, Order: order}); err != nil {
			return err
		}
	}
}

func (e *founderEditor) pickClass(active founder.Class) (founder.Class, bool, error) {
	options := founder.Classes()
	items := make([]screen.Item, 0, len(options)+1)
	focus := -1
	for i, option := range options {
		if option.ID == active {
			focus = i
		}
		items = append(items, choice(byte('1'+i), classLabel(option.ID),
			fmt.Sprintf("d%d hit die. %d prepared spell slots.", option.HitDie, option.PreparationSlots)))
	}
	items = append(items, backChoice("Back"))
	index, err := e.choose("Choose a class", "", nil, items, focus)
	if err != nil || index < 0 || index >= len(options) {
		return "", false, err
	}
	return options[index].ID, true, nil
}

func classLabel(class founder.Class) string { return titleWord(string(class)) }

func titleWord(input string) string {
	if input == "" {
		return ""
	}
	return strings.ToUpper(input[:1]) + input[1:]
}

func choice(key byte, label, detail string) screen.Item {
	return screen.Item{Key: key, Label: label, Detail: detail}
}

func backChoice(label string) screen.Item { return screen.Item{Key: 'B', Label: label} }

func sheetLines(sheet founder.Sheet) []string {
	return []string{
		fmt.Sprintf("%d/%d HP, defense %d, %d AP.", sheet.HP, sheet.HitPoints, sheet.Defense, sheet.ActionPoints),
		fmt.Sprintf("Weapon %+d to hit, 1d%d%+d damage, %d AP.", sheet.Aim, sheet.DamageSides, sheet.DamageBonus, sheet.StrikeAP),
	}
}

func hasPreparation(class founder.Class) bool {
	return slices.ContainsFunc(founder.Classes(), func(option founder.ClassOption) bool {
		return option.ID == class && option.PreparationSlots > 0
	})
}
