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

func runTownChest(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	for {
		chest, err := client.TownChest(ctx, scope)
		if err != nil {
			return err
		}
		info, items := chestMenu(chest)
		if notice != "" {
			info = append(info, terminalText(notice))
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		picked, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Town chest", Subtitle: terminalText(chest.Town),
			Info: info, Items: items, Theme: screen.Amber})
		if err != nil || picked < 0 || items[picked].Key == 'B' {
			return err
		}
		var order world.ChestOrder
		switch items[picked].Key {
		case 'D':
			order, err = chooseChestDeposit(terminal, chest)
		case 'W':
			order, err = chooseChestWithdrawal(terminal, chest)
		case 'A':
			err = showChestActivity(terminal, chest)
		}
		if err != nil {
			return err
		}
		if order.Action == "" {
			continue
		}
		order.Scope, order.CommandID = scope, rand.Text()
		order.Origin, order.At, order.Revision = chest.Origin, chest.At, chest.Revision
		done, err := client.OrderChest(ctx, order)
		if err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) {
				return err
			}
			notice = remote.Message
			continue
		}
		notice = "Stored " + done.Transfer.Item.Spec.Weapon.Name + "."
		if order.Action == "withdraw" {
			notice = "Received " + done.Transfer.Item.Spec.Weapon.Name + " from " + done.Transfer.Depositor.Name + "."
		}
	}
}

func chestMenu(chest world.TownChest) ([]string, []screen.Item) {
	if !chest.Allowed {
		return []string{"Visit a town whose controller grants your company chest access."}, nil
	}
	count := fmt.Sprintf("%d stored weapons", len(chest.Stored))
	if len(chest.Stored) == 1 {
		count = "1 stored weapon"
	}
	info := []string{count}
	if chest.Controller != nil {
		info = append(info, terminalText("Chest controlled by "+chest.Controller.Name+"."))
	}
	items := []screen.Item{}
	if len(chest.Deposit) > 0 {
		items = append(items, screen.Item{Key: 'D', Label: "Deposit a weapon as a gift"})
	}
	if len(chest.Stored) > 0 {
		items = append(items, screen.Item{Key: 'W', Label: "Withdraw a gift"})
	}
	if len(chest.Recent) > 0 {
		items = append(items, screen.Item{Key: 'A', Label: "Recent withdrawals"})
	}
	return info, items
}

func chooseChestDeposit(terminal *door.Session, chest world.TownChest) (world.ChestOrder, error) {
	candidates := make([]screen.Item, len(chest.Deposit))
	for i, item := range chest.Deposit {
		candidates[i] = screen.Item{Label: terminalText(item.Spec.Weapon.Name), Detail: terminalText(equipmentHolder(world.EquipmentView{Members: chest.Members}, item.Holder))}
	}
	index, err := chooseChestEntry(terminal, "Deposit a gift", candidates)
	if err != nil || index < 0 {
		return world.ChestOrder{}, err
	}
	item := chest.Deposit[index]
	yes, err := screen.Confirm(menuPort{terminal}, terminal.GetKey, "Deposit "+terminalText(item.Spec.Weapon.Name)+"?",
		"Any ruler with current chest access may take it. The chest stays with the town if control changes.", false)
	if err != nil || !yes {
		return world.ChestOrder{}, err
	}
	return world.ChestOrder{Action: "deposit", ItemID: item.ID, ItemRevision: item.Revision}, nil
}

func chooseChestWithdrawal(terminal *door.Session, chest world.TownChest) (world.ChestOrder, error) {
	candidates := make([]screen.Item, len(chest.Stored))
	for i, entry := range chest.Stored {
		detail := "From " + entry.Depositor.Name
		if entry.Item.Rank > 0 {
			detail += " / Existing enchantment stays with its original investor."
		}
		candidates[i] = screen.Item{Label: terminalText(entry.Item.Spec.Weapon.Name), Detail: terminalText(detail)}
	}
	index, err := chooseChestEntry(terminal, "Withdraw a gift", candidates)
	if err != nil || index < 0 {
		return world.ChestOrder{}, err
	}
	hero, err := chooseEquipmentMember(terminal, world.EquipmentView{Members: chest.Members}, "", "Who receives the gift?")
	if err != nil || hero == "" {
		return world.ChestOrder{}, err
	}
	item := chest.Stored[index].Item
	return world.ChestOrder{Action: "withdraw", ItemID: item.ID, ItemRevision: item.Revision, HeroID: hero}, nil
}

func showChestActivity(terminal *door.Session, chest world.TownChest) error {
	const pageSize = 5
	for at := 0; ; {
		end := min(at+pageSize, len(chest.Recent))
		var info []string
		for _, entry := range chest.Recent[at:end] {
			info = append(info, terminalText(entry.Item.Spec.Weapon.Name+" / "+
				entry.Depositor.Name+" to "+entry.Withdrawer.Name+" on "+entry.WithdrawnOn))
		}
		var items []screen.Item
		if at > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Previous"})
		}
		if end < len(chest.Recent) {
			items = append(items, screen.Item{Key: 'N', Label: "Next"})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		picked, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: "Chest records", Info: info, Items: items, Theme: screen.Amber,
		})
		if err != nil || picked < 0 || items[picked].Key == 'B' {
			return err
		}
		if items[picked].Key == 'P' {
			at -= pageSize
		} else {
			at += pageSize
		}
	}
}

func chooseChestEntry(terminal *door.Session, title string, entries []screen.Item) (int, error) {
	const pageSize = 8
	for at := 0; ; {
		end := min(at+pageSize, len(entries))
		items := append([]screen.Item(nil), entries[at:end]...)
		for i := range items {
			items[i].Key = equipmentKeys[i]
		}
		if at > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Previous"})
		}
		if end < len(entries) {
			items = append(items, screen.Item{Key: 'N', Label: "Next"})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		picked, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: title, Items: items, Theme: screen.Amber})
		if err != nil || picked < 0 || items[picked].Key == 'B' {
			return -1, err
		}
		switch items[picked].Key {
		case 'P':
			at -= pageSize
		case 'N':
			at += pageSize
		default:
			return at + picked, nil
		}
	}
}
