package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/world"
)

func manageArmy(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("war")
	var notice string
	for {
		view, err := client.Army(ctx, scope)
		if err != nil {
			return err
		}
		items := []screen.Item{{Key: 'M', Label: "Muster at the barracks", Disabled: !view.Barracks},
			{Key: 'A', Label: "Assemble formations"}, {Key: 'F', Label: "Field battles"}, {Key: 'S', Label: "Sieges and holdings"}, {Key: 'B', Label: "Back"}}
		var notes []string
		if !view.Barracks {
			notes = append(notes, "Fund a barracks before mustering troops.")
		}
		for _, u := range view.Units {
			grade := u.Grade()
			switch {
			case u.Lost:
				grade = "lost"
			case !u.Ready:
				grade = "mustering"
			case u.PayOwed > 0:
				grade += fmt.Sprintf(", %d gold owed", u.PayOwed)
			}
			notes = append(notes, fmt.Sprintf("%s  %s · %s · %d figures", u.ID, u.Name, grade, u.Figures()))
		}
		if notice != "" {
			notes = append(notes, notice)
		}
		for i, g := range view.Groups[:min(8, len(view.Groups))] {
			items = append(items, screen.Item{Key: byte('1' + i), Label: g.ID,
				Detail: fmt.Sprintf("%s (%d,%d) · %d grain · %d road hexes/day",
					g.Task, g.At.Q, g.At.R, g.Grain, g.Speed)})
		}
		i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: "Retinue and formations", Info: notes, Items: items, Theme: screen.Amber,
		})
		if err != nil || i < 0 || items[i].Key == 'B' {
			return err
		}
		var order world.ArmyCommand
		switch items[i].Key {
		case 'S':
			if err := manageSieges(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'F':
			if err := fieldBattleMenu(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'M':
			order, err = chooseMuster(terminal, view)
		case 'A':
			text, saved, readErr := editField(terminal, "Assemble formations",
				[]string{"Enter 1 to 6 formation IDs at the same hex, separated by spaces."}, 135)
			if readErr != nil {
				return readErr
			}
			if saved {
				order = world.ArmyCommand{Directive: "assemble", Units: strings.Fields(text)}
			}
		default:
			order, err = chooseArmyTask(terminal, view.Groups[items[i].Key-'1'])
		}
		if err != nil {
			return err
		}
		if order.Directive == "" {
			continue
		}
		_, err = client.OrderArmy(ctx, world.ArmyOrder{Scope: scope, Revision: view.Revision,
			CommandID: rand.Text(), Order: order})
		doorsound.Result(err, "war-horn")
		var refused *world.RemoteError
		switch {
		case err == nil:
			notice = "The order is recorded."
		case errors.As(err, &refused) && (refused.Code == "army_order_unavailable" || refused.Code == "town_order_unavailable" || refused.Code == "field_order_unavailable"):
			notice = refused.Message
		default:
			return err
		}
	}
}

func chooseMuster(terminal *door.Session, view world.ArmyView) (world.ArmyCommand, error) {
	items := make([]screen.Item, 0, len(view.Catalog)+1)
	for i, rule := range view.Catalog {
		items = append(items, screen.Item{Key: byte('1' + i), Label: rule.Name,
			Detail:   fmt.Sprintf("%s · %d workdays", civicGoods(rule.Muster), rule.Days),
			Disabled: rule.Kind == formation.Scouts && !view.Pasture})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: "Muster a formation", Items: items, Theme: screen.Amber,
	})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return world.ArmyCommand{}, err
	}
	named, saved, err := editField(terminal, "Formation name",
		[]string{"Leave the name empty to use " + view.Catalog[i].Name + "."}, 48)
	if err != nil || !saved {
		return world.ArmyCommand{}, err
	}
	return world.ArmyCommand{Directive: "muster", Name: named, Kind: view.Catalog[i].Kind}, nil
}

func chooseArmyTask(terminal *door.Session, group world.ArmyGroup) (world.ArmyCommand, error) {
	items := []screen.Item{
		{Key: 'M', Label: "March to a known hex"},
		{Key: 'W', Label: "Withdraw toward home"},
		{Key: 'G', Label: "Garrison the current hex"},
		{Key: 'S', Label: "Draw grain from your town"},
		{Key: 'E', Label: "Escort a wagon at this hex"},
		{Key: 'D', Label: "Commit your company to local defense", Disabled: group.CompanyDefense},
		{Key: 'C', Label: "Release your company from defense", Disabled: !group.CompanyDefense},
		{Key: 'B', Label: "Back"},
	}
	info := []string{fmt.Sprintf("%d formations · %d grain in the train", len(group.Units), group.Grain)}
	if group.Short {
		info = append(info, "Out of campaign supply. The army can withdraw.")
	}
	i, err := chooseAdventure(terminal, terminal.GetKey,
		screen.Menu{Title: group.ID, Info: info, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return world.ArmyCommand{}, err
	}
	order := world.ArmyCommand{Group: group.ID}
	switch items[i].Key {
	case 'M':
		raw, saved, err := editField(terminal, "March destination",
			[]string{"Enter a known q,r hex, such as 2,0."}, 22)
		if err != nil || !saved {
			return world.ArmyCommand{}, err
		}
		if path, ok := parseWagonPath(group.At, raw); ok && len(path) == 2 {
			order.Destination, order.Directive = &path[1], "march"
		}
	case 'W':
		order.Directive = "withdraw"
	case 'G':
		order.Directive = "garrison"
	case 'D':
		order.Directive = "commit_company"
	case 'C':
		order.Directive = "release_company"
	case 'S':
		raw, saved, err := editField(terminal, "Transfer grain", []string{"The formations must be at home."}, 6)
		if err != nil || !saved {
			return world.ArmyCommand{}, err
		}
		grain, err := strconv.Atoi(raw)
		if err == nil {
			order.Directive, order.Grain = "resupply", grain
		}
	case 'E':
		wagon, saved, err := editField(terminal, "Wagon to escort",
			[]string{"Use a wagon ID from Routes and caravans."}, 45)
		if err != nil || !saved {
			return world.ArmyCommand{}, err
		}
		order.Directive, order.Wagon = "escort", wagon
	}
	return order, nil
}
