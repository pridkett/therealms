package lobby

import (
	"fmt"
	"testing"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestHostedKittyOpensTheNeutralMarketAndShipsAStandingBid(t *testing.T) {
	client, ctx := founderTestWorker(t)
	scope := makeSharedDoorRuler(t, ctx, client, 42, "Mara")
	foundSharedDoorParty(t, ctx, client, scope)
	for i, at := range []travel.Hex{{Q: 1}, {Q: 2}, travel.PumpHouse, frontier.Market} {
		view, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: fmt.Sprintf("meet-market-%d", i),
			Revision: view.Location.Revision, To: at}); err != nil {
			t.Fatal(err)
		}
	}
	terminal := openSharedDoorCaller(t, client, 42)
	pressSharedDoor(t, terminal, "T", "Market and shipping routes")
	pressSharedDoor(t, terminal, "M", "Old March Market")
	pressSharedDoor(t, terminal, "2", "Ship goods to the market")
	pressSharedDoor(t, terminal, "2", "Stone")
	pressSharedDoor(t, terminal, "3", "How much stone?")
	pressSharedDoor(t, terminal, "2\r", "Sell 2 stone for 4 gold")
	pressSharedDoor(t, terminal, "Y", "Your route order was recorded.")
	pressSharedDoor(t, terminal, "B", "Westgate overland map")
	pressSharedDoor(t, terminal, "B", "Movement remaining:")
	pressSharedDoor(t, terminal, "B", "Your rulers")
	pressSharedDoor(t, terminal, "B", "\x1b_Ga=p,")
	clickLandingExit(t, terminal, false)
	terminal.waitExit(t)

	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: scope.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	view, err := client.Trade(ctx, scope)
	if err != nil || len(view.Offers) != 1 || view.Offers[0].Buyer != world.OldMarchMarket ||
		view.Offers[0].State != caravan.InTransit || view.Offers[0].Escrow != 4 || view.Offers[0].Cargo.Units != 2 {
		t.Fatalf("the hosted bid did not dispatch physical stone: %+v, %v", view.Offers, err)
	}
}
