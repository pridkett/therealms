package lobby

import (
	"context"
	"crypto/rand"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

func runBattleRelief(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("war")
	current, err := client.BattleRelief(ctx, scope)
	if err != nil {
		return err
	}
	contacts, err := client.Contacts(ctx, world.ContactsQuery{Scope: scope})
	if err != nil {
		return err
	}
	items := []screen.Item{}
	var eligible []world.PublicRuler
	info := []string{"A pact ally in the battle can direct your adventurers after reconnect grace expires."}
	if current.Ruler != nil {
		info = append(info, "Appointed: "+current.Ruler.Name)
	}
	for _, pact := range contacts.Pacts {
		if pact.Status != world.PactActive {
			continue
		}
		ally := pact.Proposer
		if ally.ID == scope.RulerID {
			ally = pact.Recipient
		}
		var shortcut byte
		if len(eligible) < 9 {
			shortcut = byte('1' + len(eligible))
		}
		items = append(items, screen.Item{Key: shortcut, Label: ally.Name})
		eligible = append(eligible, ally)
	}
	items = append(items, screen.Item{Key: 'C', Label: "Clear appointment"}, screen.Item{Key: 'B', Label: "Back"})
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: "Relief commander", Info: info, Items: items, Default: len(items) - 1, Theme: screen.Amber,
	})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return err
	}
	order := world.ReliefOrder{Scope: scope, CommandID: rand.Text()}
	if i < len(eligible) {
		order.Ruler = eligible[i].ID
	}
	_, err = client.SetBattleRelief(ctx, order)
	return err
}
