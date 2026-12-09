package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

func runGuildInstruction(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var message string
	for {
		view, err := client.GuildInstruction(ctx, scope)
		if err != nil {
			return err
		}
		info := []string{}
		if view.Hall == nil {
			info = append(info, "Visit your home or an allied guildhall to train.")
		} else {
			info = append(info, fmt.Sprintf("Generalist instructors through level %d   %s has %d available gold",
				view.Ceiling, terminalText(view.Sponsor), view.Gold))
			if view.Ceiling >= 12 {
				info = append(info, fmt.Sprintf("Master school slots available %d", view.Slots))
			}
			for _, school := range view.Schools {
				info = append(info, school.Name)
			}
		}
		if message != "" {
			info = append(info, message)
		}
		items := make([]screen.Item, 0, len(view.Lessons)+1)
		for i, lesson := range view.Lessons {
			label := fmt.Sprintf("%s   Level %d %s", terminalText(lesson.Hero.Name), lesson.Hero.Level, classLabel(lesson.Hero.Class))
			detail := lesson.Unavailable
			if detail == "" {
				detail = "Ready to train"
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: label, Detail: detail})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back to recruitment"})
		picked, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: "Guild instruction", Subtitle: terminalText(view.Town), Items: items, Info: info, Theme: screen.Amber,
		})
		if err != nil || picked < 0 || picked >= len(view.Lessons) {
			return err
		}
		message, err = instructionLesson(ctx, terminal, client, scope, view, view.Lessons[picked])
		if err != nil {
			return err
		}
	}
}

func instructionLesson(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, guild world.GuildInstruction,
	lesson world.GuildLesson) (string, error) {
	hero := lesson.Hero
	info := []string{fmt.Sprintf("Level %d %s   %s XP", hero.Level, classLabel(hero.Class), hero.Experience)}
	if hero.Specialty != nil {
		info = append(info, fmt.Sprintf("%s rank %d", titleWord(string(hero.Specialty.Discipline)), hero.Specialty.Rank))
	}
	if lesson.Unavailable != "" {
		info = append(info, lesson.Unavailable)
	}
	if lesson.NextLevel > 0 {
		info = append(info, fmt.Sprintf("Level %d adds %d maximum HP for %d gold from %s.",
			lesson.NextLevel, lesson.HPGain, lesson.Tuition, terminalText(guild.Sponsor)))
		if lesson.ProficiencyGain > 0 {
			info = append(info, fmt.Sprintf("Training increases proficiency by %d.", lesson.ProficiencyGain))
		}
	}
	if hero.Specialty != nil && lesson.NextRank > hero.Specialty.Rank {
		info = append(info, fmt.Sprintf("The next level advances your school to rank %d.", lesson.NextRank))
	}
	items := make([]screen.Item, 0, len(lesson.Inductions)+2)
	for i, school := range lesson.Inductions {
		items = append(items, screen.Item{Key: byte('1' + i), Label: "Join the " + school.Name, Detail: school.Benefit})
	}
	if lesson.Unavailable == "" {
		items = append(items, screen.Item{Key: 'T', Label: fmt.Sprintf("Train to level %d", lesson.NextLevel)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to the guild"})
	chosen, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: terminalText(hero.Name), Items: items, Info: info, Theme: screen.Amber,
	})
	if err != nil || chosen < 0 || items[chosen].Key == 'B' {
		return "", err
	}
	order := world.InstructionOrder{Scope: scope, CommandID: rand.Text(), HeroID: hero.ID, Revision: guild.Revision, Action: "train"}
	if chosen < len(lesson.Inductions) {
		school := lesson.Inductions[chosen]
		confirmed, err := screen.Confirm(menuPort{terminal}, terminal.GetKey, "Join the "+school.Name+" permanently?",
			school.Benefit+" "+school.TradeOff+" Future training requires this discipline and costs double tuition.", false)
		if err != nil || !confirmed {
			return "", err
		}
		order.Action, order.Discipline = "induct", school.Discipline
	}
	receipt, err := client.OrderInstruction(ctx, order)
	if err != nil {
		var remote *world.RemoteError
		if errors.As(err, &remote) {
			return terminalText(remote.Message), nil
		}
		return "", err
	}
	if order.Action == "induct" {
		return terminalText(hero.Name) + " has joined the " + lesson.Inductions[chosen].Name + " at rank 1.", nil
	}
	return fmt.Sprintf("%s reached level %d. Tuition paid %d gold.", terminalText(hero.Name), lesson.NextLevel, receipt.Paid), nil
}
