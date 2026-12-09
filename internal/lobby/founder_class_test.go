package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestHostedClassPickerPreviewsHoverAndKeyboard(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, nil)
	endActorTestSession(t, ctx, client, scope)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Found your company")
	size := image.Pt(640, 384)
	initial := pressFounderFrame(t, term, &output, press, "A", "d10 hit die. 0 prepared spell slots.", size)
	layout, err := paintClassPicker(size, founder.Classes(), 0, '1')
	if err != nil {
		t.Fatal(err)
	}
	thief := layout.controls[1].box
	x, y := (thief.Min.X+thief.Max.X)/16+1, (thief.Min.Y+thief.Max.Y)/32+1
	hovered := pressFounderFrame(t, term, &output, press, fmt.Sprintf("\x1b[<35;%d;%dM", x, y), "d8 hit die. 0 prepared spell slots.", size)
	keyboard := pressFounderFrame(t, term, &output, press, "\x1b[B", "d8 hit die. 2 prepared spell slots.", size)
	pane := image.Rect(size.X*2/5, size.Y/4, size.X*3/5, size.Y*4/5)
	if !differsInFounderPane(initial, hovered, pane) || !differsInFounderPane(hovered, keyboard, pane) {
		t.Fatal("moving focus did not redraw the class illustration")
	}
	press("\r", "Mara / Cleric")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, term, press)
}

func pressFounderFrame(t *testing.T, term *terminalHarness, output *string, press func(string, string) string, keys, want string, size image.Point) image.Image {
	t.Helper()
	start := len(*output)
	press(keys, want)
	const final = "\x1b_Gm=0;"
	*output = term.waitFor(t, start, final)
	marker := strings.Index((*output)[start:], final)
	*output = term.waitFor(t, start+marker+len(final), "\x1b\\")
	return uploadedPNG(t, (*output)[start:], size)
}

func differsInFounderPane(a, b image.Image, pane image.Rectangle) bool {
	for y := pane.Min.Y; y < pane.Max.Y; y++ {
		for x := pane.Min.X; x < pane.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				return true
			}
		}
	}
	return false
}
