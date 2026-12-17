package lobby

import (
	"image"
	"strings"
	"testing"
)

func TestHostedFounderStudioSwitchesViewsOnTheSameKittyScreen(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, nil)
	endActorTestSession(t, ctx, client, scope)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Found your company")
	press("A", "Choose a class")
	press("1", "Edit hero")
	size := image.Pt(640, 384)
	portrait := pressFounderFrame(t, term, &output, press, "V", "Portrait / Ida", size)
	stage := image.Rect(40, 88, 375, 306)
	offset := len(output)
	miniature := pressFounderFrame(t, term, &output, press, "I", "Battle icon / Ida", size)
	if !differsInFounderPane(portrait, miniature, stage) || strings.Contains(output[offset:], "\x1b[?1049l") {
		t.Fatal("switching art must redraw the framed stage without leaving the Kitty screen")
	}
	press("P", "Portrait / Ida")
	press("\r", "Edit hero")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, term, press)
}
