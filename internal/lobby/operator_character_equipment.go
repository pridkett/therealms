package lobby

import (
	"fmt"
	"image"
	"slices"
	"strconv"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const operatorCharacterPageSize = 8

// selectList keeps long gear and spell catalogs accessible in compact terminals.
func (e *operatorCharacterEditor) selectList(title string, items []screen.Item, selected int,
	picture func(int) image.Image, info ...string,
) (int, error) {
	if len(items) == 0 {
		_, err := e.menu(title, nil, "No choices are available.")
		return -1, err
	}
	page := max(0, selected) / operatorCharacterPageSize
	for {
		start := page * operatorCharacterPageSize
		end := min(len(items), start+operatorCharacterPageSize)
		options := slices.Clone(items[start:end])
		for i := range options {
			options[i].Key = byte('1' + i)
		}
		if start != 0 {
			options = append(options, choice('P', "Previous page", ""))
		}
		if end < len(items) {
			options = append(options, choice('N', "Next page", ""))
		}
		options = append(options, backChoice("Back"))
		index, err := chooseAdventureArt(e.visuals.terminal, e.visuals.terminal.GetKey, screen.Menu{
			Title: title, Subtitle: e.hero.Name, Info: info, Items: options, Theme: screen.Amber,
			Default: min(max(0, selected-start), end-start-1),
		}, func(item screen.Item) image.Image {
			if picture != nil && item.Key >= '1' && int(item.Key-'1') < end-start {
				return picture(start + int(item.Key-'1'))
			}
			return nil
		})
		if err != nil || index < 0 || options[index].Key == 'B' {
			return -1, err
		}
		switch options[index].Key {
		case 'P':
			page--
		case 'N':
			page++
		default:
			return start + index, nil
		}
	}
}

func (e *operatorCharacterEditor) spells() error {
	catalog := e.view.Catalog.Spells
	for {
		items := make([]screen.Item, len(catalog))
		for i, spell := range catalog {
			detail := "No prepared uses"
			if slices.Contains(e.hero.AtWillSpells, spell) {
				detail = "At will"
			}
			if at := e.preparedSpell(spell); at >= 0 {
				use := e.hero.Prepared[at]
				detail = fmt.Sprintf("%d of %d prepared uses left", use.Remaining, use.Prepared)
			}
			if rules, ok := expedition.SpellInfo(expedition.Spell(spell)); ok {
				detail += fmt.Sprintf(" · %d AP · Range %d", rules.AP, rules.Range)
			}
			items[i] = choice(0, spellLabel(spell), detail)
		}
		index, err := e.selectList("Prepared spells", items, 0, nil, "Operators can prepare any supported spell.")
		if err != nil || index < 0 {
			return err
		}
		if err := e.editPreparedSpell(catalog[index]); err != nil {
			return err
		}
	}
}

func (e *operatorCharacterEditor) preparedSpell(spell founder.Spell) int {
	return slices.IndexFunc(e.hero.Prepared, func(use founder.PreparedUse) bool { return use.Spell == spell })
}

func (e *operatorCharacterEditor) editPreparedSpell(spell founder.Spell) error {
	index := e.preparedSpell(spell)
	use := founder.PreparedUse{Spell: spell}
	if index >= 0 {
		use = e.hero.Prepared[index]
	}
	values, saved, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
		Title: spellLabel(spell),
		Help:  []string{"Set prepared uses to zero to remove this preparation."},
		Fields: []operatorField{
			operatorCharacterIntField("Prepared uses", int64(use.Prepared)),
			operatorCharacterIntField("Remaining uses", int64(use.Remaining)),
		},
		Validate: func(values []string) string {
			prepared, preparedOK := operatorCharacterParseCount(values[0])
			remaining, remainingOK := operatorCharacterParseCount(values[1])
			if !preparedOK || prepared > 0 && (!remainingOK || remaining > prepared) {
				return "Remaining uses must be between zero and the prepared count."
			}
			return ""
		},
	})
	if err != nil || !saved {
		return err
	}
	use.Prepared, _ = operatorCharacterParseCount(values[0])
	use.Remaining, _ = operatorCharacterParseCount(values[1])
	switch {
	case use.Prepared == 0 && index >= 0:
		e.hero.Prepared = slices.Delete(e.hero.Prepared, index, index+1)
	case use.Prepared != 0 && index >= 0:
		e.hero.Prepared[index] = use
	case use.Prepared != 0:
		e.hero.Prepared = append(e.hero.Prepared, use)
	}
	return nil
}

func (e *operatorCharacterEditor) equipment() error {
	for {
		h := &e.hero
		shield := "No shield"
		if h.Gear.Shield {
			shield = "Shield equipped"
		}
		key, err := e.menu("Gear and inventory", []screen.Item{
			choice('K', "Starting kit", h.Gear.Name),
			choice('W', "Weapon", h.EquippedWeapon().Name),
			choice('A', "Armor", h.Gear.Armor.Name),
			choice('S', "Toggle shield", shield),
			choice('I', "Inventory", fmt.Sprintf("%d item types in pack", len(h.Gear.Pack))),
		})
		if err != nil || key == 'B' {
			return err
		}
		switch key {
		case 'K':
			err = e.kit()
		case 'W':
			err = e.weapon()
		case 'A':
			err = e.armor()
		case 'S':
			h.Gear.Shield = !h.Gear.Shield
		case 'I':
			err = e.inventory()
		}
		if err != nil {
			return err
		}
	}
}

func (e *operatorCharacterEditor) kit() error {
	kits := founder.Kits(e.hero.Class)
	options := make([]founderOption, len(kits))
	for i, kit := range kits {
		hero := e.hero
		kit.Pack = e.hero.Gear.Pack
		hero.Gear, hero.Readied = kit, nil
		options[i] = founderKitOption(kit, hero.Sheet())
	}
	selected := slices.IndexFunc(kits, func(kit founder.Kit) bool { return kit.ID == e.hero.Gear.ID })
	index, err := e.visuals.chooseFounderOption("Choose a kit", options, selected)
	if index >= 0 && index != selected {
		pack := e.hero.Gear.Pack
		e.hero.Gear, e.hero.Readied = kits[index], nil
		e.hero.Gear.Pack = pack
	}
	return err
}

func (e *operatorCharacterEditor) weapon() error {
	catalog := e.view.Catalog.Weapons
	items := make([]screen.Item, len(catalog))
	for i, weapon := range catalog {
		items[i] = choice(0, weapon.Name, fmt.Sprintf("1d%d damage · %d AP · Range %d", weapon.DamageSides, weapon.AP, weapon.Range))
	}
	selected := slices.IndexFunc(catalog, func(weapon founder.Weapon) bool {
		return weapon.ID == e.hero.EquippedWeapon().ID
	})
	index, err := e.selectList("Choose a weapon", items, selected, func(i int) image.Image {
		return operatorCharacterItemArt(catalog[i].ID)
	})
	if index >= 0 && index != selected {
		e.hero.Gear.Weapon, e.hero.Readied = catalog[index], nil
	}
	return err
}

func (e *operatorCharacterEditor) armor() error {
	catalog := e.view.Catalog.Armor
	items := make([]screen.Item, len(catalog))
	for i, armor := range catalog {
		items[i] = choice(0, armor.Name, fmt.Sprintf("Base defense %d", armor.Defense))
	}
	selected := slices.IndexFunc(catalog, func(armor founder.Armor) bool { return armor.ID == e.hero.Gear.Armor.ID })
	index, err := e.selectList("Choose armor", items, selected, func(i int) image.Image {
		return operatorCharacterItemArt(catalog[i].ID)
	})
	if index >= 0 {
		e.hero.Gear.Armor = catalog[index]
	}
	return err
}

func (e *operatorCharacterEditor) inventory() error {
	catalog := e.view.Catalog.Inventory
	for {
		items := make([]screen.Item, len(catalog))
		for i, item := range catalog {
			quantity := 0
			index := e.packItem(item.ID)
			if index >= 0 {
				quantity = e.hero.Gear.Pack[index].Quantity
			}
			items[i] = choice(0, item.Name, fmt.Sprintf("In pack: %d", quantity))
			if _, recovered := founder.RecoveredEquipment(item.ID); recovered {
				items[i].Disabled = true
				items[i].Detail += " · Managed in company equipment"
			}
		}
		index, err := e.selectList("Character inventory", items, 0, func(i int) image.Image {
			return operatorCharacterItemArt(catalog[i].ID)
		}, "Choose an item to change its quantity. Zero removes it from the pack.")
		if err != nil || index < 0 {
			return err
		}
		if err := e.inventoryQuantity(catalog[index]); err != nil {
			return err
		}
	}
}

func (e *operatorCharacterEditor) packItem(id string) int {
	return slices.IndexFunc(e.hero.Gear.Pack, func(item founder.Item) bool { return item.ID == id })
}

func (e *operatorCharacterEditor) inventoryQuantity(item founder.Item) error {
	index := e.packItem(item.ID)
	item.Quantity = 0
	if index >= 0 {
		item.Quantity = e.hero.Gear.Pack[index].Quantity
	}
	values, saved, err := e.characterNumbers(item.Name, operatorCharacterNumber{"Quantity", int64(item.Quantity), 0, world.MaxOperatorPlayerAmount})
	if err != nil || !saved {
		return err
	}
	item.Quantity = int(values[0])
	switch {
	case item.Quantity == 0 && index >= 0:
		e.hero.Gear.Pack = slices.Delete(e.hero.Gear.Pack, index, index+1)
	case item.Quantity != 0 && index >= 0:
		e.hero.Gear.Pack[index] = item
	case item.Quantity != 0:
		e.hero.Gear.Pack = append(e.hero.Gear.Pack, item)
	}
	return nil
}

func operatorCharacterItemArt(id string) image.Image {
	switch id {
	case "spark":
		id = "focus"
	case "thorn":
		id = "oak-focus"
	}
	img, _ := art.FoundingItemReference(id)
	return img
}

func operatorCharacterParseCount(text string) (int, bool) {
	count, err := strconv.Atoi(text)
	return count, err == nil && count >= 0 && count <= world.MaxOperatorPlayerAmount
}
