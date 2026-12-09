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

func runRendezvous(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	menu := socialView{ctx: ctx, terminal: terminal, client: client, scope: scope}
	for {
		state, err := client.Rendezvous(ctx, scope)
		if err != nil {
			return err
		}
		invitations := state.Invitations[:min(9, len(state.Invitations))]
		var info []string
		var items []screen.Item
		if state.Locked {
			info = append(info, "The expedition has started and its roster is locked.")
		}
		if state.LeaderName != "" {
			info = append(info, "Following "+terminalText(state.LeaderName)+".")
		}
		for _, party := range state.Followers {
			if party.ID != state.Self {
				info = append(info, terminalText(party.Name)+" is following.")
			}
		}
		for _, signal := range state.Signals[:min(4, len(state.Signals))] {
			text := terminalText(signal.Text)
			if signal.Kind == "ping" {
				text = fmt.Sprintf("Marked hex %d,%d.", signal.At.Q, signal.At.R)
			}
			info = append(info, terminalText(signal.Author.Name)+": "+text)
		}
		for i, invite := range invitations {
			other := invite.Leader.Name
			if invite.Leader.ID == state.Self {
				other = invite.Guest.Name
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(other), Detail: invite.Status})
		}
		items = append(items, screen.Item{Key: 'I', Label: "Invite a ruler", Disabled: state.Locked || state.Leader != ""},
			screen.Item{Key: 'C', Label: "Send party chat", Disabled: len(state.Followers) == 0},
			screen.Item{Key: 'P', Label: "Ping your hex", Disabled: len(state.Followers) == 0},
			screen.Item{Key: 'R', Label: "Refresh"}, screen.Item{Key: 'B', Label: "Back to your ruler"})
		selected, err := menu.menu("Expedition rendezvous", info, items)
		if err != nil || selected < 0 {
			return err
		}
		var command world.RendezvousCommand
		var chosen bool
		switch items[selected].Key {
		case 'B':
			return nil
		case 'R':
			continue
		case 'I':
			command, chosen, err = newInvitation(&menu)
		case 'P':
			command, chosen = world.RendezvousCommand{Action: "ping"}, true
		case 'C':
			var line string
			line, chosen, err = editField(terminal, "Party chat", nil, 240)
			command = world.RendezvousCommand{Action: "chat", Text: line}
		default:
			command, chosen, err = inviteDecision(&menu, state, invitations[selected])
		}
		if err != nil {
			return err
		}
		if !chosen {
			continue
		}
		command.Scope, command.CommandID = scope, rand.Text()
		if _, err := client.OrderRendezvous(ctx, command); err != nil {
			var failure *world.RemoteError
			if !errors.As(err, &failure) {
				return err
			}
			menu.notice = terminalText(failure.Message)
		}
	}
}

func newInvitation(v *socialView) (world.RendezvousCommand, bool, error) {
	contacts, err := v.client.Contacts(v.ctx, world.ContactsQuery{Scope: v.scope})
	if err != nil {
		return world.RendezvousCommand{}, false, err
	}
	people := contacts.Rulers[:min(9, len(contacts.Rulers))]
	var items []screen.Item
	for i, ruler := range people {
		items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(ruler.Name)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := v.menu("Invite to your current hex", nil, items)
	if err != nil || index < 0 || index == len(people) {
		return world.RendezvousCommand{}, false, err
	}
	objective, accepted, err := editField(v.terminal, "Expedition objective", []string{"Describe why the parties will meet."}, 120)
	if err != nil || !accepted {
		return world.RendezvousCommand{}, false, err
	}
	terms, accepted, err := editField(v.terminal, "Invitation terms", []string{"Describe the proposed terms. The offer expires in four hours."}, 160)
	if err != nil || !accepted {
		return world.RendezvousCommand{}, false, err
	}
	return world.RendezvousCommand{Action: "invite", Target: people[index].ID, Objective: objective, Terms: terms}, true, nil
}

func inviteDecision(v *socialView, state world.RendezvousState, invitation world.Invitation) (world.RendezvousCommand, bool, error) {
	info := []string{
		fmt.Sprintf("Meeting hex %d,%d", invitation.Meeting.Q, invitation.Meeting.R),
		terminalText(invitation.Objective), terminalText(invitation.Terms),
	}
	var items []screen.Item
	if invitation.Guest.ID == state.Self {
		switch invitation.Status {
		case "offered":
			items = append(items, screen.Item{Key: 'A', Label: "Accept at the meeting site"},
				screen.Item{Key: 'D', Label: "Decline"})
		case "accepted":
			items = append(items, screen.Item{Key: 'F', Label: "Follow the leader"})
		}
	}
	switch invitation.Status {
	case "offered", "accepted", "following":
		items = append(items, screen.Item{Key: 'L', Label: "Leave this invitation"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := v.menu("Expedition invitation", info, items)
	if err != nil || index < 0 || items[index].Key == 'B' {
		return world.RendezvousCommand{}, false, err
	}
	return world.RendezvousCommand{
		Action:     map[byte]string{'A': "accept", 'D': "decline", 'F': "follow", 'L': "leave"}[items[index].Key],
		Invitation: invitation.ID, Revision: invitation.Revision,
	}, true, nil
}
