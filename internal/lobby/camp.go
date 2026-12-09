package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const campReadTime = 2 * time.Second

var errCampTick = errors.New("advance recovery after waiting for a stop")
var errCampRefresh = errors.New("refresh shared camp after waiting")

func runCamp(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) (bool, error) {
	view, err := client.Camp(ctx, scope)
	if err != nil {
		return false, err
	}
	var notice string
	for {
		action, err := chooseCamp(terminal, view, notice)
		if err != nil {
			return false, err
		}
		if action == 'W' {
			return true, nil
		}
		if action == 'B' && view.Phase != camp.Resting {
			return false, nil
		}
		cmd := camp.Command{Action: campAction(action)}
		switch action {
		case 'F':
			view, err = client.Camp(ctx, scope)
			if err != nil {
				return false, err
			}
			continue
		case 'B':
			cmd.Action = camp.Pause
		case 'V':
			if err := showCampParty(terminal, view); err != nil {
				return false, err
			}
			continue
		case 'P':
			var selected bool
			cmd, selected, err = chooseCampPreparation(terminal, view)
			if err != nil {
				return false, err
			}
			if !selected {
				continue
			}
		}
		receipt, err := client.OrderCamp(ctx, world.CampOrder{
			Scope: scope, CommandID: rand.Text(), Revision: view.Revision, Order: cmd,
		})
		if err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) || (remote.Code != "camp_revision" && remote.Code != "camp_unavailable") {
				return false, err
			}
			notice = terminalText(remote.Message)
			view, err = client.Camp(ctx, scope)
			if err != nil {
				return false, err
			}
			continue
		}
		notice, view = "", receipt.View
		if cmd.Action == camp.Step {
			switch view.Last.Kind {
			case "cure":
				sound.Play("spell")
			case "ambush":
				sound.Play("notification")
			}
		}
		if action == 'B' || view.Attendance == camp.Departed {
			return false, nil
		}
	}
}

func campAction(key byte) camp.Action {
	switch key {
	case 'R':
		return camp.Begin
	case 'J':
		return camp.Join
	case 'K':
		return camp.Skip
	case 'N':
		return camp.Step
	case 'S':
		return camp.Pause
	case 'U':
		return camp.Resume
	case 'X':
		return camp.Break
	}
	return ""
}

func chooseCamp(terminal *door.Session, view world.CampView, notice string) (byte, error) {
	title := "Camp"
	subtitle := elapsedCamp(view.Elapsed)
	switch view.Site {
	case camp.Inn:
		title = "Home inn"
	case camp.Shelter:
		title = "Loading room camp"
	case camp.Passage:
		title = "Pump-house passage camp"
	}
	if view.Shared && view.Site != "" {
		title = "Shared " + strings.ToLower(title)
	}
	if view.Site != "" {
		if view.Risk > 0 {
			subtitle += fmt.Sprintf(" | Patrol risk 1 in %d each stretch", view.Risk)
		} else {
			subtitle += " | Protected"
		}
	}
	info := []string{terminalText(notice), view.Reason}
	if view.Last.Text != "" {
		info = append(info, terminalText(view.Last.Text))
	}
	if view.Next != "" {
		info = append(info, terminalText(view.Next))
	}
	items := campItems(view)
	next := terminal.GetKey
	wait := error(nil)
	if view.Shared && (view.Phase == camp.Proposed || view.Phase == camp.Paused) {
		wait = errCampRefresh
	} else if view.Phase == camp.Resting {
		wait = errCampTick
	}
	if wait != nil {
		next = func() (door.Key, error) {
			key, ready, err := terminal.KeyWithin(campReadTime)
			if err == nil && !ready {
				return 0, wait
			}
			return key, err
		}
	}
	chosen, err := screen.Choose(menuPort{terminal}, next, screen.Menu{
		Title: title, Subtitle: subtitle, Info: slices.DeleteFunc(info, func(text string) bool { return text == "" }),
		Items: items, Default: 0, Theme: screen.Amber,
	})
	switch {
	case errors.Is(err, errCampTick):
		return 'N', nil
	case errors.Is(err, errCampRefresh):
		return 'F', nil
	case err != nil || chosen < 0:
		return 'B', err
	default:
		return items[chosen].Key, nil
	}
}

func campItems(view world.CampView) []screen.Item {
	var items []screen.Item
	switch view.Phase {
	case camp.Ready, camp.Closed:
		if view.Site != "" {
			label := "Rest until healed"
			if view.Shared {
				label = "Propose camp"
			}
			items = append(items, screen.Item{Key: 'R', Label: label})
		}
	case camp.Proposed:
		if view.Attendance == camp.Invited {
			items = append(items, screen.Item{Key: 'J', Label: "Join camp"})
		}
	case camp.Resting:
		items = append(items, screen.Item{Key: 'S', Label: "Stop recovery"}, screen.Item{Key: 'N', Label: "Next recovery step"})
	case camp.Paused:
		if !view.Shared || view.LocalPhase == camp.Paused {
			items = append(items, screen.Item{Key: 'U', Label: "Resume recovery"})
		}
	case camp.Ambushed:
		items = append(items, screen.Item{Key: 'W', Label: "Return to battle"})
	}
	if len(view.Party) > 0 {
		items = append(items, screen.Item{Key: 'V', Label: "Party health and prepared spells"})
	}
	preparable := view.Phase == camp.Ready || view.Phase == camp.Resting || view.Phase == camp.Paused
	if view.Shared {
		preparable = view.Attendance == camp.Staying && (view.LocalPhase == camp.Resting || view.LocalPhase == camp.Paused)
		if view.Elapsed == 0 && (view.Phase == camp.Proposed || view.Phase == camp.Resting || view.Phase == camp.Paused) {
			items = append(items, screen.Item{Key: 'K', Label: "Skip camp through an exit"})
		}
	}
	if view.Site != "" && preparable && slices.ContainsFunc(view.Party, campCaster) {
		items = append(items, screen.Item{Key: 'P', Label: "Choose spells for next rest"})
	}
	if view.Phase != camp.Ready && view.Phase != camp.Closed && (!view.Shared || view.Phase != camp.Ambushed) {
		items = append(items, screen.Item{Key: 'X', Label: "Break camp"})
	}
	return append(items, screen.Item{Key: 'B', Label: "Back to ruler"})
}

func elapsedCamp(seconds int64) string {
	return fmt.Sprintf("Camp time %dd %dh", seconds/86400, seconds/3600%24)
}

func campCaster(member camp.Member) bool { return member.HP > 0 && member.Slots > 0 }

func showCampParty(terminal *door.Session, view world.CampView) error {
	info := make([]string, 0, len(view.Party)*2)
	for _, member := range view.Party {
		line := fmt.Sprintf("%s %d/%d HP", member.Name, member.HP, member.MaxHP)
		if len(member.Prepared) > 0 {
			var uses []string
			for _, use := range member.Prepared {
				uses = append(uses, fmt.Sprintf("%s %d/%d", spellLabel(use.Spell), use.Remaining, use.Prepared))
			}
			line += " | " + strings.Join(uses, ", ")
		}
		info = append(info, terminalText(line))
		if planned, found := view.Plans[member.ID]; found {
			var spells []string
			for _, use := range planned {
				spells = append(spells, fmt.Sprintf("%s x%d", spellLabel(use.Spell), use.Uses))
			}
			if len(spells) == 0 {
				spells = append(spells, "no spells")
			}
			info = append(info, "After rest: "+strings.Join(spells, ", "))
		}
	}
	_, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Party at camp", Info: info, Theme: screen.Amber, Default: 0,
		Items: []screen.Item{{Key: 'B', Label: "Back to camp"}},
	})
	return err
}

func chooseCampPreparation(terminal *door.Session, view world.CampView) (camp.Command, bool, error) {
	var options []camp.Member
	var items []screen.Item
	for _, member := range view.Party {
		if campCaster(member) {
			items = append(items, screen.Item{Key: byte('1' + len(items)), Label: terminalText(member.Name)})
			options = append(options, member)
		}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Prepare spells", Items: items, Default: 0, Theme: screen.Amber,
	})
	if err != nil || i < 0 || i >= len(options) {
		return camp.Command{}, false, err
	}
	caster := options[i]
	prepared, changed := view.Plans[caster.ID]
	if !changed {
		for _, use := range caster.Prepared {
			prepared = append(prepared, founder.Preparation{Spell: use.Spell, Uses: use.Prepared})
		}
	}
	return editCampPreparation(terminal, caster, prepared)
}

func editCampPreparation(terminal *door.Session, caster camp.Member, prepared []founder.Preparation) (camp.Command, bool, error) {
	counts := make([]int, len(caster.Known))
	for _, use := range prepared {
		if i := slices.Index(caster.Known, use.Spell); i >= 0 {
			counts[i] = use.Uses
		}
	}
	for {
		var items []screen.Item
		used := 0
		for i, spell := range caster.Known {
			items = append(items, screen.Item{Key: byte('1' + i), Label: fmt.Sprintf("%s x%d", spellLabel(spell), counts[i])})
			used += counts[i]
		}
		items = append(items, screen.Item{Key: 'S', Label: "Save for after rest"}, screen.Item{Key: 'B', Label: "Back"})
		i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: terminalText(caster.Name), Subtitle: fmt.Sprintf("Prepared slots %d/%d", used, caster.Slots),
			Items: items, Default: 0, Theme: screen.Amber,
		})
		if err != nil || i < 0 || items[i].Key == 'B' {
			return camp.Command{}, false, err
		}
		if items[i].Key == 'S' {
			var plan []founder.Preparation
			for j, count := range counts {
				if count > 0 {
					plan = append(plan, founder.Preparation{Spell: caster.Known[j], Uses: count})
				}
			}
			return camp.Command{Action: camp.Prepare, Hero: caster.ID, Prepared: plan}, true, nil
		}
		counts[i]++
		if used == caster.Slots {
			counts[i] = 0
		}
	}
}

func spellLabel(spell founder.Spell) string {
	value := strings.ReplaceAll(string(spell), "_", " ")
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}
