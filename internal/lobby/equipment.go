package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

const equipmentKeys = "123456789ACDEFGHIJKLMNOPSUVWXYZ"

func runEquipment(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	page := 0
	var notice string
	for {
		view, err := client.Equipment(ctx, scope)
		if err != nil {
			return err
		}
		count := min(8, len(view.Items))
		page = min(page, max(0, len(view.Items)-1)/8)
		end := min(len(view.Items), page*8+count)
		current := view.Items[page*8 : end]
		items := []screen.Item{}
		info := []string{}
		if view.Afield {
			info = append(info, "Finish the expedition to change company equipment.")
		}
		if len(view.Items) == 0 {
			info = append(info, "The company has no recovered weapons.")
		}
		if notice != "" {
			info = append(info, terminalText(notice))
		}
		for i, item := range current {
			label := item.Spec.Weapon.Name + " / " + equipmentHolder(view, item.Holder)
			if item.Readied {
				label += " (readied)"
			}
			items = append(items, screen.Item{Key: equipmentKeys[i], Label: terminalText(label)})
		}
		if page > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Previous weapons"})
		}
		if end < len(view.Items) {
			items = append(items, screen.Item{Key: 'N', Label: "Next weapons"})
		}
		items = append(items, screen.Item{Key: 'T', Label: "Town chest"}, screen.Item{Key: 'B', Label: "Back"})
		index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Company equipment",
			Subtitle: terminalText(view.Workshop), Info: info, Items: items, Theme: screen.Amber})
		if err != nil || index < 0 || items[index].Key == 'B' {
			return err
		}
		switch items[index].Key {
		case 'T':
			if err := runTownChest(ctx, terminal, client, scope); err != nil {
				return err
			}
			notice = ""
		case 'P':
			page--
		case 'N':
			page++
		default:
			notice, err = equipmentItem(ctx, terminal, client, scope, view, current[index])
			if err != nil {
				return err
			}
		}
	}
}

func equipmentHolder(view world.EquipmentView, id string) string {
	for _, member := range view.Members {
		if member.Hero.ID == id {
			return member.Hero.Name
		}
	}
	return "Company reserve"
}

func equipmentItem(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, view world.EquipmentView, item world.EquipmentItem) (string, error) {
	weapon := item.Spec.Weapon
	info := []string{fmt.Sprintf("%d AP   Reach %d   Damage 1d%d", weapon.AP, weapon.Range, weapon.DamageSides)}
	if item.Spec.Signature != "" {
		info = append(info, item.Spec.Signature)
	}
	info = append(info, terminalText("Holder    "+equipmentHolder(view, item.Holder)))
	for _, choice := range item.Spec.Choices {
		line := choice.Name + "   " + choice.Description
		if choice.ID == item.Enchantment {
			line += fmt.Sprintf("   Rank %d", item.Rank)
			if item.Investor != item.Holder {
				line += " (dormant)"
			}
		}
		info = append(info, line)
	}
	if item.Investor != "" {
		info = append(info, terminalText("Investor    "+equipmentHolder(view, item.Investor)))
	}
	items := []screen.Item{}
	if len(view.Members) > 0 && screen.KittyAvailable(terminal) {
		items = append(items, screen.Item{Key: 'V', Label: "Preview readied appearance"})
	}
	if !view.Afield && len(view.Members) > 0 {
		if item.Readied {
			items = append(items, screen.Item{Key: 'I', Label: "Ready issued weapon"})
		} else {
			items = append(items, screen.Item{Key: 'R', Label: "Ready this weapon"})
		}
		if len(view.Members) > 1 || item.Holder == "" {
			items = append(items, screen.Item{Key: 'L', Label: "Lend to a company adventurer"})
		}
		if view.Workshop != "" && item.Owner == scope.RulerID {
			if item.Rank < 2 && item.Holder != "" {
				items = append(items, screen.Item{Key: 'E', Label: fmt.Sprintf("Choose enchantment (%d points)", item.Rank+1)})
			}
			items = append(items, screen.Item{Key: 'S', Label: "Salvage weapon"})
		}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: terminalText(weapon.Name),
		Info: info, Items: items, Theme: screen.Amber})
	if err != nil || index < 0 || items[index].Key == 'B' {
		return "", err
	}
	order := world.EquipmentOrder{Scope: scope, CommandID: rand.Text(), Revision: view.Revision,
		ItemID: item.ID, ItemRevision: item.Revision, HeroID: item.Holder}
	switch items[index].Key {
	case 'V':
		for _, member := range view.Members {
			if member.Hero.ID == item.Holder || item.Holder == "" {
				picture, err := westgateui.EquipmentPortrait(member.Hero, item.Definition, item.Seed)
				if err != nil {
					return "", err
				}
				splash := screen.Splash{PNG: picture, Caption: terminalText(member.Hero.Name + " / " + weapon.Name), Theme: screen.Amber}
				err = splash.Show(menuPort{terminal}, terminal.GetKey)
				if errors.Is(err, screen.ErrUnavailable) {
					err = nil
				}
				return "", err
			}
		}
		return "", nil
	case 'R':
		order.Action = "ready"
		if item.Holder == "" {
			order.HeroID, err = chooseEquipmentMember(terminal, view, "", "Ready for whom?")
		}
	case 'I':
		order.Action = "issued"
	case 'L':
		order.Action = "lend"
		order.HeroID, err = chooseEquipmentMember(terminal, view, item.Holder, "Lend to whom?")
	case 'S':
		order.Action = "salvage"
		yes, err := screen.Confirm(menuPort{terminal}, terminal.GetKey, "Salvage "+terminalText(weapon.Name)+"?",
			"The workshop destroys this weapon and returns any invested points to their original investor.", false)
		if err != nil || !yes {
			return "", err
		}
	case 'E':
		order.Action = "enchant"
		order.Choice, err = chooseEquipmentEnchantment(terminal, view, item)
		if err != nil || order.Choice == "" {
			return "", err
		}
	}
	if err != nil || (order.Action != "salvage" && order.HeroID == "") {
		return "", err
	}
	if _, err := client.OrderEquipment(ctx, order); err != nil {
		var remote *world.RemoteError
		if errors.As(err, &remote) {
			return remote.Message, nil
		}
		return "", err
	}
	return "Company equipment updated.", nil
}

func chooseEquipmentMember(terminal *door.Session, view world.EquipmentView, exclude, title string) (string, error) {
	members := []world.EquipmentMember{}
	items := []screen.Item{}
	for _, member := range view.Members {
		if member.Hero.ID == exclude || member.Hero.Condition() != founder.Conscious {
			continue
		}
		items = append(items, screen.Item{Key: equipmentKeys[len(members)],
			Label: terminalText(member.Hero.Name + " / " + member.Hero.EquippedWeapon().Name)})
		members = append(members, member)
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: title, Items: items, Theme: screen.Amber})
	if err != nil || index < 0 || index >= len(members) {
		return "", err
	}
	return members[index].Hero.ID, nil
}

func chooseEquipmentEnchantment(terminal *door.Session, view world.EquipmentView, item world.EquipmentItem) (string, error) {
	points := 0
	for _, member := range view.Members {
		if member.Hero.ID == item.Holder {
			points = member.Points
		}
	}
	items := []screen.Item{}
	choices := []founder.Enchantment{}
	for _, choice := range item.Spec.Choices {
		if item.Rank != 0 && (item.Investor != item.Holder || item.Enchantment != choice.ID) {
			continue
		}
		choices = append(choices, choice)
		items = append(items, screen.Item{Key: equipmentKeys[len(choices)-1], Label: choice.Name + " / " + choice.Description})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Workshop enchantment",
		Info: []string{fmt.Sprintf("Rank %d costs %d points   Holder has %d", item.Rank+1, item.Rank+1, points),
			"The bonus applies while the investor wields this weapon."}, Items: items, Theme: screen.Amber})
	if err != nil || index < 0 || index >= len(choices) {
		return "", err
	}
	return choices[index].ID, nil
}
