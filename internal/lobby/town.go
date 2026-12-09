package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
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
			i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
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
			info = append(info, "Opened  "+strings.Join(completedTownProjects(view), ", "))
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
		pick, err := chooseTownWorkspace(terminal, screen.Menu{Title: terminalText(state.Name), Subtitle: "Town governor",
			Info: info, Items: items, Theme: screen.Amber}, state.Stores, func(focus screen.Item) townPreview {
			return townGovernorPreview(view, focus, notice)
		})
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
			if err := showConstructionQueue(ctx, terminal, client, scope, view); err != nil {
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
			Detail: fmt.Sprintf("%s | %d workdays · %s", civicGoods(project.Cost), project.WorkDays, townFundingStatus(view.State, project))})
	}
	info := []string{"Fund once from town stores. Paid work enters the queue in order."}
	title := "Construction"
	if standing {
		title = "Standing construction order"
		info = []string{"The governor tries to fund this project after production when stores exceed reserves."}
		items = append(items, screen.Item{Key: 'C', Label: "Clear standing order"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	pick, err := chooseTownWorkspace(terminal, screen.Menu{Title: title, Subtitle: view.State.Name, Info: info, Items: items,
		Theme: screen.Amber, Default: 0}, view.State.Stores, func(focus screen.Item) townPreview {
		for i, project := range catalog {
			if focus.Key == items[i].Key {
				return townProjectPreview(view, project, standing)
			}
		}
		return townPreview{notes: info}
	})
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
	preview := townProjectPreview(view, project, false)
	preview.title = ""
	preview.notes = append(preview.notes, "The full cost is paid now. The work joins the end of the queue.")
	confirmed, err := chooseTownWorkspace(terminal, screen.Menu{
		Title: project.Name, Subtitle: view.State.Name, Info: append([]string{"Town stores pay " + civicGoods(project.Cost)}, preview.notes...),
		Theme: screen.Amber, Default: 1,
		Items: []screen.Item{{Key: 'F', Label: "Fund from town stores", Disabled: view.State.FundAvailability(project.ID) != nil}, {Key: 'B', Label: "Back"}},
	}, view.State.Stores, func(screen.Item) townPreview {
		return preview
	})
	return project.ID, confirmed == 0, err
}

func constructionDate(at time.Time) string {
	if at.IsZero() {
		return "Completion waits for available labor and food."
	}
	return "Estimated completion " + at.UTC().Format("Jan 2 15:04 UTC")
}

func showConstructionQueue(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, view world.TownView) error {
	var notice string
	for {
		dates := view.State.ConstructionEstimates(view.CampaignTime, nil)
		jobs := view.State.Queue
		items := make([]screen.Item, 0, len(jobs)+2)
		for i, job := range jobs {
			item := screen.Item{Label: townQueuePosition(view.State, i) + " · " + job.Project.Name, Detail: constructionDate(dates[i])}
			if i < 10 {
				item.Key = civicItemKeys[i]
			}
			items = append(items, item)
		}
		items = append(items, screen.Item{Key: 'F', Label: "Add a project"}, screen.Item{Key: 'B', Label: "Back"})
		info := townQueueNotes(view, notice)
		pick, err := chooseTownWorkspace(terminal, screen.Menu{
			Title: "Construction queue", Subtitle: view.State.Name, Info: info, Items: items, Theme: screen.Amber, Default: 0,
		}, view.State.Stores, func(focus screen.Item) townPreview {
			i := slices.Index(items, focus)
			if i >= 0 && i < len(jobs) {
				preview := townJobPreview(view, i, dates[i])
				if notice != "" {
					preview.notes = append([]string{notice}, preview.notes...)
				}
				return preview
			}
			return townPreview{title: focus.Label, notes: info}
		})
		if err != nil || pick < 0 || items[pick].Key == 'B' {
			return err
		}
		order := world.TownOrder{Scope: scope, CommandID: rand.Text(), Revision: view.State.Revision}
		if items[pick].Key == 'F' {
			project, selected, err := chooseTownProject(terminal, view, false)
			if err != nil {
				return err
			}
			if !selected {
				continue
			}
			order.Directive, order.Project = "fund", project
		} else {
			job := jobs[pick]
			preview := townJobPreview(view, pick, dates[pick])
			preview.title = ""
			choices := []screen.Item{{Key: 'B', Label: "Back"}}
			if pick > 1 {
				choices = append(choices, screen.Item{Key: 'P', Label: "Move to next"})
				preview.notes = append(preview.notes, "Move this job immediately after the active one. Its paid supplies stay with it.")
			}
			action, err := chooseTownWorkspace(terminal, screen.Menu{
				Title: job.Project.Name, Subtitle: view.State.Name, Info: append([]string{"Paid  " + civicGoods(job.Project.Cost)}, preview.notes...),
				Items: choices, Theme: screen.Amber, Default: 0,
			}, view.State.Stores, func(screen.Item) townPreview { return preview })
			if err != nil {
				return err
			}
			if action < 0 || choices[action].Key != 'P' {
				continue
			}
			order.Directive, order.Project = "prioritize", job.Project.ID
		}
		receipt, err := client.OrderTown(ctx, order)
		var remote *world.RemoteError
		switch {
		case err == nil:
			view = receipt.View
			if order.Directive == "prioritize" {
				notice = view.State.Queue[1].Project.Name + " will begin after the active project."
			} else {
				job := view.State.Queue[len(view.State.Queue)-1]
				notice = "Funded " + job.Project.Name + " from town stores."
			}
		case errors.As(err, &remote) && remote.Code == "town_order_unavailable":
			notice = remote.Message
			view, err = client.Town(ctx, scope)
			if err != nil {
				return err
			}
		default:
			return err
		}
	}
}

func townGovernorPreview(view world.TownView, focus screen.Item, notice string) townPreview {
	state := view.State
	preview := townPreview{title: focus.Label}
	if notice != "" {
		preview.notes = append(preview.notes, notice)
	}
	if len(state.Queue) == 0 {
		preview.notes = append(preview.notes, "The construction queue is empty.")
	} else {
		dates := state.ConstructionEstimates(view.CampaignTime, nil)
		preview.art = state.Queue[0].Project.ID
		preview.notes = append(preview.notes, townQueuePosition(state, 0)+" · "+state.Queue[0].Project.Name, constructionDate(dates[0]))
		if len(state.Queue) > 1 {
			preview.notes = append(preview.notes, "Next · "+state.Queue[1].Project.Name)
		}
	}
	switch focus.Key {
	case 'F':
		preview.notes = append(preview.notes, "Inspect a project’s cost, completion, and the services it adds.")
	case 'Q':
		preview.notes = append(preview.notes, "Review progress, add work, or move a waiting job up to next.")
	case 'R':
		preview.notes = append(preview.notes, "Protected reserve · "+civicGoods(state.Reserves))
	case 'S':
		preview.notes = append(preview.notes, "The governor funds this project after production if the town can cover the cost above its reserves.")
	}
	if state.Standing != "" {
		preview.notes = append(preview.notes, "Standing order · "+townProjectName(view, state.Standing))
	}
	if state.Waiting != "" {
		preview.notes = append(preview.notes, state.Waiting)
	}
	preview.notes = append(preview.notes, "Daily net · "+civicGoods(view.Estimates), fmt.Sprintf("Party purse · %d gold", view.Purse))
	return preview
}

func townProjectPreview(view world.TownView, project town.Project, standing bool) townPreview {
	preview := townPreview{title: project.Name, art: project.ID, cost: &project.Cost, notes: []string{townProjectBenefit(project)}}
	status := townFundingStatus(view.State, project)
	if standing {
		return townPreview{title: project.Name, art: project.ID, cost: &project.Cost, notes: append(preview.notes,
			"The governor checks one standing order after production.", status)}
	}
	for i, job := range view.State.Queue {
		if job.Project.ID == project.ID {
			dates := view.State.ConstructionEstimates(view.CampaignTime, nil)
			return townJobPreview(view, i, dates[i])
		}
	}
	if slices.Contains(view.State.Completed, project.ID) {
		preview.paid = true
		preview.notes = append(preview.notes, "Completed")
		return preview
	}
	dates := view.State.ConstructionEstimates(view.CampaignTime, &project)
	preview.notes = append(preview.notes, constructionDate(dates[len(dates)-1]), status)
	return preview
}

func townFundingStatus(state town.State, project town.Project) string {
	if slices.Contains(state.Completed, project.ID) {
		return "Completed"
	}
	if slices.ContainsFunc(state.Queue, func(job town.FundedProject) bool { return job.Project.ID == project.ID }) {
		return "Already funded"
	}
	err := state.FundAvailability(project.ID)
	switch {
	case errors.Is(err, town.ErrGuildPrerequisite):
		if project.ID == "guild-academy" {
			return "Requires the completed Guild extension."
		}
		return "Requires the completed Guild academy."
	case errors.Is(err, town.ErrSchoolSlots):
		return "Both master-school places are committed."
	case errors.Is(err, town.ErrStock) && state.Shortage:
		return "Paused until the grain shortage ends."
	case errors.Is(err, town.ErrStock):
		return "Available stores must cover the cost above the reserves."
	case err != nil:
		return err.Error()
	default:
		return "Ready to fund"
	}
}

func townQueueNotes(view world.TownView, notice string) []string {
	var notes []string
	if notice != "" {
		notes = append(notes, notice)
	}
	if len(view.State.Queue) == 0 {
		notes = append(notes, "There are no funded projects. Choose Add a project to start construction.")
	} else {
		notes = append(notes, "Work proceeds one project at a time. A new project is paid in full and joins the end of the queue.")
	}
	if completed := completedTownProjects(view); len(completed) > 0 {
		notes = append(notes, "Completed · "+strings.Join(completed, ", "))
	}
	return notes
}

func townQueuePosition(state town.State, index int) string {
	switch index {
	case 0:
		if state.Shortage {
			return "Paused"
		}
		return "In progress"
	case 1:
		return "Next"
	default:
		return fmt.Sprintf("%d in queue", index+1)
	}
}

func townJobPreview(view world.TownView, index int, finish time.Time) townPreview {
	job := view.State.Queue[index]
	total := job.Project.WorkDays * town.WorkPerDay
	return townPreview{title: job.Project.Name, art: job.Project.ID, cost: &job.Project.Cost, paid: true, notes: []string{
		fmt.Sprintf("%s · %d of %d labor units completed", townQueuePosition(view.State, index), max(0, total-job.WorkLeft), total),
		constructionDate(finish),
		townProjectBenefit(job.Project),
	}}
}

func completedTownProjects(view world.TownView) []string {
	names := make([]string, 0, len(view.State.Completed))
	for _, id := range view.State.Completed {
		names = append(names, townProjectName(view, id))
	}
	return names
}

func townProjectName(view world.TownView, id string) string {
	if index := slices.IndexFunc(view.Projects, func(project town.Project) bool { return project.ID == id }); index >= 0 {
		return view.Projects[index].Name
	}
	return id
}

func townProjectBenefit(project town.Project) string {
	switch project.ID {
	case "infirmary":
		return "Opens the town temple infirmary."
	case "barracks":
		return "Allows the town to muster military formations through Retinue and formations."
	case "timber-landing":
		return "Adds a timber landing to the town charter."
	case "guild-extension":
		return "Raises the town guild’s ordinary training ceiling from level 4 to 8."
	case "guild-academy":
		return "Raises the guild training ceiling to level 12 and permits master schools."
	case "guild-mastery":
		return fmt.Sprintf("Raises the guild training ceiling to level %d.", founder.MaximumLevel)
	case "school-illusionist":
		return "Trains eligible wizards as illusionists. Their decoys improve defenses while they guard."
	case "school-assassin":
		return "Trains eligible thieves as assassins. Their melee attacks deal extra damage."
	case "school-dark-cleric":
		return "Trains eligible clerics in a discipline that improves Wisdom saves and reduces Cure healing."
	case "settler-stores":
		return "Prepares one settler wagon in Routes and caravans. Dispatch also needs a wagon and households."
	case "repair-damage":
		return "Restores damaged civic workshops and services."
	default:
		if strings.HasPrefix(project.ID, "muster:") {
			return "Completes a formation for the town’s retinue."
		}
		return ""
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
	_, err = chooseAdventure(terminal, terminal.GetKey, screen.Menu{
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
