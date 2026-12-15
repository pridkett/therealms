package lobby

import (
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestRouteMenuGroupsEntriesUnderSections(t *testing.T) {
	text := marketpack.MustBuiltin()
	pick := func() (world.TradeCommand, error) { return world.TradeCommand{}, nil }
	entries := []routeEntry{
		{label: "Old Bramble", detail: "Parked", section: "Your wagons", order: pick},
		{label: "Swallowtail", detail: "Hauling", section: "Your wagons", order: pick},
		{label: "Old March Market", section: "Markets", order: pick},
		{label: "No sites yet", detail: "Explore to find one.", section: "Settlement sites"},
	}
	menu, index := routeMenu(text, entries, "")
	var got []string
	for _, item := range menu.Items {
		got = append(got, string(rune(max(item.Key, '-')))+" "+item.Label)
	}
	want := []string{"- Your wagons", "1 Old Bramble", "2 Swallowtail", "- Markets", "3 Old March Market",
		"- Settlement sites", "- No sites yet", "B Back"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("menu rows = %q", got)
	}
	if index[1] != 0 || index[4] != 2 || index[0] != -1 || menu.Default != 1 || menu.Subtitle != text.Routes.Intro {
		t.Fatalf("index %v default %d", index, menu.Default)
	}
	if !isSectionHeading(menu.Items[0]) || isSectionHeading(menu.Items[6]) {
		t.Fatal("headings must be told apart from informative rows")
	}
}

func TestGoodNeedReadsTheTownsPlans(t *testing.T) {
	text := marketpack.MustBuiltin()
	summary := &world.TradeTown{Stores: town.Goods{Grain: 4, Timber: 12, Stone: 2}, Plans: []string{"infirmary", "settler-stores"}}
	if got := goodNeed(text, summary, "stone", true); got != "Temple infirmary calls for 6 stone; your stores hold 2." {
		t.Fatalf("stone need = %q", got)
	}
	if got := goodNeed(text, summary, "grain", true); got != "Settler stores calls for 12 grain; your stores hold 4." {
		t.Fatalf("grain need = %q", got)
	}
	if got := goodNeed(text, summary, "timber", true); !strings.Contains(got, "enough for what you have planned") {
		t.Fatalf("timber need = %q", got)
	}
}

func TestWagonStatusUsesPlaceNames(t *testing.T) {
	text := marketpack.MustBuiltin()
	eta := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	view := world.TradeView{Offers: []world.TradeOffer{{Sale: caravan.Sale{ID: "market-sale-000002", Cargo: caravan.Cargo{Good: "timber", Units: 3}}}}}
	wagon := world.TradeWagon{Wagon: caravan.Wagon{ID: "wagon-000001", Phase: caravan.Fetching, Sale: "market-sale-000002",
		Path: []travel.Hex{{}, {Q: 1}}}, ETA: eta, Name: "Old Bramble", Place: "Westgate Ford", Destination: "Old March Market"}
	got := wagonRouteStatus(text, view, wagon)
	if got != "On the road to Old March Market to collect 3 timber. Arrives Fri 6 PM." {
		t.Fatalf("status = %q", got)
	}
}

func TestMarketPlanShowsCostAndRoundTrip(t *testing.T) {
	view := world.TradeView{Town: &world.TradeTown{Name: "Westgate Ford"}}
	market := world.NeutralMarket{ID: world.OldMarchMarket, Name: "Old March Market", At: travel.Hex{Q: 4}, Journey: 48 * time.Hour}
	wagon := world.TradeWagon{Name: "Old Bramble"}
	title, info := marketPlan(view, market, wagon, world.TradeCommand{Directive: "market_buy",
		Cargo: caravan.Cargo{Good: "stone", Units: 4}, Price: 3})
	if title != "Buy 4 stone for 12 gold" || !strings.Contains(strings.Join(info, " "), "in 2 days and is home in 4 days") {
		t.Fatalf("plan = %q %q", title, info)
	}
}

func TestNeutralMarketsStandOnTheMarchRoad(t *testing.T) {
	for at, want := range map[travel.Hex]string{frontier.Market: world.OldMarchMarket, {Q: frontier.HubSpacing}: "march-market-2", {Q: 3 * frontier.HubSpacing}: "march-market-4"} {
		if got, ok := world.NeutralMarketAt(at); !ok || got != want {
			t.Errorf("market at %v = %q", at, got)
		}
	}
	if _, ok := world.NeutralMarketAt(travel.Hex{Q: frontier.HubSpacing, R: frontier.HubTempleR}); ok {
		t.Error("March Temple 2 is not a market")
	}
}
