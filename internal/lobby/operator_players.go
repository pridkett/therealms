package lobby

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"strconv"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func runOperatorPlayers(ctx context.Context, session *door.Session, client *world.Client, worldID, realmName string) error {
	query := world.OperatorPlayerQuery{WorldID: worldID, Limit: 8}
	var previous []string
	for ctx.Err() == nil {
		page, err := client.ListOperatorPlayers(ctx, query)
		if err != nil {
			return err
		}
		menu := screen.Menu{Title: "Edit players", Subtitle: realmName, Default: 0, Theme: screen.Amber}
		switch {
		case query.Search != "":
			menu.Info = []string{"Search results for " + query.Search}
			if len(page.Players) == 0 {
				menu.Info = append(menu.Info, "No rulers match this search.")
			}
		case len(page.Players) == 0:
			menu.Info = []string{"No rulers have been created in this realm."}
		default:
			menu.Info = []string{"Select a ruler to view their movement, gold, and characters."}
		}
		for i, player := range page.Players {
			item := screen.Item{Key: byte('1' + i), Label: player.Name, Detail: player.ID}
			if player.Occupied {
				item.Detail = "Online · " + item.Detail
			}
			menu.Items = append(menu.Items, item)
		}
		menu.Items = append(menu.Items, screen.Item{Key: 'S', Label: "Find a ruler"})
		if len(previous) > 0 {
			menu.Items = append(menu.Items, screen.Item{Key: 'P', Label: "Previous page"})
		}
		if page.Next != "" {
			menu.Items = append(menu.Items, screen.Item{Key: 'N', Label: "Next page"})
		}
		menu.Items = append(menu.Items, screen.Item{Key: 'B', Label: "Back to Administration"})
		index, err := chooseAdventure(session, session.GetKey, menu)
		if err != nil || index < 0 {
			return err
		}
		switch menu.Items[index].Key {
		case 'B':
			return nil
		case 'S':
			values, saved, err := editOperatorForm(session, operatorMenuBackdrop(menu, index), operatorForm{
				Title: "Find a ruler", Help: []string{"Search by ruler name or ID. An empty search shows every ruler."},
				Fields:      []operatorField{{Label: "Ruler name or ID", Value: query.Search, Limit: 64, CP437: true}},
				SubmitLabel: "Search",
			})
			if err != nil {
				return err
			}
			if saved {
				query.Search, query.After, previous = values[0], "", nil
			}
		case 'P':
			last := len(previous) - 1
			query.After, previous = previous[last], previous[:last]
		case 'N':
			previous = append(previous, query.After)
			query.After = page.Next
		default:
			if err := editOperatorPlayer(ctx, session, client, worldID, realmName, page.Players[index].ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func editOperatorPlayer(ctx context.Context, session *door.Session, client *world.Client, worldID, realmName, rulerID string) error {
	var feedback string
	for ctx.Err() == nil {
		player, err := client.OperatorPlayer(ctx, worldID, rulerID)
		if err != nil {
			return err
		}
		menu := screen.Menu{
			Title: "Edit player", Subtitle: player.Name + " · " + realmName, Theme: screen.Amber,
			Info: []string{
				"Board day " + player.BoardDay,
				fmt.Sprintf("Movement remaining %d units", player.RemainingMovement),
				fmt.Sprintf("Company gold %d", player.CompanyGold),
			},
			Items: []screen.Item{{Key: 'M', Label: "Edit movement and gold"}},
		}
		if player.Town != nil {
			menu.Info = append(menu.Info, fmt.Sprintf("%s treasury %d gold", player.Town.Name, player.Town.Gold))
		}
		if len(player.Heroes) > 0 {
			menu.Items = append(menu.Items, screen.Item{Key: 'H', Label: "Edit character", Detail: fmt.Sprintf("%d characters", len(player.Heroes))})
		}
		menu.Items = append(menu.Items, screen.Item{Key: 'B', Label: "Back to players"})
		if feedback != "" {
			menu.Info = append([]string{feedback}, menu.Info...)
		}
		index, err := chooseAdventure(session, session.GetKey, menu)
		if err != nil || index < 0 {
			return err
		}
		request := world.OperatorPlayerEdit{
			WorldID: worldID, RulerID: player.ID, BoardDay: player.BoardDay,
			MovementRevision: player.MovementRevision, CompanyRevision: player.CompanyRevision,
		}
		var changed bool
		switch menu.Items[index].Key {
		case 'B':
			return nil
		case 'M':
			changed, err = editOperatorBalances(session, operatorMenuBackdrop(menu, index), player, &request)
		case 'H':
			err = chooseOperatorCharacter(ctx, session, client, player, realmName)
		}
		if err != nil {
			return err
		}
		if changed {
			_, err := client.EditOperatorPlayer(ctx, request)
			feedback = "Player changes saved."
			if err != nil {
				feedback = err.Error()
			}
		}
	}
	return nil
}

func editOperatorBalances(session *door.Session, backdrop func(image.Point) image.Image,
	player world.OperatorPlayer, request *world.OperatorPlayerEdit,
) (bool, error) {
	limit := len(strconv.Itoa(world.MaxOperatorPlayerAmount))
	fields := []operatorField{
		{Label: "Movement remaining", Value: strconv.Itoa(player.RemainingMovement)},
		{Label: "Company gold", Value: strconv.Itoa(player.CompanyGold)},
	}
	if player.Town != nil {
		fields = append(fields, operatorField{Label: "Town treasury gold", Value: strconv.Itoa(player.Town.Gold)})
	}
	for i := range fields {
		fields[i].Limit = max(limit, len(fields[i].Value))
	}
	values, saved, err := editOperatorForm(session, backdrop, operatorForm{
		Title: "Edit movement and gold", Help: []string{player.Name + " · Board day " + player.BoardDay},
		Fields: fields,
		Validate: func(values []string) string {
			for i, value := range values {
				if value == fields[i].Value {
					continue
				}
				n, err := strconv.Atoi(value)
				if err != nil || n < 0 || n > world.MaxOperatorPlayerAmount {
					return fmt.Sprintf("Enter a whole number from 0 to %d in each field.", world.MaxOperatorPlayerAmount)
				}
			}
			return ""
		},
	})
	if err != nil || !saved {
		return false, err
	}
	request.RemainingMovement = operatorBalanceChange(values[0], player.RemainingMovement)
	request.CompanyGold = operatorBalanceChange(values[1], player.CompanyGold)
	if player.Town != nil {
		request.TownGold = operatorBalanceChange(values[2], player.Town.Gold)
		request.TownID, request.TownRevision = player.Town.ID, player.Town.Revision
	}
	return request.RemainingMovement != nil || request.CompanyGold != nil || request.TownGold != nil, nil
}

func operatorBalanceChange(text string, current int) *int {
	value, _ := strconv.Atoi(text)
	if value == current {
		return nil
	}
	return &value
}

func chooseOperatorCharacter(ctx context.Context, session *door.Session, client *world.Client,
	player world.OperatorPlayer, realmName string,
) error {
	focused := 0
	for ctx.Err() == nil {
		menu := screen.Menu{Title: "Edit character", Subtitle: player.Name + " · " + realmName, Default: focused, Theme: screen.Amber}
		if len(player.Heroes) == 0 {
			menu.Info = []string{"This ruler has no characters."}
		}
		for i, hero := range player.Heroes {
			detail := fmt.Sprintf("Level %d %s · %d/%d HP", hero.Level, titleWord(hero.Class), hero.HP, hero.MaxHP)
			if hero.Condition != "" && hero.Condition != founder.Conscious {
				detail += " · " + titleWord(string(hero.Condition))
			}
			if hero.Reserve {
				detail += " · Court reserve"
			}
			item := screen.Item{Label: hero.Name, Detail: detail}
			if i < 9 {
				item.Key = byte('1' + i)
			}
			menu.Items = append(menu.Items, item)
		}
		menu.Items = append(menu.Items, screen.Item{Key: 'B', Label: "Back to player"})
		portraits := map[byte]image.Image{}
		index, err := chooseAdventureArt(session, session.GetKey, menu, func(item screen.Item) image.Image {
			i := int(item.Key) - '1'
			if i < 0 || i >= len(player.Heroes) || player.Heroes[i].Visual == nil {
				return nil
			}
			if art, ok := portraits[item.Key]; ok {
				return art
			}
			images, err := renderIdentityImages(*player.Heroes[i].Visual)
			if err != nil {
				return nil
			}
			portrait := fitOperatorPortrait(images.portrait)
			portraits[item.Key] = portrait
			return portrait
		})
		if err != nil || index < 0 || index >= len(player.Heroes) {
			return err
		}
		focused = index
		if err := editOperatorCharacter(ctx, session, client, player, player.Heroes[index].ID, realmName); err != nil {
			return err
		}
		player, err = client.OperatorPlayer(ctx, player.WorldID, player.ID)
		if err != nil {
			return err
		}
		focused = min(focused, len(player.Heroes))
	}
	return nil
}

func fitOperatorPortrait(portrait image.Image) image.Image {
	// A transparent margin selects the menu's contained illustration layout.
	size := portrait.Bounds().Size().Add(image.Pt(2, 2))
	fitted := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(fitted, fitted.Bounds().Inset(1), portrait, portrait.Bounds().Min, draw.Src)
	return fitted
}

func operatorMenuBackdrop(menu screen.Menu, index int) func(image.Point) image.Image {
	visible := make([]int, len(menu.Items))
	for i := range visible {
		visible[i] = i
	}
	return func(size image.Point) image.Image {
		state := adventureMenu{Menu: menu, visible: visible, focused: index}
		return state.paint(size).Image
	}
}
