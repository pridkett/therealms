package lobby

import (
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func orderSettlement(terminal *door.Session, view world.TradeView, site frontier.Offer) (world.TradeCommand, error) {
	var wagon string
	for _, candidate := range view.Wagons {
		if candidate.Ready(view.Home) {
			wagon = candidate.ID
			break
		}
	}
	options := []screen.Item{{Key: 'F', Label: "Send settlers", Disabled: wagon == ""},
		{Key: 'B', Label: "Back"}}
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: terminalText(site.Name),
		Info: []string{"Fit out Settler stores at the town before dispatch."}, Items: options, Theme: screen.Amber})
	if err != nil || i != 0 {
		return world.TradeCommand{}, err
	}
	alternate, err := chooseAlternateSite(terminal, view.Sites, site.At)
	if err != nil {
		return world.TradeCommand{}, err
	}
	return world.TradeCommand{Directive: "settle", Primary: &site.At, Alternate: alternate, Wagon: wagon}, nil
}

func chooseAlternateSite(terminal *door.Session, sites []frontier.Offer, primary travel.Hex) (*travel.Hex, error) {
	const pageSize = 8
	options := make([]routeEntry, 0, len(sites))
	// Direct selection needs at most one screen. Other positions remain
	// selectable through the same coordinate prompt used by plotted routes.
	for _, site := range sites {
		if site.At == primary {
			continue
		}
		options = append(options, routeEntry{label: terminalText(site.Name), detail: fmt.Sprintf("%d,%d", site.At.Q, site.At.R)})
		if len(options) == pageSize {
			break
		}
	}
	if len(options) == 0 {
		return nil, nil
	}
	items := make([]screen.Item, 0, len(options)+2)
	for i, option := range options {
		items = append(items, screen.Item{Key: byte('1' + i), Label: option.label, Detail: option.detail})
	}
	items = append(items, screen.Item{Key: 'R', Label: "Return home if occupied"}, screen.Item{Key: 'X', Label: "Enter another eligible hex"})
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "If the first site is taken",
		Items: items, Theme: screen.Amber, Default: len(options)})
	if err != nil || i < 0 || items[i].Key == 'R' {
		return nil, err
	}
	coordinates := items[i].Detail
	if items[i].Key == 'X' {
		text, saved, err := editField(terminal, "Alternate settlement hex", []string{"Enter the q,r coordinates of a site you have discovered."}, 20)
		if err != nil || !saved {
			return nil, err
		}
		coordinates = text
	}
	path, ok := parseWagonPath(primary, coordinates)
	if !ok || len(path) != 2 || path[1] == primary {
		return nil, nil
	}
	return &path[1], nil
}

func orderOutpostSupplies(terminal *door.Session, view world.TradeView, site outpost.State) (world.TradeCommand, error) {
	var wagon string
	for _, candidate := range view.Wagons {
		if candidate.Ready(view.Home) {
			wagon = candidate.ID
			break
		}
	}
	options := []screen.Item{
		{Key: '1', Label: "Send one bundle", Disabled: wagon == ""},
		{Key: '2', Label: "Send two bundles", Disabled: wagon == ""},
		{Key: 'S', Label: "Keep two-bundle shipments running"},
		{Key: 'C', Label: "Stop standing shipments", Disabled: site.Standing == nil},
		{Key: 'B', Label: "Back"},
	}
	info := []string{fmt.Sprintf("%d households · %d of %d supported days", site.Households, site.Days, outpost.RequiredDays),
		civicGoods(site.Stores), "One bundle costs 4 grain and 2 timber."}
	if site.Waiting != "" {
		info = append(info, site.Waiting)
	}
	if !site.MaturedAt.IsZero() {
		info = append(info, "Town since "+site.MaturedAt.Format("Jan 2 15:04 UTC"))
	}
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: terminalText(site.Name), Info: info, Items: options, Theme: screen.Amber,
	})
	if err != nil || i < 0 || options[i].Key == 'B' {
		return world.TradeCommand{}, err
	}
	command := world.TradeCommand{Site: site.ID, Bundles: 2}
	switch options[i].Key {
	case 'S':
		command.Directive = "stand_supply"
	case 'C':
		command.Directive = "stop_supply"
	case '1', '2':
		command.Directive, command.Wagon = "supply_outpost", wagon
		command.Bundles = int(options[i].Key - '0')
	}
	return command, nil
}
