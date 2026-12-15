package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func manageRoutes(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("town")
	var notice string
	for {
		view, err := client.Trade(ctx, scope)
		if err != nil {
			return err
		}
		entries := routeEntries(ctx, terminal, client, scope, view)
		cmd, more, err := selectRouteEntry(terminal, tradeText(view), entries, notice)
		if err != nil || !more {
			return err
		}
		if notice, err = submitTrade(ctx, terminal, client, scope, cmd); err != nil {
			return err
		}
	}
}

// submitTrade sends a route order and says how it went. An empty order
// (the player backed out) sends nothing.
func submitTrade(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, cmd world.TradeCommand) (string, error) {
	if cmd.Directive == "" {
		return "", nil
	}
	out, err := client.OrderTrade(ctx, world.TradeOrder{Scope: scope, CommandID: rand.Text(), Order: cmd})
	doorsound.Result(err, "coins")
	var remote *world.RemoteError
	switch {
	case err == nil:
		if out.Engagement != "" {
			if err := playFieldBattle(ctx, terminal, client, scope, out.Engagement); err != nil {
				return "", err
			}
		}
		return tradeReceiptNotice(out.View, cmd), nil
	case errors.As(err, &remote) && (remote.Code == "trade_order_unavailable" || remote.Code == "town_order_unavailable" || remote.Code == "field_order_unavailable"):
		return remote.Message, nil
	default:
		return "", err
	}
}

// tradeReceiptNotice says what a recorded order set in motion, naming the
// wagon and where it is going when the order moved one.
func tradeReceiptNotice(view world.TradeView, cmd world.TradeCommand) string {
	for _, wagon := range view.Wagons {
		if wagon.ID == cmd.Wagon && cmd.Wagon != "" {
			return "Your route order was recorded. " + wagon.Label() + ": " + wagonRouteStatus(tradeText(view), view, wagon)
		}
	}
	return "Your route order was recorded."
}

// tradeText is the market pack the worker sent, or the shipped one from an
// older worker that sends none.
func tradeText(view world.TradeView) marketpack.Pack {
	if view.Text != nil {
		return *view.Text
	}
	return marketpack.MustBuiltin()
}

type routeEntry struct {
	label   string
	detail  string
	section string
	// notes add to the details panel; art illustrates the row.
	notes []string
	art   image.Image
	order func() (world.TradeCommand, error)
}

// routeEntries lists everything the Routes screen can act on, grouped by
// section in the order the screen shows them.
func routeEntries(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, view world.TradeView) []routeEntry {
	text := tradeText(view)
	section := text.Routes.Sections
	guard := func(wagon string) (world.TradeCommand, error) {
		company, err := client.Founder(ctx, scope)
		if err != nil {
			return world.TradeCommand{}, err
		}
		return confirmConvoyWatch(terminal, wagonName(view, wagon), wagon, company.Heroes)
	}
	var entries []routeEntry
	for _, w := range view.Wagons {
		entries = append(entries, routeEntry{label: w.Label(), detail: wagonRouteStatus(text, view, w), section: section["wagons"],
			order: func() (world.TradeCommand, error) { return orderWagon(terminal, view, w, guard) }})
	}
	if len(view.Wagons) == 0 {
		entries = append(entries, routeEntry{label: "No wagons", detail: text.Routes.Empty["wagons"], section: section["wagons"]})
	}
	for _, market := range view.Markets {
		entries = append(entries, marketRouteEntry(terminal, view, market))
	}
	if len(view.Markets) == 0 {
		entries = append(entries, routeEntry{label: "No markets known yet", detail: text.Routes.Empty["markets"], section: section["markets"]})
	}
	if road := view.RoadCrisis; road != nil {
		entries = append(entries, fordRouteEntry(terminal, view))
	}
	for _, site := range view.Outposts {
		detail := fmt.Sprintf("Outpost · %d of 7 supplied days", site.Days)
		if !site.MaturedAt.IsZero() {
			detail = "Town"
		}
		entries = append(entries, routeEntry{label: site.Name, detail: detail, section: section["sites"],
			order: func() (world.TradeCommand, error) { return orderOutpostSupplies(terminal, view, site) }})
	}
	for _, site := range view.Sites {
		entries = append(entries, routeEntry{label: siteLabel(site), detail: siteDetail(text, view, site), section: section["sites"],
			order: func() (world.TradeCommand, error) { return orderSettlement(terminal, view, site) }})
	}
	for _, offer := range view.Offers {
		if !openOffer(offer) {
			continue
		}
		detail := fmt.Sprintf("%d %s at %d gold · %s", offer.Cargo.Units, offer.Cargo.Good, offer.Price, strings.ReplaceAll(string(offer.State), "_", " "))
		if offer.Escrow > 0 {
			detail += fmt.Sprintf(" · %d in escrow", offer.Escrow)
		}
		if len(offer.Needs) > 0 {
			detail += " · needs " + strings.Join(offer.Needs, " and ")
		}
		label := fmt.Sprintf("Order for %d %s", offer.Cargo.Units, offer.Cargo.Good)
		entries = append(entries, routeEntry{label: label, detail: detail, section: section["trade"],
			order: func() (world.TradeCommand, error) {
				return orderOffer(terminal, scope.RulerID, view.Home, view.Wagons, offer)
			}})
	}
	for _, contact := range view.Contacts {
		entries = append(entries, routeEntry{label: contact.Town, detail: "Buy from " + contact.Ruler.Name, section: section["trade"],
			order: func() (world.TradeCommand, error) { return buyCargo(terminal, contact) }})
	}
	for _, w := range view.Sightings {
		entries = append(entries, routeEntry{label: "Passing wagon " + w.Label(), detail: "On the road beside you at " + routePlace(view, w.At),
			section: section["trade"], order: func() (world.TradeCommand, error) {
				items := []screen.Item{{Key: 'I', Label: "Intercept the caravan"},
					{Key: 'G', Label: "Stand watch for an allied wagon"}, {Key: 'B', Label: "Back"}}
				i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
					Title: w.Label(), Info: []string{"Interception seizes the wagon and its cargo."}, Items: items, Theme: screen.Amber,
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
		entries = append(entries, routeEntry{label: "Guarding " + wagonName(view, watch.Wagon),
			detail:  fmt.Sprintf("Your company waits at %s and withdraws at %d%% strength.", routePlace(view, watch.At), watch.RetreatAt),
			section: section["watches"], order: func() (world.TradeCommand, error) {
				items := []screen.Item{{Key: 'R', Label: "Release company from guard duty"}, {Key: 'B', Label: "Back"}}
				i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Convoy watch", Items: items, Theme: screen.Amber})
				if err != nil || i != 0 {
					return world.TradeCommand{}, err
				}
				return world.TradeCommand{Directive: "release_wagon", Wagon: watch.Wagon}, nil
			}})
	}
	return entries
}

// openOffer reports whether a trade order still needs the player: one
// funded and waiting, or a ruler-to-ruler cargo on the road. Purchases from
// the neutral markets show on their wagon instead, and settled orders drop
// off the screen.
func openOffer(offer world.TradeOffer) bool {
	switch offer.State {
	case caravan.Funded:
		return true
	case caravan.InTransit:
		return !world.IsNeutralMarket(offer.Buyer) && !world.IsNeutralMarket(offer.Seller)
	}
	return false
}

var siteCoordinates = regexp.MustCompile(`\s*\(-?\d+,-?\d+\)$`)

// siteLabel drops the map coordinates generated site names carry.
func siteLabel(site frontier.Offer) string { return siteCoordinates.ReplaceAllString(site.Name, "") }

func siteDetail(text marketpack.Pack, view world.TradeView, site frontier.Offer) string {
	resource := site.Resource
	if resource == "" {
		resource = "open"
	}
	return marketpack.Fill(text.Routes.Status["site"], "resource", resource,
		"distance", strconv.Itoa(frontier.Distance(view.Home, site.At)), "direction", frontier.Bearing(view.Home, site.At),
		"home", homeName(view))
}

func homeName(view world.TradeView) string {
	if view.Town != nil && view.Town.Name != "" {
		return view.Town.Name
	}
	return "your town"
}

// routePlace names a hex the way the player knows it.
func routePlace(view world.TradeView, at travel.Hex) string {
	if at == view.Home {
		return homeName(view)
	}
	for _, market := range view.Markets {
		if market.At == at {
			return market.Name
		}
	}
	for _, contact := range view.Contacts {
		if contact.At == at {
			return contact.Town
		}
	}
	if landmark := (frontier.Region{}).At(at).Landmark; landmark != "" {
		return landmark
	}
	return fmt.Sprintf("the hex at %d,%d", at.Q, at.R)
}

func wagonName(view world.TradeView, id string) string {
	for _, list := range [][]world.TradeWagon{view.Wagons, view.Sightings} {
		for _, wagon := range list {
			if wagon.ID == id {
				return wagon.Label()
			}
		}
	}
	return id
}

// routeMenu lays entries out under their section headings. Rows take keys
// 1-9 and then letters, leaving B for Back. The second result maps each
// menu row to its entry, or -1 for headings and Back.
func routeMenu(text marketpack.Pack, entries []routeEntry, notice string) (screen.Menu, []int) {
	var items []screen.Item
	var index []int
	keys := []byte("123456789ACDEFGHIJKLMNOPQRSTUVWXYZ")
	section := ""
	for i, entry := range entries {
		if entry.section != section {
			section = entry.section
			items, index = append(items, sectionHeading(section)), append(index, -1)
		}
		item := screen.Item{Label: entry.label, Detail: entry.detail, Disabled: entry.order == nil}
		if entry.order != nil && len(keys) > 0 {
			item.Key, keys = keys[0], keys[1:]
		}
		items, index = append(items, item), append(index, i)
	}
	items, index = append(items, screen.Item{Key: 'B', Label: "Back"}), append(index, -1)
	menu := screen.Menu{Title: text.Routes.Title, Subtitle: text.Routes.Intro, Items: items, Theme: screen.Amber, Default: -1}
	for i, item := range items {
		if !item.Disabled && item.Key != 'B' {
			menu.Default = i
			break
		}
	}
	if notice != "" {
		menu.Info = []string{notice}
	}
	return menu, index
}

func selectRouteEntry(terminal *door.Session, text marketpack.Pack, entries []routeEntry, notice string) (world.TradeCommand, bool, error) {
	menu, index := routeMenu(text, entries, notice)
	entryFor := func(item screen.Item) *routeEntry {
		for i, candidate := range menu.Items {
			if candidate == item && index[i] >= 0 {
				return &entries[index[i]]
			}
		}
		return nil
	}
	art := func(item screen.Item) image.Image {
		if entry := entryFor(item); entry != nil {
			return entry.art
		}
		return nil
	}
	extra := func(item screen.Item) []string {
		if entry := entryFor(item); entry != nil {
			return entry.notes
		}
		return nil
	}
	i, err := chooseAdventureSections(terminal, terminal.GetKey, menu, art, extra)
	if err != nil || i < 0 || index[i] < 0 {
		return world.TradeCommand{}, false, err
	}
	order, err := entries[index[i]].order()
	return order, true, err
}

// wagonRouteStatus says in a sentence where a wagon is and what it is
// doing, from the market pack's wording.
func wagonRouteStatus(text marketpack.Pack, view world.TradeView, wagon world.TradeWagon) string {
	key := string(wagon.Phase)
	if wagon.Battle != "" {
		key = "battle"
	}
	template := text.Routes.Status[key]
	if template == "" {
		template = strings.ReplaceAll(key, "_", " ") + " at {place}."
	}
	place := wagon.Place
	if place == "" {
		place = routePlace(view, wagon.At)
	}
	destination := wagon.Destination
	if destination == "" {
		destination = place
	}
	cargo := wagon.Cargo
	if cargo.Units == 0 {
		for _, offer := range view.Offers {
			if offer.ID == wagon.Sale && wagon.Sale != "" {
				cargo = offer.Cargo
			}
		}
	}
	load := "an empty bed"
	if cargo.Units > 0 {
		load = fmt.Sprintf("%d %s", cargo.Units, cargo.Good)
	}
	eta := "soon"
	if !wagon.ETA.IsZero() {
		eta = campaignMoment(wagon.ETA)
	}
	status := marketpack.Fill(template, "place", place, "destination", destination, "cargo", load, "eta", eta)
	if wagon.Battle != "" && wagon.PausedLeg > 0 {
		status += " " + wagon.PausedLeg.Round(time.Minute).String() + " left on this leg after the fight."
	}
	return status
}

// campaignMoment is a campaign time as a weekday and hour, such as "Fri 6 PM".
func campaignMoment(at time.Time) string { return at.UTC().Format("Mon 3 PM") }

// journeyWords is a wagon trip's length, such as "2 days" or "18 hours".
func journeyWords(d time.Duration) string {
	hours := int(d.Round(time.Hour) / time.Hour)
	switch {
	case hours <= 0:
		return "no time"
	case hours%24 == 0 && hours == 24:
		return "1 day"
	case hours%24 == 0:
		return fmt.Sprintf("%d days", hours/24)
	case hours < 24:
		return fmt.Sprintf("%d hours", hours)
	}
	return fmt.Sprintf("%.1f days", float64(hours)/24)
}

func orderWagon(terminal *door.Session, view world.TradeView, wagon world.TradeWagon, guard func(string) (world.TradeCommand, error)) (world.TradeCommand, error) {
	home := view.Home
	items := []screen.Item{
		{Key: 'M', Label: "Buy or sell at a market", Detail: "Choose a market and what to haul", Disabled: len(view.Markets) == 0 || !wagon.Ready(wagon.At)},
		{Key: 'S', Label: "Scout and return", Detail: "Plot hexes for the wagon to explore", Disabled: !wagon.Ready(wagon.At)},
		{Key: 'W', Label: "Wander along a route", Detail: "Plot hexes and leave the wagon there", Disabled: !wagon.Ready(wagon.At)},
		{Key: 'F', Label: "Seek a site with settlers", Disabled: !wagon.Ready(home)},
		{Key: 'D', Label: "Assign the company to guard from your current hex"},
		{Key: 'R', Label: "Return to " + homeName(view), Disabled: (wagon.At == home && wagon.Phase != caravan.Hauling && wagon.Phase != caravan.Fetching) || wagon.Voyage != nil},
		{Key: 'U', Label: "Unload at home", Disabled: wagon.At != home || (wagon.Cargo.Units == 0 && wagon.SeizedFreight == (town.Goods{})) || wagon.Sale != "" || wagon.Voyage != nil},
		{Key: 'B', Label: "Back"},
	}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: wagon.Label(), Info: []string{wagonRouteStatus(tradeText(view), view, wagon)}, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 {
		return world.TradeCommand{}, err
	}
	switch items[i].Key {
	case 'M':
		market, ok, err := chooseMarket(terminal, view)
		if err != nil || !ok {
			return world.TradeCommand{}, err
		}
		return orderNeutralMarket(terminal, market, view)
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
	place := wagon.Place
	if place == "" {
		place = "the hex"
	}
	help := []string{fmt.Sprintf("%s is at %s (%d,%d).", wagon.Label(), place, wagon.At.Q, wagon.At.R),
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
	return path, len(path) >= 2 && len(path) <= caravan.MaxPathHexes
}

func buyCargo(terminal *door.Session, contact world.TradeContact) (world.TradeCommand, error) {
	help := []string{"Enter good, count and price per unit. Example  timber 6 2",
		"Gold is held until delivery. A seized cargo releases its payment."}
	for {
		text, saved, err := editField(terminal, "Purchase from "+contact.Town, help, 35)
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
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: offer.ID,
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

func confirmConvoyWatch(terminal *door.Session, name, wagon string, heroes []founder.Hero) (world.TradeCommand, error) {
	const threshold = 25
	items := []screen.Item{{Key: 'G', Label: "Assign the company"}, {Key: 'B', Label: "Back"}}
	info := []string{
		"The company guards from this hex and can fight while you are offline.",
		"Adventurers can be wounded or killed while guarding the wagon.",
		fmt.Sprintf("Offline orders withdraw at %d%% remaining defense strength.", threshold),
	}
	for _, hero := range heroes {
		if hero.Condition() == founder.Conscious {
			info = append(info, fmt.Sprintf("%s  %d/%d HP", hero.Name, hero.HP, hero.MaxHP))
		}
	}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Guard " + name, Theme: screen.Amber,
		Info: info, Items: items, Default: 1})
	if err != nil || i != 0 {
		return world.TradeCommand{}, err
	}
	return world.TradeCommand{Directive: "guard_wagon", Wagon: wagon, RetreatAt: threshold}, nil
}
