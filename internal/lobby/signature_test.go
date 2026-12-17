package lobby

import (
	"image"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestDefaultDoorShowsCastleBreathAndProtectiveRecess(t *testing.T) {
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
	press("K", "Encounter sites")
	press("4", "Window passage")
	start := len(output)
	view := press("N", "[E End turn]")
	waitTacticalPNG(t, terminal, &output, start, "[E End turn]", image.Pt(640, 384))
	if !strings.Contains(view, "Sunbreak Audience Hall") {
		t.Fatal("the normal door did not identify the castle encounter")
	}

	for x := 4; x <= 7; x++ {
		press("\x1b[C", string(rune('0'+x))+",3")
	}
	press("\r", "7,3  Ida conscious")
	// The dragon may already have aimed at the doors in round one. Advance
	// at most twice to get a tell aimed at Ida's exposed dais approach.
	status := press("E", "[E End turn]")
	if !strings.Contains(status, "Dragon breath threatens the marked squares.") {
		status = press("E", "Dragon breath threatens the marked squares.")
	}
	if !strings.Contains(status, "Recesses shelter you.") {
		t.Fatal("the dragon's visible tell should identify the cover rule")
	}
	press("M", "Reduced motion on.")
	press("\x1b[D", "6,3")
	press("\x1b[A", "window recess")
	press("\r", "6,2  Ida conscious")
	press("E", "The fire rolls past the deep recesses.")

	press("Q", "Encounter sites")
	leaveActorTestDoor(t, terminal, press)
	scope = reconnectActorTestRuler(t, ctx, client, scope)
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: expedition.CastleSite})
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range scene.Actors {
		if actor.Name == "Ida" && actor.At == (expedition.Point{X: 6, Y: 2}) && actor.HP > 0 {
			return
		}
	}
	t.Fatal("the castle save lost the adventurer's shelter square")
}
