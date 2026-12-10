package lobby

import (
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

const (
	worldNameLabel = "World name"
	playerCapLabel = "Maximum BBS accounts"
)

func createWorld(ctx context.Context, session *door.Session, base *world.Client, rootID string,
	backdrop func(image.Point) image.Image,
) (world.RealmProfile, operatorFeedback, error) {
	defaults := world.DefaultMovementRules()
	form := operatorForm{
		Title:       "Create world",
		SubmitLabel: "Create",
		Help:        []string{"The player cap counts BBS accounts with rulers in this world."},
		Fields: []operatorField{
			{Label: worldNameLabel, Limit: 48},
			{Label: playerCapLabel, Value: "Unlimited", Limit: 19},
			{Label: "Daily steps at maximum cost", Value: strconv.Itoa(defaults.DailyHexes), Limit: 4},
			{Label: "Maximum cost per overland step", Value: strconv.Itoa(defaults.UnitsPerHex), Limit: 4},
		},
		Validate: func(values []string) string {
			if message := validateWorldSettings(values); message != "" {
				return message
			}
			if _, ok := readMovementPolicy(values[2:]); !ok {
				return "Enter a whole number from 1 to 1000 in each movement field."
			}
			return ""
		},
	}
	values, saved, err := editOperatorForm(session, backdrop, form)
	if err != nil || !saved {
		return world.RealmProfile{}, operatorFeedback{}, err
	}
	limit, _ := readOperatorRulerLimit(values[1])
	movement, _ := readMovementPolicy(values[2:])
	profile, err := base.CreateRealm(ctx, world.CreateRealm{
		ParentID: rootID, RequestID: strings.ToLower(rand.Text()), Name: values[0],
		PlayerLimit: limit, Movement: &movement,
	})
	if err != nil {
		return world.RealmProfile{}, operatorFeedback{text: err.Error(), failed: true}, nil
	}
	return profile, operatorFeedback{text: "World created. You are now administering " + profile.Name + "."}, nil
}

func validateWorldSettings(values []string) string {
	if !world.ValidRealmName(values[0]) {
		return "Enter a world name of 1 to 48 printable characters."
	}
	if _, ok := readOperatorRulerLimit(values[1]); !ok {
		return "Enter zero, a positive whole number, or Unlimited."
	}
	return ""
}

func configureWorld(ctx context.Context, session *door.Session, client *world.Client, id, name string,
	backdrop func(image.Point) image.Image,
) (string, operatorFeedback, error) {
	config, err := client.RealmConfiguration(ctx, id)
	if err != nil {
		return name, operatorFeedback{text: err.Error(), failed: true}, nil
	}
	activeArt := "Westgate Ford"
	for _, pack := range config.ArtPacks {
		if pack.Revision == config.ArtRevision {
			activeArt = artPackLabel(pack)
			break
		}
	}
	menu := screen.Menu{Title: "Configure world", Subtitle: name, Theme: screen.Amber, Items: []screen.Item{
		{Key: 'G', Label: "Name and player cap", Detail: fmt.Sprintf("%d BBS accounts with rulers · cap %s",
			config.PlayerCount, operatorRulerLimit(config.PlayerLimit))},
		{Key: 'I', Label: "In-game art pack", Detail: activeArt},
		{Key: 'D', Label: "World cover", Detail: worldCoverLabel(config.Cover)},
		{Key: 'B', Label: "Back to administration"},
	}}
	selection, err := chooseAdventureArt(session, session.GetKey, menu, func(screen.Item) image.Image {
		return worldCover(config.Cover)
	})
	if err != nil || selection < 0 {
		return name, operatorFeedback{}, err
	}

	edit := world.UpdateRealm{ID: id}
	switch menu.Items[selection].Key {
	case 'G':
		form := operatorForm{
			Title: "Name and player cap",
			Help: []string{
				"Unlimited removes the cap. Zero blocks new accounts from creating rulers.",
				"Accounts already in this world keep their rulers.",
			},
			Fields: []operatorField{
				{Label: worldNameLabel, Value: name, Limit: 48},
				{Label: playerCapLabel, Value: operatorRulerLimit(config.PlayerLimit), Limit: 19},
			},
			Validate: validateWorldSettings,
		}
		values, saved, err := editOperatorForm(session, backdrop, form)
		if err != nil || !saved {
			return name, operatorFeedback{}, err
		}
		limit, _ := readOperatorRulerLimit(values[1])
		edit.Settings = &world.RealmSettings{Name: values[0], PlayerLimit: limit}
	case 'I':
		pack, err := chooseWorldArtPack(session, config)
		if err != nil || pack == "" {
			return name, operatorFeedback{}, err
		}
		edit.ArtRevision = pack
	case 'D':
		cover, err := chooseWorldCover(session, config.Cover)
		if err != nil || cover == "" {
			return name, operatorFeedback{}, err
		}
		edit.Cover = cover
	default:
		return name, operatorFeedback{}, nil
	}
	if err := client.UpdateRealm(ctx, edit); err != nil {
		return name, operatorFeedback{text: err.Error(), failed: true}, nil
	}
	if edit.Settings != nil {
		name = edit.Settings.Name
	}
	return name, operatorFeedback{text: "World configuration saved."}, nil
}

func artPackLabel(art world.ArtSkinInfo) string {
	if art.Revision == world.BuiltinArtRevision {
		return "Westgate Ford"
	}
	return art.Namespace + " " + art.Version
}

func chooseWorldArtPack(session *door.Session, config world.RealmConfiguration) (string, error) {
	menu := screen.Menu{Title: "In-game art pack", Subtitle: config.Name, Theme: screen.Amber, Info: []string{
		"New encounters use the selected pack. Existing encounters keep their saved artwork.",
	}}
	for i, pack := range config.ArtPacks {
		item := screen.Item{Label: artPackLabel(pack)}
		if i < 9 {
			item.Key = byte('1' + i)
		}
		if pack.Revision == config.ArtRevision {
			item.Detail = "Active pack"
			menu.Default = i
		}
		menu.Items = append(menu.Items, item)
	}
	menu.Items = append(menu.Items, screen.Item{Key: 'B', Label: "Cancel"})
	selected, err := chooseAdventure(session, session.GetKey, menu)
	if err != nil || selected < 0 || selected >= len(config.ArtPacks) {
		return "", err
	}
	return config.ArtPacks[selected].Revision, nil
}

func chooseWorldCover(session *door.Session, current string) (string, error) {
	options := []string{world.DefaultWorldCover, world.RiverWorldCover, world.UplandWorldCover}
	menu := screen.Menu{Title: "World cover", Theme: screen.Amber, Info: []string{
		"This artwork appears when callers choose a realm.",
	}}
	for i, id := range options {
		item := screen.Item{Key: byte('1' + i), Label: worldCoverLabel(id)}
		if id == current {
			item.Detail = "Current cover"
			menu.Default = i
		}
		menu.Items = append(menu.Items, item)
	}
	menu.Items = append(menu.Items, screen.Item{Key: 'B', Label: "Cancel"})
	selected, err := chooseAdventureArt(session, session.GetKey, menu, func(item screen.Item) image.Image {
		if item.Key >= '1' && item.Key <= '3' {
			return worldCover(options[item.Key-'1'])
		}
		return nil
	})
	if err != nil || selected < 0 || selected >= len(options) {
		return "", err
	}
	return options[selected], nil
}
