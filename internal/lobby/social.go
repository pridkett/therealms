package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

type socialView struct {
	ctx      context.Context
	terminal *door.Session
	client   *world.Client
	scope    world.Scope
	notice   string
}

func runSocial(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	view := socialView{ctx: ctx, terminal: terminal, client: client, scope: scope}
	var filter string
	for {
		contacts, err := client.Contacts(ctx, world.ContactsQuery{Scope: scope, Name: filter})
		if err != nil {
			return err
		}
		people := contacts.Rulers[:min(9, len(contacts.Rulers))]
		var items []screen.Item
		for i, ruler := range people {
			items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(ruler.Name)})
		}
		items = append(items, screen.Item{Key: 'S', Label: "Find a ruler"},
			screen.Item{Key: 'P', Label: "Personal pacts"}, screen.Item{Key: 'B', Label: "Back to your ruler"})
		index, err := view.menu("Contacts", nil, items)
		if err != nil || index < 0 {
			return err
		}
		switch items[index].Key {
		case 'B':
			return nil
		case 'P':
			if err := view.pacts(contacts); err != nil {
				return err
			}
		case 'S':
			name, confirmed, err := editField(terminal, "Find a ruler", []string{"Search public ruler names."}, 80)
			if err != nil {
				return err
			}
			if confirmed {
				filter = name
			}
		default:
			if err := view.profile(people[index]); err != nil {
				return err
			}
		}
	}
}

func (v *socialView) menu(title string, info []string, items []screen.Item) (int, error) {
	if v.notice != "" {
		info = append(info, v.notice)
		v.notice = ""
	}
	return screen.Choose(menuPort{v.terminal}, v.terminal.GetKey, screen.Menu{
		Title: title, Info: info, Items: items, Theme: screen.Amber,
	})
}

func (v *socialView) order(command world.PactCommand) error {
	command.Scope, command.CommandID = v.scope, rand.Text()
	receipt, err := v.client.OrderPact(v.ctx, command)
	if err == nil {
		if receipt.Pact != nil {
			v.notice = "Personal pact " + string(receipt.Pact.Status) + "."
		} else {
			v.notice = "Endorsement published."
		}
		return nil
	}
	var refusal *world.RemoteError
	if !errors.As(err, &refusal) {
		return err
	}
	v.notice = terminalText(refusal.Message)
	return nil
}

func (v *socialView) profile(target world.PublicRuler) error {
	query := world.RulerQueryScope{Scope: v.scope, Target: target.ID}
	profile, err := v.client.RulerProfile(v.ctx, query)
	if err != nil {
		return err
	}
	info := []string{}
	for _, deed := range profile.Deeds[:min(3, len(profile.Deeds))] {
		info = append(info, deed.BoardDay+"  "+terminalText(deed.Text))
	}
	for _, e := range profile.Endorsements[:min(3, len(profile.Endorsements))] {
		line := fmt.Sprintf("%s  %s: %s", e.BoardDay, terminalText(e.Author.Name), terminalText(e.Text))
		info = append(info, line)
	}
	access, err := v.client.AlliedAccess(v.ctx, query)
	if err != nil {
		return err
	}
	if access.Present {
		var choices []string
		if access.Temple {
			choices = append(choices, "temple")
		}
		if access.Chest {
			choices = append(choices, "shared chest")
		}
		if len(choices) > 0 {
			info = append(info, "Allied access to "+strings.Join(choices, " and ")+".")
		}
	}
	items := []screen.Item{
		{Key: 'O', Label: "Offer a personal pact", Detail: "Visits to each other's temples."},
		{Key: 'C', Label: "Offer a pact with chest access", Detail: "Include temples and shared chests in the agreement."},
		{Key: 'E', Label: "Sign a public endorsement"}, {Key: 'H', Label: "Visit the allied temple", Disabled: !access.Temple},
		{Key: 'B', Label: "Back"},
	}
	selected, err := v.menu(terminalText(target.Name), info, items)
	if err != nil || selected < 0 {
		return err
	}
	switch items[selected].Key {
	case 'H':
		return visitTemple(v.ctx, v.terminal, v.client, v.scope, target.ID)
	case 'O', 'C':
		return v.order(world.PactCommand{Action: "offer", Target: target.ID, Chest: items[selected].Key == 'C'})
	case 'E':
		text, saved, err := editField(v.terminal, "Public endorsement", []string{"Your in-game name will appear on the endorsement."}, 180)
		if err != nil || !saved {
			return err
		}
		return v.order(world.PactCommand{Action: "endorse", Target: target.ID, Text: text})
	}
	return nil
}

func (v *socialView) pacts(contacts world.Contacts) error {
	pacts := contacts.Pacts[:min(9, len(contacts.Pacts))]
	var items []screen.Item
	for i, pact := range pacts {
		other, label := pact.Proposer, string(pact.Status)
		if pact.Proposer.ID == contacts.Self {
			other = pact.Recipient
			if pact.Status == world.PactOffered {
				label = "outgoing offer"
			}
		} else if pact.Status == world.PactOffered {
			label = "incoming offer"
		}
		items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(other.Name), Detail: label})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := v.menu("Personal pacts", nil, items)
	if err != nil || index < 0 || index == len(pacts) {
		return err
	}
	pact := pacts[index]
	info := []string{"Status " + string(pact.Status), "Pact terms include the temples of both rulers."}
	if pact.Chest {
		info = append(info, "Pact terms also include shared town chests.")
	}
	items = nil
	if pact.Status == world.PactOffered && pact.Recipient.ID == contacts.Self {
		items = append(items, screen.Item{Key: 'A', Label: "Accept"}, screen.Item{Key: 'D', Label: "Decline"})
	}
	if pact.Status == world.PactOffered || pact.Status == world.PactActive {
		items = append(items, screen.Item{Key: 'E', Label: "End pact"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err = v.menu("Terms of the pact", info, items)
	if err != nil || index < 0 || items[index].Key == 'B' {
		return err
	}
	return v.order(world.PactCommand{
		Action: map[byte]string{'A': "accept", 'D': "decline", 'E': "end"}[items[index].Key],
		PactID: pact.ID, Revision: pact.Revision,
	})
}
