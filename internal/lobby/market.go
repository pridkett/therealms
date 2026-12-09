package lobby

import (
	"fmt"
	"strconv"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/world"
)

func marketRouteEntries(terminal *door.Session, view world.TradeView) []routeEntry {
	var result []routeEntry
	for _, market := range view.Markets {
		detail := fmt.Sprintf("%d grain · %d timber · %d stone · %d gold",
			market.Stock.Grain, market.Stock.Timber, market.Stock.Stone, market.Stock.Gold)
		result = append(result, routeEntry{market.Name, detail, func() (world.TradeCommand, error) {
			return orderNeutralMarket(terminal, market, view)
		}})
	}
	if road := view.RoadCrisis; road != nil {
		detail := "Watch the ford to protect a grain wagon."
		switch {
		case road.Resolved:
			detail = "The ford has been repaired."
		case road.Losses >= 2:
			detail = "Grain road disrupted · Escort a wagon, repair the ford, or source at Lantern Abbey."
		case road.Losses == 1:
			detail = "One grain shipment lost at the ford."
		}
		result = append(result, routeEntry{"Grain road", detail, func() (world.TradeCommand, error) {
			return orderGrainRoad(terminal, view)
		}})
	}
	return result
}

func orderNeutralMarket(terminal *door.Session, market world.NeutralMarket, view world.TradeView) (world.TradeCommand, error) {
	var operations []world.TradeCommand
	var items []screen.Item
	for _, wagon := range view.Wagons {
		if !wagon.Ready(wagon.At) {
			continue
		}
		order := world.TradeCommand{Site: market.ID, Wagon: wagon.ID}
		add := func(directive, label string) {
			order.Directive = directive
			operations = append(operations, order)
			items = append(items, screen.Item{Key: byte('1' + len(items)), Label: label, Detail: wagon.ID})
		}
		switch wagon.At {
		case market.At:
			add("market_buy", "Buy and haul to your town")
		case view.Home:
			add("market_scout", "Send wagon to the market")
			if market.ID == world.OldMarchMarket {
				add("market_sell", "Ship goods to the market")
			}
		default:
			add("market_scout", "Send wagon to the market")
		}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to routes"})
	info := []string{fmt.Sprintf("Stock   %d grain · %d timber · %d stone · %d gold",
		market.Stock.Grain, market.Stock.Timber, market.Stock.Stone, market.Stock.Gold)}
	if market.ID == world.OldMarchMarket && view.RoadCrisis != nil && !view.RoadCrisis.Resolved {
		info = append(info, "A company watching the ford can protect your grain wagon.")
	}
	n, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: market.Name, Info: info, Items: items, Theme: screen.Amber,
	})
	if err != nil || n < 0 || n >= len(operations) {
		return world.TradeCommand{}, err
	}
	order := operations[n]
	if order.Directive == "market_scout" {
		return order, nil
	}
	return chooseMarketCargo(terminal, market, order)
}

func chooseMarketCargo(terminal *door.Session, market world.NeutralMarket, order world.TradeCommand) (world.TradeCommand, error) {
	items := []screen.Item{}
	var offers []world.MarketPrice
	selling := order.Directive == "market_sell"
	for _, offer := range market.Prices {
		if selling {
			offer.Ask = offer.Bid
		}
		if offer.Ask <= 0 {
			continue
		}
		items = append(items, screen.Item{Key: byte('1' + len(items)), Label: titleWord(offer.Good),
			Detail: fmt.Sprintf("%d gold per unit", offer.Ask)})
		offers = append(offers, offer)
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: market.Name, Items: items, Theme: screen.Amber,
	})
	if err != nil || index < 0 || index >= len(offers) {
		return world.TradeCommand{}, err
	}
	offer := offers[index]
	text, ok, err := editField(terminal, "How much "+offer.Good+"?", []string{
		fmt.Sprintf("%d gold per unit. One wagon holds at most %d.", offer.Ask, caravan.Capacity),
	}, 2)
	if err != nil || !ok {
		return world.TradeCommand{}, err
	}
	units, err := strconv.Atoi(text)
	if err != nil || units < 1 || units > caravan.Capacity {
		return world.TradeCommand{}, nil
	}
	order.Cargo, order.Price = caravan.Cargo{Good: offer.Good, Units: units}, offer.Ask
	verb := "Buy"
	if selling {
		verb = "Sell"
	}
	confirm, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: fmt.Sprintf("%s %d %s for %d gold", verb, units, offer.Good, units*offer.Ask), Theme: screen.Amber,
		Items: []screen.Item{{Key: 'Y', Label: "Reserve and dispatch"}, {Key: 'B', Label: "Back"}}, Default: 1,
	})
	if err != nil || confirm != 0 {
		return world.TradeCommand{}, err
	}
	return order, nil
}

func orderGrainRoad(terminal *door.Session, view world.TradeView) (world.TradeCommand, error) {
	road := view.RoadCrisis
	info := []string{
		"Stand at the ford before assigning a company to watch the crossing.",
		fmt.Sprintf("%d shipments lost. Lantern Abbey can supply grain after two losses.", road.Losses),
	}
	var items []screen.Item
	var orders []world.TradeCommand
	if !road.Resolved && road.AtCrossing {
		if road.Losses >= 2 {
			items = append(items, screen.Item{Key: 'R', Label: "Repair the ford with town stores",
				Detail: fmt.Sprintf("%d timber and %d stone", road.RepairCost.Timber, road.RepairCost.Stone)})
			orders = append(orders, world.TradeCommand{Directive: "repair_road"})
		}
		for i, w := range view.Wagons {
			items = append(items, screen.Item{Key: byte('1' + i), Label: "Assign watch for " + w.ID})
			orders = append(orders, world.TradeCommand{Directive: "guard_wagon", Wagon: w.ID, RetreatAt: 25})
		}
	} else if road.Resolved {
		info = []string{"The repaired ford is open to grain wagons."}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to routes"})
	i, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Grain road", Info: info, Items: items, Theme: screen.Amber,
	})
	if err != nil || i < 0 || i >= len(orders) {
		return world.TradeCommand{}, err
	}
	return orders[i], nil
}
