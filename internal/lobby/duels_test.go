package lobby

import (
	"fmt"
	"testing"

	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestHostedKittyDuelConsentAndRecaps(t *testing.T) {
	client, ctx := founderTestWorker(t)
	lead := makeSharedDoorRuler(t, ctx, client, 42, "Lead")
	guest := makeSharedDoorRuler(t, ctx, client, 43, "Guest")
	foundSharedDoorParty(t, ctx, client, lead)
	for i, hex := range []travel.Hex{{Q: 1}, travel.Home} {
		view, err := client.Travel(ctx, guest)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: guest, CommandID: fmt.Sprintf("duel-road-%d", i), Revision: view.Location.Revision, To: hex,
		}); err != nil {
			t.Fatal(err)
		}
	}
	foundSharedDoorParty(t, ctx, client, guest)
	proposer := openSharedDoorCaller(t, client, 42)
	recipient := openSharedDoorCaller(t, client, 43)

	pressSharedDoor(t, proposer, "F", "Offer a duel")
	pressSharedDoor(t, proposer, "O", "Choose an opposing company")
	pressSharedDoor(t, proposer, "1", "Duel terms")
	pressSharedDoor(t, proposer, "P", "Offer a duel to Guest")
	pressSharedDoor(t, proposer, "O", "Duel invitation sent.")
	pressSharedDoor(t, recipient, "F", "Lead")
	pressSharedDoor(t, recipient, "1", "Accept these terms")
	pressSharedDoor(t, recipient, "A", "Dueling Yard")
	pressSharedDoor(t, proposer, "1", "Resume duel")
	pressSharedDoor(t, proposer, "R", "Dueling Yard")
	pressSharedDoor(t, recipient, "Q", "Offer a duel")
	pressSharedDoor(t, recipient, "1", "Yield your company")
	pressSharedDoor(t, recipient, "Y", "Yield and settle")
	proposerOffset := len(proposer.output.String())
	pressSharedDoor(t, recipient, "Y", "Defeat")
	proposer.waitFor(t, proposerOffset, "Victory")
	for _, terminal := range []*terminalHarness{proposer, recipient} {
		pressSharedDoor(t, terminal, "B", "Offer a duel")
		pressSharedDoor(t, terminal, "B", "Movement remaining:")
		pressSharedDoor(t, terminal, "B", "Your rulers")
		pressSharedDoor(t, terminal, "B", "\x1b_Ga=p,")
		clickLandingExit(t, terminal, false)
		terminal.waitExit(t)
	}
}
