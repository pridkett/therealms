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
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func manageTown(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	for {
		view, err := client.Town(ctx, scope)
		if err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) || remote.Code != "town_order_unavailable" {
				return err
			}
			_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
				Title: "Town governor", Info: []string{terminalText(remote.Message)}, Theme: screen.Amber,
				Items: []screen.Item{{Key: 'B', Label: "Back"}},
			})
			return err
		}
		state := view.State
		info := []string{
			"Stores  " + civicGoods(state.Stores),
			"Reserve  " + civicGoods(state.Reserves),
			fmt.Sprintf("Party purse  %d gold", view.Purse),
			"Daily net  " + civicGoods(view.Estimates),
		}
		for _, job := range state.Queue {
			info = append(info, fmt.Sprintf("Funded  %s (%d full workdays left)", job.Project.Name, job.DaysAtFullLabor()))
		}
		if len(state.Completed) > 0 {
			info = append(info, "Opened  "+strings.Join(state.Completed, ", "))
		}
		if state.Standing != "" {
			info = append(info, "Standing order  "+state.Standing)
		}
		if state.Shortage {
			info = append(info, "Grain shortage. Construction suspended.")
		}
		if state.Waiting != "" {
			info = append(info, state.Waiting)
		}
		if notice != "" {
			info = append(info, notice)
		}
		items := []screen.Item{{Key: 'F', Label: "Fund a project"}, {Key: 'R', Label: "Set reserves"},
			{Key: 'S', Label: "Set standing order"}, {Key: 'V', Label: "Routes and caravans"}, {Key: 'A', Label: "Retinue and formations"}, {Key: 'B', Label: "Back"}}
		pick, err := screen.Choose(menuPort{terminal}, terminal.GetKey,
			screen.Menu{Title: terminalText(state.Name), Info: info, Items: items, Theme: screen.Amber})
		if err != nil || pick < 0 || items[pick].Key == 'B' {
			return err
		}

		order := world.TownOrder{Scope: scope, CommandID: rand.Text(), Revision: state.Revision}
		switch items[pick].Key {
		case 'F', 'S':
			order.Directive = "fund"
			if items[pick].Key == 'S' {
				order.Directive = "standing_order"
			}
			project, selected, err := chooseTownProject(terminal, view.Projects, order.Directive == "standing_order")
			if err != nil {
				return err
			}
			if !selected {
				continue
			}
			order.Project = project
		case 'A':
			if err := manageArmy(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'V':
			if err := manageRoutes(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'R':
			raw, saved, err := editField(terminal, "Keep in reserve", []string{
				"Enter four whole counts separated by spaces.",
				"Grain, timber, stone, gold.",
			}, 35)
			if err != nil {
				return err
			}
			if !saved {
				continue
			}
			reserves, ok := parseCivicReserves(raw)
			if !ok {
				notice = "Enter four nonnegative whole counts."
				continue
			}
			order.Directive, order.Reserves = "reserves", reserves
		}
		_, err = client.OrderTown(ctx, order)
		var remote *world.RemoteError
		switch {
		case err == nil:
			notice = "The governor has entered your order."
		case errors.As(err, &remote) && remote.Code == "town_order_unavailable":
			notice = terminalText(remote.Message)
		default:
			return err
		}
	}
}

func chooseTownProject(terminal *door.Session, catalog []town.Project, standing bool) (string, bool, error) {
	items := make([]screen.Item, 0, len(catalog)+2)
	for i, project := range catalog {
		items = append(items, screen.Item{Key: byte('1' + i), Label: project.Name,
			Detail: fmt.Sprintf("%s · %d workdays", civicGoods(project.Cost), project.WorkDays)})
	}
	if standing {
		items = append(items, screen.Item{Key: 'C', Label: "Clear standing order"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	pick, err := screen.Choose(menuPort{terminal}, terminal.GetKey,
		screen.Menu{Title: "Construction", Items: items, Theme: screen.Amber})
	if err != nil || pick < 0 || items[pick].Key == 'B' {
		return "", false, err
	}
	if items[pick].Key == 'C' {
		return "", true, nil
	}
	return catalog[pick].ID, true, nil
}

func civicGoods(g town.Goods) string {
	return fmt.Sprintf("%d grain · %d timber · %d stone · %d gold", g.Grain, g.Timber, g.Stone, g.Gold)
}

func parseCivicReserves(raw string) (town.Goods, bool) {
	fields := strings.Fields(raw)
	if len(fields) != 4 {
		return town.Goods{}, false
	}
	var amount [4]int
	for i, part := range fields {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return town.Goods{}, false
		}
		amount[i] = n
	}
	return town.Goods{Grain: amount[0], Timber: amount[1], Stone: amount[2], Gold: amount[3]}, true
}
