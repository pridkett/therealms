package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestHostedKittyDuelOfferWithNoRivalsReturnsToDuels(t *testing.T) {
	client, ctx := founderTestWorker(t)
	lead := makeSharedDoorRuler(t, ctx, client, 42, "Lead")
	foundSharedDoorParty(t, ctx, client, lead)
	terminal := openSharedDoorCaller(t, client, 42)
	size := image.Pt(640, 384)

	pressGraphic := func(key, marker string) string {
		t.Helper()
		start := len(terminal.output.String())
		terminal.send(t, key)
		output := terminal.waitFor(t, start, marker)
		packet := start + strings.Index(output[start:], marker) + len(marker)
		const lastChunk = "\x1b_Gm=0;"
		output = terminal.waitFor(t, packet, lastChunk)
		end := packet + strings.Index(output[packet:], lastChunk) + len(lastChunk)
		output = terminal.waitFor(t, end, "\x1b\\")
		uploadedPNG(t, output[packet:], size)
		return output[start:packet]
	}
	pressGraphic("F", "[O] Offer a duel")
	popup := pressGraphic("O", "[B] Return to Duels")
	if !strings.Contains(popup, noDuelRivals) || !strings.Contains(popup, "same overland hex") ||
		!strings.Contains(popup, "Use Contacts to find another ruler") {
		t.Fatalf("missing reason or next step in duel popup: %q", popup)
	}
	pressGraphic("\x1b", "[O] Offer a duel")
	pressGraphic("O", "[B] Return to Duels")
	layout := paintNoDuelRivals(size, screen.Menu{Items: []screen.Item{{Key: 'O'}, {Key: 'B'}}})
	box := layout.controls[0].box
	center := box.Min.Add(box.Size().Div(2))
	pressGraphic(fmt.Sprintf("\x1b[<0;%d;%dM", center.X/8+1, center.Y/16+1), "[O] Offer a duel")
	pressSharedDoor(t, terminal, "B", "Movement remaining:")
	pressSharedDoor(t, terminal, "B", "Your rulers")
	terminal.send(t, "Q")
	terminal.waitExit(t)
}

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
		terminal.send(t, "Q")
		terminal.waitExit(t)
	}
}
