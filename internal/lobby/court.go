package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/world"
)

func manageCourt(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	for {
		view, err := client.Court(ctx, scope)
		if err != nil {
			return err
		}
		company, err := client.Founder(ctx, scope)
		if err != nil {
			return err
		}
		travel, err := client.Travel(ctx, scope)
		if err != nil {
			return err
		}
		var here court.Site
		for _, holding := range view.Holdings {
			if travel.Location.Interior == "" && holding.At == travel.Location.Hex.At {
				here = holding
				break
			}
		}
		info := []string{fmt.Sprintf("Field company %d  /  Reserves %d", len(company.Heroes), len(view.Reserve))}
		if here.ID != "" {
			info = append(info, terminalText(here.Name))
		}
		if view.Exile.Active() {
			if view.AsOf.Before(view.Exile.ReadyAt) {
				info = append(info, "In exile. Resettlement opens "+view.Exile.ReadyAt.UTC().Format("Jan 2 15:04 UTC"))
			} else {
				info = append(info, "In exile. Choose a new seat when ready.")
			}
		}
		if notice != "" {
			info = append(info, notice)
		}
		items := []screen.Item{
			{Key: 'R', Label: "Inspect reserves", Disabled: len(view.Reserve) == 0},
			{Key: 'S', Label: "Station a field adventurer", Disabled: view.Exile.Active() || here.ID == "" || len(company.Heroes) < 2},
			{Key: 'F', Label: "Return a reserve to the field", Disabled: view.Exile.Active() || here.ID == "" || !slices.ContainsFunc(view.Reserve, func(r court.Reserve) bool {
				return r.Status == court.Stationed && r.Site == here.ID
			})},
			{Key: 'G', Label: "Choose a resettlement site", Disabled: len(view.Offers) == 0 || travel.Location.Interior != ""},
			{Key: 'B', Label: "Back"},
		}
		i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Court and reserves", Info: info, Items: items, Theme: screen.Amber})
		if err != nil || i < 0 || items[i].Key == 'B' {
			return err
		}
		var order world.CourtCommand
		switch items[i].Key {
		case 'R':
			err = inspectReserves(terminal, view.Reserve)
		case 'S':
			var choices []screen.Item
			for i, hero := range company.Heroes {
				choices = append(choices, screen.Item{Key: byte('1' + i), Label: terminalText(hero.Name), Detail: string(hero.Condition())})
			}
			selected, chooseErr := chooseCourtItem(terminal, "Station at "+here.Name, choices)
			err = chooseErr
			if selected >= 0 {
				order = world.CourtCommand{Action: "station", Site: here.ID, Hero: company.Heroes[selected].ID}
			}
		case 'F':
			var choices []screen.Item
			var ids []string
			for _, reserve := range view.Reserve {
				if reserve.Status == court.Stationed && reserve.Site == here.ID {
					choices = append(choices, screen.Item{Key: byte('A' + len(ids)), Label: terminalText(reserve.Hero.Name)})
					ids = append(ids, reserve.Hero.ID)
				}
			}
			selected, chooseErr := chooseCourtItem(terminal, "Return to the field", choices)
			err = chooseErr
			if selected >= 0 {
				order = world.CourtCommand{Action: "field", Site: here.ID, Hero: ids[selected]}
			}
		case 'G':
			var choices []screen.Item
			for i, site := range view.Offers {
				choices = append(choices, screen.Item{Key: byte('1' + i), Label: terminalText(site.Name),
					Detail: fmt.Sprintf("%s at %d,%d  /  %s", site.Kind, site.At.Q, site.At.R, site.Resource)})
			}
			selected, chooseErr := chooseCourtItem(terminal, "Found a new court", choices)
			err = chooseErr
			if selected >= 0 {
				order = world.CourtCommand{Action: "found", Site: view.Offers[selected].ID}
			}
		}
		if err != nil {
			return err
		}
		if order.Action == "" {
			continue
		}
		_, err = client.OrderCourt(ctx, world.CourtOrder{Scope: scope, CommandID: rand.Text(), Order: order})
		var remote *world.RemoteError
		switch {
		case err == nil:
			notice = "The court's order is recorded."
		case errors.As(err, &remote):
			notice = terminalText(remote.Message)
		default:
			return err
		}
	}
}

func inspectReserves(terminal *door.Session, reserves []court.Reserve) error {
	lines := make([]string, 0, len(reserves))
	for _, reserve := range reserves {
		where := reserve.SiteName
		if where == "" {
			where = fmt.Sprintf("%d,%d", reserve.At.Q, reserve.At.R)
		}
		if reserve.GoingTo != nil {
			where += " > " + reserve.GoingTo.Name + "  " + reserve.ETA.UTC().Format("Jan 2 15:04 UTC")
		}
		lines = append(lines, terminalText(fmt.Sprintf("%s  /  %s  /  %s", reserve.Hero.Name, reserve.Status, where)))
	}
	_, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Reserve journeys", Info: lines,
		Items: []screen.Item{{Key: 'X', Label: "Back"}}, Theme: screen.Amber})
	return err
}

func chooseCourtItem(terminal *door.Session, title string, items []screen.Item) (int, error) {
	items = append(items, screen.Item{Key: 'X', Label: "Back"})
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: terminalText(title), Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'X' {
		return -1, err
	}
	return i, nil
}
