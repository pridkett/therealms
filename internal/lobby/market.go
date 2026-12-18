package lobby

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// marketText is the factor who keeps a market, from the market pack.
func marketText(text marketpack.Pack, market world.NeutralMarket) marketpack.Market {
	if number, hub := world.MarchMarketNumber(market.ID); hub {
		return text.Hub(number, marketSpecialty(market))
	}
	return text.Markets[market.ID]
}

// marketSpecialty is the good a market sells cheapest and will not buy
// back, which is how a hub shows its trade.
func marketSpecialty(market world.NeutralMarket) string {
	for _, price := range market.Prices {
		if price.Ask > 0 && price.Bid == 0 && len(market.Prices) > 1 {
			return price.Good
		}
	}
	return ""
}

// marketArt is existing painted art for a market: its hex from the
// regional map.
func marketArt(swatch int) image.Image {
	atlas, err := loadRegionalAtlas()
	if err != nil || swatch < 0 || swatch >= len(atlas.terrain) {
		return nil
	}
	return atlas.terrain[swatch]
}

// marketSwatch picks the painted hex a factor's pack entry names as their
// picture, until factor portraits are painted.
func marketSwatch(text marketpack.Pack, market world.NeutralMarket) int {
	if marketText(text, market).Portrait == "abbey" || market.ID == world.LanternAbbey {
		return overlandAbbeySwatch
	}
	return overlandMarketSwatch
}

func stockWords(stock town.Goods) string {
	return fmt.Sprintf("%d grain · %d timber · %d stone", stock.Grain, stock.Timber, stock.Stone)
}

func marketRouteEntry(terminal *door.Session, view world.TradeView, market world.NeutralMarket) routeEntry {
	text := tradeText(view)
	factor := marketText(text, market)
	detail := stockWords(market.Stock)
	if factor.Factor != "" {
		detail = factor.Factor + " · " + detail
	}
	if market.Journey() > 0 {
		detail += " · " + journeyWords(market.Journey()) + " away"
	}
	var notes []string
	if factor.Role != "" {
		notes = append(notes, factor.Factor+", "+strings.ToLower(factor.Role[:1])+factor.Role[1:]+".")
	}
	notes = append(notes, factor.Greeting, marketPriceWords(market))
	return routeEntry{label: market.Name, detail: detail, section: text.Routes.Sections["markets"], notes: notes,
		art: marketArt(marketSwatch(text, market)),
		order: func() (world.TradeCommand, error) {
			return orderNeutralMarket(terminal, market, view)
		}}
}

// marketPriceWords is a market's price board in one line.
func marketPriceWords(market world.NeutralMarket) string {
	var parts []string
	for _, price := range market.Prices {
		part := titleWord(price.Good)
		if price.Ask > 0 {
			part += fmt.Sprintf(" sells %d", price.Ask)
		}
		if price.Bid > 0 {
			part += fmt.Sprintf(", buys %d", price.Bid)
		}
		parts = append(parts, part)
	}
	return "Gold per unit: " + strings.Join(parts, " · ")
}

func fordRouteEntry(terminal *door.Session, view world.TradeView) routeEntry {
	text := tradeText(view)
	ford := text.Ford
	return routeEntry{label: ford.Title, detail: fordStage(ford, view.RoadCrisis), section: text.Routes.Sections["troubles"],
		notes: []string{"Reported by " + ford.Reporter + ".", ford.Report},
		art:   marketArt(overlandMillSwatch),
		order: func() (world.TradeCommand, error) { return orderGrainRoad(terminal, view) }}
}

func fordStage(ford marketpack.Ford, road *world.RoadCrisis) string {
	switch {
	case road == nil:
		return ford.Stages["quiet"]
	case road.Resolved:
		return ford.Stages["repaired"]
	case road.Losses >= 2:
		return ford.Stages["disrupted"]
	case road.Losses == 1:
		return ford.Stages["one_loss"]
	}
	return ford.Stages["quiet"]
}

// chooseMarket picks one of the known markets.
func chooseMarket(terminal *door.Session, view world.TradeView) (world.NeutralMarket, bool, error) {
	if len(view.Markets) == 1 {
		return view.Markets[0], true, nil
	}
	var items []screen.Item
	for i, market := range view.Markets {
		items = append(items, screen.Item{Key: byte('1' + i), Label: market.Name, Detail: stockWords(market.Stock)})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Choose a market", Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || i >= len(view.Markets) {
		return world.NeutralMarket{}, false, err
	}
	return view.Markets[i], true, nil
}

// marketDeal is one thing a ruler can do at a market's stalls.
type marketDeal struct {
	order world.TradeCommand
	price world.MarketPrice
	wagon world.TradeWagon
}

// marketMenu is the market's stall board: the factor's welcome, then a row
// to buy or sell each good, each saying what the good does for the town.
func marketMenu(view world.TradeView, market world.NeutralMarket) (screen.Menu, []marketDeal, func(screen.Item) []string) {
	text := tradeText(view)
	factor := marketText(text, market)
	buyer, buyerOK := marketWagon(view, market, true)
	seller, sellerOK := marketWagon(view, market, false)
	var items []screen.Item
	var deals []marketDeal
	notes := map[string][]string{}
	if factor.Factor != "" {
		talk := screen.Item{Key: 'T', Label: "Talk to " + factor.Factor, Detail: factor.Role}
		items, deals = append(items, talk), append(deals, marketDeal{})
		notes[talk.Label] = []string{factor.Greeting, factor.About, marketPriceWords(market)}
	}
	items = append(items, sectionHeading("Buy and haul home"))
	deals = append(deals, marketDeal{})
	for _, price := range market.Prices {
		if price.Ask <= 0 {
			continue
		}
		stock := goodStock(market.Stock, price.Good)
		have := 0
		if view.Town != nil {
			have = goodStock(view.Town.Stores, price.Good)
		}
		item := screen.Item{Key: byte('0' + keyed(deals)), Label: fmt.Sprintf("Buy %s · %d gold", price.Good, price.Ask),
			Detail: fmt.Sprintf("%d in the yard · you hold %d", stock, have), Disabled: !buyerOK || stock == 0}
		items = append(items, item)
		deals = append(deals, marketDeal{order: world.TradeCommand{Directive: "market_buy", Site: market.ID, Wagon: buyer.ID}, price: price, wagon: buyer})
		notes[item.Label] = []string{goodNeed(text, view.Town, price.Good, false), text.Goods[price.Good].Use}
	}
	if market.ID != world.LanternAbbey {
		items = append(items, sectionHeading("Sell from your stores"))
		deals = append(deals, marketDeal{})
		for _, price := range market.Prices {
			if price.Bid <= 0 {
				continue
			}
			have := 0
			if view.Town != nil {
				have = goodStock(view.Town.Stores, price.Good)
			}
			item := screen.Item{Key: byte('0' + keyed(deals)), Label: fmt.Sprintf("Sell %s · %d gold", price.Good, price.Bid),
				Detail: fmt.Sprintf("You hold %d · %s pays on delivery", have, factor.Factor), Disabled: !sellerOK || have == 0}
			items = append(items, item)
			deals = append(deals, marketDeal{order: world.TradeCommand{Directive: "market_sell", Site: market.ID, Wagon: seller.ID}, price: price, wagon: seller})
			notes[item.Label] = []string{text.Goods[price.Good].Use}
		}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	deals = append(deals, marketDeal{})
	var info []string
	switch {
	case !buyerOK:
		info = append(info, "Every wagon is busy. A wagon must be empty and parked at home or here to trade.")
	case buyer.At == market.At:
		info = append(info, fmt.Sprintf("%s is here and can load at once.", buyer.Label()))
	case market.Journey() > 0:
		info = append(info, fmt.Sprintf("%s waits at %s, %s away. One order sends it, buys on arrival and brings the goods home.",
			buyer.Label(), homeName(view), journeyWords(market.Journey())))
	}
	if road := view.RoadCrisis; road != nil && !road.Resolved && market.ID != world.LanternAbbey {
		info = append(info, text.Ford.Title+": "+fordStage(text.Ford, road))
	}
	subtitle := factor.Factor
	if factor.Role != "" {
		subtitle += ", " + factor.Role
	}
	menu := screen.Menu{Title: market.Name, Subtitle: subtitle, Info: info, Items: items, Theme: screen.Amber, Default: -1}
	for i, item := range items {
		if !item.Disabled && item.Key != 'B' {
			menu.Default = i
			break
		}
	}
	return menu, deals, func(item screen.Item) []string { return notes[item.Label] }
}

// keyed is the number the next stall row takes: one more than the rows
// with orders so far.
func keyed(deals []marketDeal) int {
	n := 1
	for _, deal := range deals {
		if deal.order.Directive != "" {
			n++
		}
	}
	return n
}

// marketWagon finds an empty wagon to buy (at the market or at home) or
// to sell (at home).
func marketWagon(view world.TradeView, market world.NeutralMarket, buying bool) (world.TradeWagon, bool) {
	if buying {
		for _, wagon := range view.Wagons {
			if wagon.Ready(market.At) {
				return wagon, true
			}
		}
		if market.Journey() == 0 {
			return world.TradeWagon{}, false
		}
	}
	for _, wagon := range view.Wagons {
		if wagon.Ready(view.Home) {
			return wagon, true
		}
	}
	return world.TradeWagon{}, false
}

func goodStock(goods town.Goods, good string) int {
	switch good {
	case "grain":
		return goods.Grain
	case "timber":
		return goods.Timber
	case "stone":
		return goods.Stone
	}
	return 0
}

// goodNeed says what the town wants a good for, from its real stores and
// the buildings it could fund next: "Temple infirmary needs 6 stone; your
// stores hold 2." Brief gives only the first need, for a list row.
func goodNeed(text marketpack.Pack, summary *world.TradeTown, good string, brief bool) string {
	words := text.Goods[good]
	if summary == nil {
		return words.Use
	}
	have := goodStock(summary.Stores, good)
	var lines []string
	for _, project := range town.Catalog() {
		need := goodStock(project.Cost, good)
		if need <= have || !containsString(summary.Plans, project.ID) {
			continue
		}
		lines = append(lines, marketpack.Fill(words.Need, "project", project.Name, "need", strconv.Itoa(need),
			"have", strconv.Itoa(have), "good", good))
	}
	if len(lines) == 0 {
		return marketpack.Fill(words.Spare, "have", strconv.Itoa(have), "good", good)
	}
	if brief {
		return lines[0]
	}
	return strings.Join(lines[:min(2, len(lines))], " ")
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func orderNeutralMarket(terminal *door.Session, market world.NeutralMarket, view world.TradeView) (world.TradeCommand, error) {
	return orderNeutralMarketNotice(terminal, market, view, "")
}

func orderNeutralMarketNotice(terminal *door.Session, market world.NeutralMarket, view world.TradeView, notice string) (world.TradeCommand, error) {
	menu, deals, extra := marketMenu(view, market)
	if notice != "" {
		menu.Info = append([]string{notice}, menu.Info...)
	}
	art := marketArt(marketSwatch(tradeText(view), market))
	for {
		n, err := chooseAdventureSections(terminal, terminal.GetKey, menu, func(screen.Item) image.Image { return art }, extra)
		if err != nil || n < 0 {
			return world.TradeCommand{}, err
		}
		if menu.Items[n].Key == 'T' {
			factor := marketText(tradeText(view), market)
			if _, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: factor.Factor, Subtitle: factor.Role,
				Info: []string{factor.Greeting, factor.About, marketPriceWords(market)}, Theme: screen.Amber, Dialog: true,
				Items: []screen.Item{{Key: 'B', Label: "Back to the stalls"}}}); err != nil {
				return world.TradeCommand{}, err
			}
			menu.Default = n
			continue
		}
		if deals[n].order.Directive == "" {
			return world.TradeCommand{}, nil
		}
		return chooseMarketCargo(terminal, market, view, deals[n])
	}
}

func chooseMarketCargo(terminal *door.Session, market world.NeutralMarket, view world.TradeView, deal marketDeal) (world.TradeCommand, error) {
	order, offer, wagon := deal.order, deal.price, deal.wagon
	selling := order.Directive == "market_sell"
	price, limit := offer.Ask, goodStock(market.Stock, offer.Good)
	if selling {
		price, limit = offer.Bid, 0
		if view.Town != nil {
			limit = goodStock(view.Town.Stores, offer.Good)
		}
	}
	limit = min(limit, caravan.Capacity)
	help := []string{fmt.Sprintf("%d gold a unit. %s carries up to %d.", price, wagon.Label(), caravan.Capacity)}
	if view.Town != nil && !selling {
		help = append(help, fmt.Sprintf("The yard holds %d. Your treasury holds %d gold.", goodStock(market.Stock, offer.Good), view.Town.Stores.Gold))
	} else if selling {
		help = append(help, fmt.Sprintf("Your stores hold %d %s.", limit, offer.Good))
	}
	text, ok, err := editField(terminal, fmt.Sprintf("How much %s? (1-%d)", offer.Good, limit), help, 2)
	if err != nil || !ok {
		return world.TradeCommand{}, err
	}
	units, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || units < 1 || units > limit {
		return world.TradeCommand{}, nil
	}
	order.Cargo, order.Price = caravan.Cargo{Good: offer.Good, Units: units}, price
	title, info := marketPlan(view, market, wagon, order)
	confirm, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: title, Subtitle: market.Name, Info: info, Theme: screen.Amber, Dialog: true,
		Items: []screen.Item{{Key: 'Y', Label: "Send " + wagon.Label()}, {Key: 'B', Label: "Back"}}, Default: 0,
	})
	if err != nil || confirm != 0 {
		return world.TradeCommand{}, err
	}
	return order, nil
}

// marketPlan explains an order before it is sent: what it costs, which
// wagon goes, and how long the round trip takes.
func marketPlan(view world.TradeView, market world.NeutralMarket, wagon world.TradeWagon, order world.TradeCommand) (string, []string) {
	total := order.Cargo.Units * order.Price
	goods := fmt.Sprintf("%d %s", order.Cargo.Units, order.Cargo.Good)
	trip := journeyWords(market.Journey())
	if order.Directive == "market_sell" {
		return fmt.Sprintf("Sell %s for %d gold", goods, total), []string{
			fmt.Sprintf("%s pays %d gold when the wagon arrives.", marketText(tradeText(view), market).Factor, total),
			fmt.Sprintf("%s loads at %s, reaches %s in %s and is home empty in %s.",
				wagon.Label(), homeName(view), market.Name, trip, journeyWords(2*market.Journey())),
		}
	}
	info := []string{fmt.Sprintf("Paid now and held until the %s is home. If the wagon is turned back or seized, the gold comes back.", order.Cargo.Good)}
	if wagon.At == market.At {
		info = append(info, fmt.Sprintf("%s loads here and is home in %s.", wagon.Label(), trip))
	} else {
		info = append(info, fmt.Sprintf("%s rolls out empty, loads at %s in %s and is home in %s.",
			wagon.Label(), market.Name, trip, journeyWords(2*market.Journey())))
	}
	if order.Cargo.Good == "grain" && market.ID != world.LanternAbbey {
		if road := view.RoadCrisis; road != nil && !road.Resolved {
			info = append(info, "Grain from here crosses the drowned ford. Guard the crossing or risk losing the load.")
		}
	}
	return fmt.Sprintf("Buy %s for %d gold", goods, total), info
}

func orderGrainRoad(terminal *door.Session, view world.TradeView) (world.TradeCommand, error) {
	road := view.RoadCrisis
	text := tradeText(view)
	ford := text.Ford
	var abbey *world.NeutralMarket
	for i := range view.Markets {
		if view.Markets[i].ID == world.LanternAbbey {
			abbey = &view.Markets[i]
		}
	}
	info := []string{fordStage(ford, road)}
	if len(road.Escorts) > 0 {
		info = append(info, ford.Stages["escorted"])
	}
	guardDetail, repairDetail, abbeyDetail := ford.Resolutions.Guard, ford.Resolutions.Repair, ford.Resolutions.Abbey
	reporter, _, _ := strings.Cut(ford.Reporter, ",")
	items := []screen.Item{
		{Key: 'H', Label: "Hear " + reporter + "'s report", Detail: ford.Report + " " + ford.Stakes},
		sectionHeading("Three ways to settle it"),
		{Key: 'G', Label: "Guard the ford", Detail: guardDetail, Disabled: road.Resolved || !road.AtCrossing || len(view.Wagons) == 0},
		{Key: 'R', Label: "Mend the ford", Detail: repairDetail, Disabled: road.Resolved || !road.AtCrossing || road.Losses < 2},
		{Key: 'A', Label: "Buy grain at Lantern Abbey", Detail: abbeyDetail, Disabled: abbey == nil},
		{Key: 'B', Label: "Back to routes"},
	}
	if !road.AtCrossing && !road.Resolved {
		info = append(info, "Travel to the Westgate Pump House to guard or mend the crossing.")
	}
	menu := screen.Menu{Title: ford.Title, Subtitle: "Reported by " + ford.Reporter, Info: info, Items: items, Theme: screen.Amber}
	art := func(screen.Item) image.Image { return marketArt(overlandMillSwatch) }
	i, err := chooseAdventureSections(terminal, terminal.GetKey, menu, art, nil)
	for err == nil && i >= 0 && items[i].Key == 'H' {
		menu.Default = i
		i, err = chooseAdventureSections(terminal, terminal.GetKey, menu, art, nil)
	}
	if err != nil || i < 0 {
		return world.TradeCommand{}, err
	}
	switch items[i].Key {
	case 'G':
		wagon := view.Wagons[0]
		for _, candidate := range view.Wagons {
			if candidate.Cargo.Good == "grain" || candidate.Phase == caravan.Fetching {
				wagon = candidate
			}
		}
		return world.TradeCommand{Directive: "guard_wagon", Wagon: wagon.ID, RetreatAt: 25}, nil
	case 'R':
		return world.TradeCommand{Directive: "repair_road"}, nil
	case 'A':
		return orderNeutralMarket(terminal, *abbey, view)
	}
	return world.TradeCommand{}, nil
}

// visitMarket opens the stalls of the market the party stands in, and
// keeps them open after each order so the player sees what it set moving.
func visitMarket(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, at travel.Hex) error {
	doorsound.Scene("market")
	var notice string
	for {
		view, err := client.Trade(ctx, scope)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(view.Markets, func(m world.NeutralMarket) bool { return m.At == at })
		if i < 0 {
			return manageRoutes(ctx, terminal, client, scope)
		}
		cmd, err := orderNeutralMarketNotice(terminal, view.Markets[i], view, notice)
		if err != nil || cmd.Directive == "" {
			return err
		}
		if notice, err = submitTrade(ctx, terminal, client, scope, cmd); err != nil {
			return err
		}
	}
}
