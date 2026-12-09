package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func manageRoutes(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	guard := func(wagon string) (world.TradeCommand, error) {
		company, err := client.Founder(ctx, scope)
		if err != nil {
			return world.TradeCommand{}, err
		}
		return confirmConvoyWatch(terminal, wagon, company.Heroes)
	}
	for {
		view, err := client.Trade(ctx, scope)
		if err != nil {
			return err
		}
		var entries []routeEntry
		for _, w := range view.Wagons {
			entries = append(entries, routeEntry{w.ID, wagonRouteStatus(w), func() (world.TradeCommand, error) {
				return orderWagon(terminal, view.Home, w, guard)
			}})
		}
		for _, offer := range view.Offers {
			detail := fmt.Sprintf("%d %s at %d gold · %s", offer.Cargo.Units, offer.Cargo.Good, offer.Price, offer.State)
			if offer.Escrow > 0 {
				detail += fmt.Sprintf(" · %d in escrow", offer.Escrow)
			}
			if len(offer.Needs) > 0 {
				detail += " · needs " + strings.Join(offer.Needs, " and ")
			}
			entries = append(entries, routeEntry{offer.ID, detail, func() (world.TradeCommand, error) {
				return orderOffer(terminal, scope.RulerID, view.Home, view.Wagons, offer)
			}})
		}
		for _, w := range view.Sightings {
			entries = append(entries, routeEntry{"Passing " + w.ID, "Visible on your current hex", func() (world.TradeCommand, error) {
				items := []screen.Item{{Key: 'I', Label: "Intercept the caravan"},
					{Key: 'G', Label: "Stand watch for an allied wagon"}, {Key: 'B', Label: "Back"}}
				i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
					Title: w.ID, Info: []string{"Interception seizes the wagon and its cargo."}, Items: items, Theme: screen.Amber,
				})
				if err != nil || i < 0 {
					return world.TradeCommand{}, err
				}
				switch items[i].Key {
				case 'I':
					return world.TradeCommand{Directive: "intercept", Wagon: w.ID}, nil
				case 'G':
					return guard(w.ID)
				}
				return world.TradeCommand{}, nil
			}})
		}
		for _, watch := range view.Watches {
			entries = append(entries, routeEntry{"Guard " + watch.Wagon, fmt.Sprintf("Company at %d,%d · withdraw at %d%% strength", watch.At.Q, watch.At.R, watch.RetreatAt), func() (world.TradeCommand, error) {
				items := []screen.Item{{Key: 'R', Label: "Release company from guard duty"}, {Key: 'B', Label: "Back"}}
				i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Convoy watch", Items: items, Theme: screen.Amber})
				if err != nil || i != 0 {
					return world.TradeCommand{}, err
				}
				return world.TradeCommand{Directive: "release_wagon", Wagon: watch.Wagon}, nil
			}})
		}
		for _, contact := range view.Contacts {
			entries = append(entries, routeEntry{terminalText(contact.Town), "Purchase from " + terminalText(contact.Ruler.Name), func() (world.TradeCommand, error) {
				return buyCargo(terminal, contact)
			}})
		}
		entries = append(entries, marketRouteEntries(terminal, view)...)
		for _, site := range view.Outposts {
			detail := fmt.Sprintf("Outpost · %d of 7 supplied days", site.Days)
			if !site.MaturedAt.IsZero() {
				detail = "Town"
			}
			entries = append(entries, routeEntry{terminalText(site.Name), detail, func() (world.TradeCommand, error) {
				return orderOutpostSupplies(terminal, view, site)
			}})
		}
		for _, site := range view.Sites {
			detail := fmt.Sprintf("Settlement site · %d,%d", site.At.Q, site.At.R)
			entries = append(entries, routeEntry{terminalText(site.Name), detail, func() (world.TradeCommand, error) {
				return orderSettlement(terminal, view, site)
			}})
		}
		cmd, more, err := selectRouteEntry(terminal, entries, notice)
		if err != nil || !more {
			return err
		}
		if cmd.Directive == "" {
			continue
		}
		out, err := client.OrderTrade(ctx, world.TradeOrder{Scope: scope, CommandID: rand.Text(), Order: cmd})
		var remote *world.RemoteError
		switch {
		case err == nil:
			notice = "Your route order was recorded."
			if out.Engagement != "" {
				if err := playFieldBattle(ctx, terminal, client, scope, out.Engagement); err != nil {
					return err
				}
			}
		case errors.As(err, &remote) && (remote.Code == "trade_order_unavailable" || remote.Code == "town_order_unavailable" || remote.Code == "field_order_unavailable"):
			notice = terminalText(remote.Message)
		default:
			return err
		}
	}
}

type routeEntry struct {
	label  string
	detail string
	order  func() (world.TradeCommand, error)
}

func selectRouteEntry(terminal *door.Session, entries []routeEntry, notice string) (world.TradeCommand, bool, error) {
	const pageSize = 8
	for start := 0; ; {
		end := min(start+pageSize, len(entries))
		visible := entries[start:end]
		items := make([]screen.Item, 0, len(visible)+3)
		for i, entry := range visible {
			items = append(items, screen.Item{Key: byte('1' + i), Label: entry.label, Detail: entry.detail})
		}
		if start > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Previous"})
		}
		if end < len(entries) {
			items = append(items, screen.Item{Key: 'N', Label: "Next"})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		var info []string
		if notice != "" {
			info = []string{notice}
		}
		i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: "Routes and caravans", Items: items, Info: info, Theme: screen.Amber,
		})
		if err != nil || i < 0 || items[i].Key == 'B' {
			return world.TradeCommand{}, false, err
		}
		switch items[i].Key {
		case 'P':
			start -= pageSize
		case 'N':
			start += pageSize
		default:
			order, err := visible[i].order()
			return order, true, err
		}
	}
}

func wagonRouteStatus(wagon world.TradeWagon) string {
	location := fmt.Sprintf("%d,%d", wagon.At.Q, wagon.At.R)
	if wagon.Battle != "" {
		status := "Delayed by a battle at " + location
		if wagon.PausedLeg > 0 {
			status += ", " + wagon.PausedLeg.Round(time.Second).String() + " on this leg after release"
		}
		return status
	}
	detail := strings.ReplaceAll(string(wagon.Phase), "_", " ") + " at " + location
	if !wagon.ETA.IsZero() {
		detail += ", arrives " + wagon.ETA.UTC().Format("Jan 2 15:04 UTC")
	}
	if wagon.Cargo.Units > 0 {
		detail += fmt.Sprintf(", %d %s", wagon.Cargo.Units, wagon.Cargo.Good)
	}
	return detail
}

func orderWagon(terminal *door.Session, home travel.Hex, wagon world.TradeWagon, guard func(string) (world.TradeCommand, error)) (world.TradeCommand, error) {
	items := []screen.Item{
		{Key: 'S', Label: "Scout and return", Disabled: !wagon.Ready(wagon.At)},
		{Key: 'W', Label: "Wander along a route", Disabled: !wagon.Ready(wagon.At)},
		{Key: 'F', Label: "Seek a site with settlers", Disabled: !wagon.Ready(home)},
		{Key: 'D', Label: "Assign the company to guard from your current hex"},
		{Key: 'R', Label: "Return to the shipping town", Disabled: (wagon.At == home && wagon.Phase != caravan.Hauling) || wagon.Voyage != nil},
		{Key: 'U', Label: "Unload at home", Disabled: wagon.At != home || (wagon.Cargo.Units == 0 && wagon.SeizedFreight == (town.Goods{})) || wagon.Sale != "" || wagon.Voyage != nil},
		{Key: 'B', Label: "Back"},
	}
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: wagon.ID, Info: []string{wagonRouteStatus(wagon)}, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 {
		return world.TradeCommand{}, err
	}
	switch items[i].Key {
	case 'D':
		return guard(wagon.ID)
	case 'R':
		return world.TradeCommand{Directive: "return", Wagon: wagon.ID}, nil
	case 'U':
		return world.TradeCommand{Directive: "unload", Wagon: wagon.ID}, nil
	case 'S', 'W', 'F':
		order, err := surveyWagon(terminal, wagon, items[i].Key == 'S')
		if order.Directive != "" && items[i].Key == 'F' {
			order.Directive = "seek_outpost"
		}
		return order, err
	default:
		return world.TradeCommand{}, nil
	}
}

func surveyWagon(terminal *door.Session, wagon world.TradeWagon, returns bool) (world.TradeCommand, error) {
	help := []string{fmt.Sprintf("The wagon is at %d,%d.", wagon.At.Q, wagon.At.R),
		"List neighboring hexes in crossing order, such as 1,0 2,0."}
	for {
		text, saved, err := editField(terminal, "Plot the wagon route", help, 100)
		if err != nil || !saved {
			return world.TradeCommand{}, err
		}
		if path, ok := parseWagonPath(wagon.At, text); ok {
			directive := "wander"
			if returns {
				directive = "scout"
			}
			return world.TradeCommand{Directive: directive, Wagon: wagon.ID, Path: path, AutoReturn: returns}, nil
		}
		help = append(help[:2], "Use q,r coordinates separated by spaces.")
	}
}

func parseWagonPath(from travel.Hex, text string) ([]travel.Hex, bool) {
	path := []travel.Hex{from}
	for _, node := range strings.Fields(text) {
		left, right, pair := strings.Cut(node, ",")
		q, qerr := strconv.Atoi(left)
		r, rerr := strconv.Atoi(right)
		if !pair || qerr != nil || rerr != nil {
			return nil, false
		}
		path = append(path, travel.Hex{Q: q, R: r})
	}
	return path, len(path) >= 2 && len(path) <= 33
}

func buyCargo(terminal *door.Session, contact world.TradeContact) (world.TradeCommand, error) {
	help := []string{"Enter good, count and price per unit. Example  timber 6 2",
		"Gold is held until delivery. A seized cargo releases its payment."}
	for {
		text, saved, err := editField(terminal, "Purchase from "+terminalText(contact.Town), help, 35)
		if err != nil || !saved {
			return world.TradeCommand{}, err
		}
		fields := strings.Fields(text)
		if len(fields) == 3 {
			goods, ge := strconv.Atoi(fields[1])
			gold, pe := strconv.Atoi(fields[2])
			cargo := caravan.Cargo{Good: strings.ToLower(fields[0]), Units: goods}
			if ge == nil && pe == nil && cargo.Valid() && gold > 0 && gold <= 10_000 {
				return world.TradeCommand{Directive: "purchase", Target: contact.Ruler.ID, Cargo: cargo, Price: gold}, nil
			}
		}
		help = append(help[:2], "Use grain, timber or stone, with 1–12 units and a positive gold price.")
	}
}

func orderOffer(terminal *door.Session, ruler string, home travel.Hex, wagons []world.TradeWagon, offer world.TradeOffer) (world.TradeCommand, error) {
	var ready []world.TradeWagon
	for _, wagon := range wagons {
		if wagon.Ready(home) {
			ready = append(ready, wagon)
		}
	}
	shipping := ruler == offer.Seller && offer.State == caravan.Funded
	cancelling := ruler == offer.Buyer && offer.State == caravan.Funded
	items := []screen.Item{
		{Key: 'S', Label: "Ship and return", Disabled: !shipping || len(offer.Needs) > 0},
		{Key: 'D', Label: "Ship and stay at the destination", Disabled: !shipping || len(offer.Needs) > 0},
		{Key: 'C', Label: "Cancel unshipped purchase", Disabled: !cancelling},
		{Key: 'B', Label: "Back"},
	}
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: offer.ID,
		Info: offer.Needs, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 {
		return world.TradeCommand{}, err
	}
	switch items[i].Key {
	case 'S', 'D':
		if len(ready) > 0 {
			return world.TradeCommand{Directive: "ship", Sale: offer.ID, Wagon: ready[0].ID, AutoReturn: items[i].Key == 'S'}, nil
		}
	case 'C':
		return world.TradeCommand{Directive: "cancel_purchase", Sale: offer.ID}, nil
	}
	return world.TradeCommand{}, nil
}

func confirmConvoyWatch(terminal *door.Session, wagon string, heroes []founder.Hero) (world.TradeCommand, error) {
	const threshold = 25
	items := []screen.Item{{Key: 'G', Label: "Assign the company"}, {Key: 'B', Label: "Back"}}
	info := []string{
		"The company guards from this hex and can fight while you are offline.",
		"Adventurers can be wounded or killed while guarding the wagon.",
		fmt.Sprintf("Offline orders withdraw at %d%% remaining defense strength.", threshold),
	}
	for _, hero := range heroes {
		if hero.Condition() == founder.Conscious {
			info = append(info, terminalText(fmt.Sprintf("%s  %d/%d HP", hero.Name, hero.HP, hero.MaxHP)))
		}
	}
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{Title: "Guard " + wagon, Theme: screen.Amber,
		Info: info, Items: items, Default: 1})
	if err != nil || i != 0 {
		return world.TradeCommand{}, err
	}
	return world.TradeCommand{Directive: "guard_wagon", Wagon: wagon, RetreatAt: threshold}, nil
}
