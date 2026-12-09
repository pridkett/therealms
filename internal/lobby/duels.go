package lobby

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func runDuels(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) error {
	notice := ""
	for ctx.Err() == nil {
		list, err := client.Duels(ctx, scope)
		if err != nil {
			return err
		}
		items := []screen.Item{
			{Key: 'O', Label: "Offer a duel", Detail: "Challenge a company you meet on the overland map."},
			{Key: 'B', Label: "Back to your ruler"},
		}
		keys := "123456789ACDEFGHIJKLMNPQRSTUVWXZ"
		matches := list.Duels[:min(len(list.Duels), len(keys))]
		for i, match := range matches {
			items = append(items, screen.Item{Key: keys[i],
				Label: fmt.Sprintf("%s · %s", terminalText(duelOpponent(match, scope.RulerID)), match.Status)})
		}
		menu := screen.Menu{Title: "Duels", Info: []string{notice}, Items: items, Theme: screen.Amber}
		selection, err := chooseAdventureArt(terminal, terminal.GetKey, menu, duelArtwork)
		if err != nil || selection < 0 || items[selection].Key == 'B' {
			return err
		}
		notice = ""
		switch {
		case selection == 0 && len(list.Candidates) == 0:
			err = showNoDuelRivals(terminal, menu)
		case selection == 0:
			notice, err = offerDuel(ctx, terminal, client, scope, list.Candidates)
		default:
			notice, err = inspectDuel(ctx, terminal, client, scope, matches[selection-2].ID, sound)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func duelOpponent(d world.Duel, own string) string {
	if d.Parties[0].Ruler.ID == own {
		return d.Parties[1].Ruler.Name
	}
	return d.Parties[0].Ruler.Name
}

func duelTerms(terms world.DuelTerms) string {
	if !terms.Consequential {
		return "Practice · Health, spells and supplies restored · No gold, loot or XP"
	}
	return fmt.Sprintf("Consequential · Wounds and costs persist · Each company stakes %d gold", terms.Wager)
}

func offerDuel(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, candidates []world.PublicRuler) (string, error) {
	keys := "123456789ACDEFGHIJKLMNOPQRSTUVWYZ"
	items := make([]screen.Item, 0, len(candidates)+1)
	for i, person := range candidates {
		items = append(items, screen.Item{Key: keys[i], Label: terminalText(person.Name)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	choice, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
		Title: "Choose an opposing company", Items: items, Theme: screen.Amber,
	}, duelArtwork)
	if err != nil || choice < 0 || choice >= len(candidates) {
		return "", err
	}
	opponent := candidates[choice]
	mode, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
		Title: "Duel terms", Subtitle: terminalText(opponent.Name), Theme: screen.Amber,
		Items: []screen.Item{{Key: 'P', Label: "Practice · No lasting consequences"},
			{Key: 'C', Label: "Consequential · Persistent wounds"}, {Key: 'B', Label: "Back"}}, Default: 0,
	}, duelArtwork)
	if err != nil || mode < 0 || mode == 2 {
		return "", err
	}
	var terms world.DuelTerms
	if mode == 1 {
		text, ok, err := editField(terminal, "Company gold wager", []string{
			"Each company stakes this amount. Victory takes both stakes.",
			"A draw returns both stakes. Wounds and spent resources persist.",
		}, 7)
		if err != nil || !ok {
			return "", err
		}
		wager, err := strconv.Atoi(text)
		if err != nil || wager < 0 || wager > 1000000 {
			return "Enter a whole gold amount from 0 to 1000000.", nil
		}
		terms = world.DuelTerms{Consequential: true, Wager: wager}
	}
	confirmed, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
		Title: "Offer a duel to " + terminalText(opponent.Name), Info: []string{duelTerms(terms)}, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'O', Label: "Offer these terms"}, {Key: 'B', Label: "Back"}}, Default: 1,
	}, duelArtwork)
	if err != nil || confirmed != 0 {
		return "", err
	}
	_, err = client.OrderDuel(ctx, world.DuelCommand{
		DuelQuery: world.DuelQuery{Scope: scope}, CommandID: rand.Text(),
		Action: "offer", Target: opponent.ID, Terms: terms,
	})
	if err != nil {
		return err.Error(), nil
	}
	return "Duel invitation sent.", nil
}

func inspectDuel(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, id string, sound *doorsound.Player) (string, error) {
	for ctx.Err() == nil {
		match, err := client.Duel(ctx, world.DuelQuery{Scope: scope, ID: id})
		if err != nil {
			return err.Error(), nil
		}
		if match.Recap != nil {
			return "", westgateui.ShowDuelRecap(terminal, scope.RulerID, match)
		}
		info := []string{duelTerms(match.Terms)}
		if !match.Terms.Consequential {
			info = append(info, "The yard lends Charm Person and Dominate Person to practice wizards.")
		}
		for _, side := range match.Parties {
			names := make([]string, len(side.Heroes))
			for i, hero := range side.Heroes {
				names[i] = terminalText(hero)
			}
			info = append(info, terminalText(side.Ruler.Name)+" · "+strings.Join(names, ", "))
		}
		var items []screen.Item
		switch match.Status {
		case world.DuelOffered:
			if match.Parties[0].Ruler.ID == scope.RulerID {
				items = []screen.Item{{Key: 'C', Label: "Cancel invitation"}}
			} else {
				items = []screen.Item{{Key: 'A', Label: "Accept these terms"}, {Key: 'D', Label: "Decline invitation"}}
			}
		case world.DuelLive:
			items = []screen.Item{{Key: 'R', Label: "Resume duel"}, {Key: 'Y', Label: "Yield your company"}}
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back to duels"})
		choice, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
			Title: terminalText(duelOpponent(match, scope.RulerID)), Subtitle: string(match.Status),
			Info: info, Items: items, Default: len(items) - 1, Theme: screen.Amber,
		}, duelArtwork)
		if err != nil || choice < 0 || items[choice].Key == 'B' {
			return "", err
		}
		action := ""
		switch items[choice].Key {
		case 'A':
			action = "accept"
		case 'D':
			action = "decline"
		case 'C':
			action = "cancel"
		case 'R':
			if err := westgateui.PlayDuel(ctx, terminal, client, scope, match, sound); err != nil {
				return "", err
			}
			return "", nil
		case 'Y':
			selection, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
				Title: "Yield this duel?", Info: []string{duelTerms(match.Terms)}, Theme: screen.Amber,
				Items: []screen.Item{{Key: 'Y', Label: "Yield and settle"}, {Key: 'B', Label: "Continue duel"}}, Default: 1,
			})
			if err != nil {
				return "", err
			}
			if selection != 0 {
				continue
			}
			action = "yield"
		}
		reply, err := client.OrderDuel(ctx, world.DuelCommand{
			DuelQuery: world.DuelQuery{Scope: scope, ID: id}, CommandID: rand.Text(),
			Revision: match.Revision, Action: action, Terms: match.Terms,
		})
		if err != nil {
			return err.Error(), nil
		}
		switch reply.Duel.Status {
		case world.DuelLive:
			return "", westgateui.PlayDuel(ctx, terminal, client, scope, reply.Duel, sound)
		case world.DuelFinished:
			return "", westgateui.ShowDuelRecap(terminal, scope.RulerID, reply.Duel)
		default:
			return "Duel " + string(reply.Duel.Status) + ".", nil
		}
	}
	return "", ctx.Err()
}
