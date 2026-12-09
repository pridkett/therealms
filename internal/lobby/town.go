package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func playCampaignEncounter(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, scene world.WestgateScene, sound *doorsound.Player) error {
	return westgateui.Play(ctx, terminal, client, scope, scene, sound, func() error {
		return manageTown(ctx, terminal, client, scope)
	})
}

func manageTown(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	for {
		view, err := client.Town(ctx, scope)
		if err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) || remote.Code != "town_order_unavailable" {
				return err
			}
			i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
				Title: "Town governor", Info: []string{terminalText(remote.Message)}, Theme: screen.Amber,
				Items: []screen.Item{{Key: 'B', Label: "Back"}, {Key: 'Z', Label: "Court and reserves"}},
			})
			if err != nil || i != 1 {
				return err
			}
			return manageCourt(ctx, terminal, client, scope)
		}
		state := view.State
		info := []string{
			"Stores  " + civicGoods(state.Stores),
			"Reserve  " + civicGoods(state.Reserves),
			fmt.Sprintf("Party purse  %d gold", view.Purse),
			"Daily net  " + civicGoods(view.Estimates),
		}
		if len(state.Queue) > 0 {
			dates := state.ConstructionEstimates(view.CampaignTime, nil)
			info = append(info, "Funded  "+state.Queue[0].Project.Name+" | "+constructionDate(dates[0]))
			if len(state.Queue) > 1 {
				info = append(info, fmt.Sprintf("%d more funded jobs in the construction queue.", len(state.Queue)-1))
			}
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
		items := []screen.Item{
			{Key: 'F', Label: "Fund a project"}, {Key: 'Q', Label: "Construction queue"},
			{Key: 'R', Label: "Set reserves"}, {Key: 'S', Label: "Set standing order"},
			{Key: 'H', Label: "Adventurer retinue"}, {Key: 'V', Label: "Routes and caravans"},
			{Key: 'A', Label: "Retinue and formations"}, {Key: 'T', Label: "Home temple"},
			{Key: 'C', Label: "Town chest"}, {Key: 'Z', Label: "Court and reserves"}, {Key: 'B', Label: "Back"},
		}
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
			project, selected, err := chooseTownProject(terminal, view, order.Directive == "standing_order")
			if err != nil {
				return err
			}
			if !selected {
				continue
			}
			order.Project = project
		case 'Q':
			if err := showConstructionQueue(terminal, view); err != nil {
				return err
			}
			continue
		case 'Z':
			if err := manageCourt(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'H':
			if err := showAdventurerRetinue(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'T':
			if err := visitTemple(ctx, terminal, client, scope, ""); err != nil {
				return err
			}
			continue
		case 'C':
			if err := runTownChest(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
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
		receipt, err := client.OrderTown(ctx, order)
		var remote *world.RemoteError
		switch {
		case err == nil:
			notice = "The governor has entered your order."
			if order.Directive == "fund" {
				for _, job := range receipt.View.State.Queue {
					if job.Project.ID == order.Project {
						notice = "Reserved " + civicGoods(job.Project.Cost) + " from town stores."
						break
					}
				}
			}
		case errors.As(err, &remote) && remote.Code == "town_order_unavailable":
			notice = terminalText(remote.Message)
		default:
			return err
		}
	}
}

const civicItemKeys = "1234567890ADEFGHIJKLMNOPQRSTUVWXYZ"

func chooseTownProject(terminal *door.Session, view world.TownView, standing bool) (string, bool, error) {
	catalog := view.Projects[:min(len(civicItemKeys), len(view.Projects))]
	items := make([]screen.Item, 0, len(catalog)+2)
	for i, project := range catalog {
		items = append(items, screen.Item{Key: civicItemKeys[i], Label: project.Name,
			Detail: fmt.Sprintf("%s | %d workdays", civicGoods(project.Cost), project.WorkDays)})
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
	project := catalog[pick]
	if standing {
		return project.ID, true, nil
	}
	dates := view.State.ConstructionEstimates(view.CampaignTime, &project)
	info := []string{
		"Town stores pay " + civicGoods(project.Cost),
		constructionDate(dates[len(dates)-1]),
	}
	if project.Service == "infirmary" {
		info = append(info, "Opens the town temple infirmary.")
	} else if project.Service != "" {
		info = append(info, "Opens "+project.Name+" when work is complete.")
	}
	confirmed, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: project.Name, Info: info, Theme: screen.Amber, Default: 1,
		Items: []screen.Item{{Key: 'F', Label: "Fund from town stores"}, {Key: 'B', Label: "Back"}},
	})
	return project.ID, confirmed == 0, err
}

func constructionDate(at time.Time) string {
	if at.IsZero() {
		return "Completion waits for available labor and food."
	}
	return "Estimated completion " + at.UTC().Format("Jan 2 15:04 UTC")
}

func showConstructionQueue(terminal *door.Session, view world.TownView) error {
	dates := view.State.ConstructionEstimates(view.CampaignTime, nil)
	jobs := view.State.Queue[:min(len(civicItemKeys), len(view.State.Queue))]
	items := make([]screen.Item, 0, len(jobs)+1)
	for i, job := range jobs {
		items = append(items, screen.Item{Key: civicItemKeys[i], Label: job.Project.Name, Detail: constructionDate(dates[i])})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	for {
		var info []string
		if len(jobs) == 0 {
			info = []string{"There are no funded projects."}
		}
		pick, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: "Construction queue", Info: info, Items: items, Theme: screen.Amber,
		})
		if err != nil || pick < 0 || pick >= len(jobs) {
			return err
		}
		job := jobs[pick]
		_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: job.Project.Name, Info: []string{"Paid  " + civicGoods(job.Project.Cost), constructionDate(dates[pick])},
			Items: []screen.Item{{Key: 'B', Label: "Back"}}, Theme: screen.Amber,
		})
		if err != nil {
			return err
		}
	}
}

func showAdventurerRetinue(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	company, err := client.Founder(ctx, scope)
	if err != nil {
		return err
	}
	var info []string
	if len(company.Heroes) == 0 {
		info = []string{"Your retinue has no adventurers."}
	}
	for _, hero := range company.Heroes {
		where := hero.Location
		switch {
		case company.Town != nil && (where == "" || where == company.Town.ID):
			where = "Home reserve at " + company.Town.Name
		case where == world.WestgateSite:
			where = "With the company at Westgate Pump House"
		case where == world.OrchardSite:
			where = "With the company at Drowned Orchard"
		default:
			if site, ok := expedition.SignatureSiteByID(where); ok {
				where = "With the company at " + site.Name
			}
		}
		info = append(info, fmt.Sprintf("%s | %s | %s", terminalText(hero.Name), hero.Condition(), terminalText(where)))
	}
	_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Adventurer retinue", Info: info, Items: []screen.Item{{Key: 'B', Label: "Back"}}, Theme: screen.Amber,
	})
	return err
}

func civicGoods(g town.Goods) string {
	return fmt.Sprintf("%d grain, %d timber, %d stone, %d gold", g.Grain, g.Timber, g.Stone, g.Gold)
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
