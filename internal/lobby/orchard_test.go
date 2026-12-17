package lobby

import (
	"image"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
)

func TestDefaultDoorOpensTheDrownedOrchard(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	endActorTestSession(t, ctx, client, scope)
	terminal := openTerminal(t, client)
	output := terminal.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, terminal, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Choose your town")
	press("B", "Movement remaining:")
	press("E", "Maintenance stair")

	start := len(output)
	terminal.send(t, "S")
	// The briefing also uploads a full Kitty frame. Wait for the arrival
	// splash's own button before reading the splash image.
	splash := terminal.waitFor(t, start, "Enter / Click to continue")
	splashStart := start + strings.Index(splash[start:], "Enter / Click to continue")
	upload := terminal.waitFor(t, splashStart, "m=0;")
	end := splashStart + strings.Index(upload[splashStart:], "m=0;")
	output = terminal.waitFor(t, end, "\x1b\\")
	uploadedPNG(t, output[splashStart:], image.Pt(320, 200))
	start = len(output)
	view := press("\r", "[E End turn]")
	waitTacticalPNG(t, terminal, &output, start, "[E End turn]", image.Pt(640, 384))
	if !strings.Contains(view, "Drowned Orchard") {
		t.Fatal("the expedition header did not identify the orchard")
	}
	press("\x1b[C", "4,7")
	press("\x1b[C", "5,7")
	press("\x1b[C", "6,7")
	press("\r", "Ida moves.")
	press("\x1b[C", "Clear the maintenance stair")
	press("\r", "The lower crossing is clear.")
	press("Q", "Drowned Orchard")
	leaveActorTestDoor(t, terminal, press)

	scope = reconnectActorTestRuler(t, ctx, client, scope)
	scene, err := client.Orchard(ctx, scope)
	if err != nil || !scene.PinFreed || scene.Tiles[6][6].Kind != expedition.Crossing || scene.CrossingOpen {
		t.Fatalf("door orders did not save the orchard stair independently of the spillway: %+v, %v", scene.Recent, err)
	}
	westgate, err := client.Westgate(ctx, scope)
	if err != nil || westgate.Revision != 0 || westgate.CrossingOpen {
		t.Fatalf("opening the orchard also changed a Westgate encounter: %+v, %v", westgate, err)
	}
}
