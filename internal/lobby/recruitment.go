package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func runRecruitment(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	for {
		view, err := client.Recruitment(ctx, scope)
		if err != nil {
			return err
		}
		items := []screen.Item{}
		info := []string{fmt.Sprintf("Company vacancies %d", view.Vacancies)}
		if view.Hall != nil {
			items = append(items, screen.Item{Key: 'T', Label: "Guild instruction"})
			info = append(info, fmt.Sprintf("Rerolls remaining %d   Reset %s", view.Rerolls, view.NextRollover.Format("Jan 2 15:04 UTC")))
			if view.CanRecruit {
				items = append(items, screen.Item{Key: 'C', Label: "Request a class"})
			}
			if view.Hall.ID == scope.RulerID && len(view.Company) != 0 {
				items = append(items, screen.Item{Key: 'D', Label: "Dismiss an adventurer"})
			}
		}
		if offer := view.Offer; offer != nil {
			hero := offer.Hero
			info = append(info, fmt.Sprintf("%s   Level %d %s   %s background   %s XP", hero.Name, hero.Level, hero.Class, hero.Background, hero.Experience),
				fmt.Sprintf("STR %d  DEX %d  CON %d  INT %d  WIS %d  CHA %d", hero.Scores.Strength, hero.Scores.Dexterity,
					hero.Scores.Constitution, hero.Scores.Intelligence, hero.Scores.Wisdom, hero.Scores.Charisma),
				fmt.Sprintf("Gear   %s", hero.Gear.Name))
			items = append(items, screen.Item{Key: 'I', Label: "Invite " + hero.Name}, screen.Item{Key: 'P', Label: "Pass on " + hero.Name})
			if view.Hall != nil && view.Rerolls > 0 {
				items = append(items, screen.Item{Key: 'R', Label: "Reroll attributes and background"})
			}
		} else if view.Hall == nil {
			info = append(info, "No wandering adventurer is available here.")
		}
		if notice != "" {
			info = append(info, notice)
		}
		for i := range info {
			info[i] = terminalText(info[i])
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: "Recruitment", Subtitle: terminalText(view.Location), Items: items, Info: info, Theme: screen.Amber,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		command := world.RecruitOrder{Scope: scope, CommandID: rand.Text(), Revision: view.Revision}
		if view.Offer != nil {
			command.HeroID, command.OfferRevision = view.Offer.Hero.ID, view.Offer.Revision
		}
		switch items[selected].Key {
		case 'T':
			if err := runGuildInstruction(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'C':
			class, err := selectRecruitClass(terminal)
			if err != nil {
				return err
			}
			if class == "" {
				continue
			}
			command.Action, command.Class = "request", class
		case 'D':
			id, err := chooseRecruitDismissal(terminal, view.Company)
			if err != nil {
				return err
			}
			if id == "" {
				continue
			}
			command.Action, command.HeroID = "dismiss", id
		case 'I':
			command.Action = "hire"
		case 'P':
			command.Action = "pass"
		case 'R':
			command.Action = "reroll"
		}
		notice = ""
		if _, err := client.OrderRecruit(ctx, command); err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) {
				return err
			}
			notice = terminalText(remote.Message)
		}
	}
}

func selectRecruitClass(terminal *door.Session) (founder.Class, error) {
	classes := founder.Classes()
	items := make([]screen.Item, 0, len(classes)+1)
	for i, class := range classes {
		items = append(items, screen.Item{Key: byte('1' + i), Label: string(class.ID)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to recruitment"})
	selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Request a class", Items: items, Theme: screen.Amber})
	if err != nil || selected < 0 || selected >= len(classes) {
		return "", err
	}
	return classes[selected].ID, nil
}

func chooseRecruitDismissal(terminal *door.Session, company []founder.Hero) (string, error) {
	items := make([]screen.Item, 0, len(company)+1)
	for i, hero := range company {
		items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(hero.Name), Detail: string(hero.Class)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to recruitment"})
	selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Dismiss an adventurer", Items: items, Theme: screen.Amber})
	if err != nil || selected < 0 || selected >= len(company) {
		return "", err
	}
	hero := company[selected]
	yes, err := screen.Confirm(menuPort{terminal}, terminal.GetKey, "Dismiss "+terminalText(hero.Name)+"?",
		"This adventurer keeps their issued kit. Recovered weapons return to the company reserve.", false)
	if err != nil || !yes {
		return "", err
	}
	return hero.ID, nil
}
