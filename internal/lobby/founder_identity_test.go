package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/founder"
)

func TestHostedFounderRenameAndIdentityStayGraphical(t *testing.T) {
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
	pressFounderFrame(t, term, &output, press, "N", "Hero name:", size)
	press("\x15Cedric\x1b[D\x1b[3~k\r", "Cedrik / Fighter")

	pressFounderFrame(t, term, &output, press, "Y", "Female Human Fighter", size)
	press("2", "[Y] GENDER   Male")
	initial := pressFounderFrame(t, term, &output, press, "X", "Male Human Fighter", size)
	var rows []identityRow
	for i, ancestry := range founder.Ancestries() {
		rows = append(rows, identityRow{key: door.Key('1' + i), label: ancestry.ID.Label()})
	}
	rows = append(rows, identityRow{key: 'B', label: "Back"})
	stub := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	frame := paintIdentityPicker(size, rows, "Ancestry", "Choose an ancestry", "", "", founder.VisualIdentity{Gender: founder.Male, Ancestry: founder.Human, Class: founder.Fighter}, identityImages{stub, stub}, '1')
	box := frame.controls[len(rows)-2].box
	x, y := (box.Min.X+box.Max.X)/16+1, (box.Min.Y+box.Max.Y)/32+1
	hover := pressFounderFrame(t, term, &output, press, fmt.Sprintf("\x1b[<35;%d;%dM", x, y), "Male Half-Orc Fighter", size)
	if !differsInFounderPane(initial, hover, image.Rect(272, 115, 415, 295)) {
		t.Fatal("hovered ancestry did not change the detailed illustration")
	}
	press(fmt.Sprintf("\x1b[<0;%d;%dM", x, y), "[X] ANCESTRY   Half-Orc")
	before := pressFounderFrame(t, term, &output, press, "H", "Battle icon", size)
	press("P", "Ember")
	press("2", "Customize appearance")
	changed := pressFounderFrame(t, term, &output, press, "F", "Battle icon", size)
	if !differsInFounderPane(before, changed, image.Rect(482, 166, 585, 282)) {
		t.Fatal("the appearance change did not update the battle icon")
	}
	press("2", "Customize appearance")
	press("S", "Visible")
	press("H", "Blue")
	press("7", "[H] Hair color  Blue")
	press("M", "Beard")
	press("4", "[M] Facial hair  Beard")
	painted := press("B", "[H] APPEARANCE   Narrow, scar / Ember")
	if !strings.Contains(painted, "Cedrik / Fighter") || !strings.Contains(painted, "Male") {
		t.Fatal("applying appearance lost other identity choices")
	}
	press("H", "[S] Scar  Visible")
	press("S", "[S] Scar  None")
	press("Z", "[H] APPEARANCE   Narrow, scar / Ember")
	press("S", "Found your company")
	press("1", "View portrait")
	savedSheet := press("E", "GENDER   Male")
	if strings.Contains(savedSheet, "[Y] GENDER") {
		t.Fatal("a saved hero still exposed the gender editor")
	}
	press("S", "Found your company")
	press("C", "Confirm company?")
	press("Y", "Movement remaining:")
	press("P", "Formation and order")
	savedMenu := press("1", "Change appearance")
	if strings.Contains(savedMenu, "[Y] Gender") {
		t.Fatal("the confirmed company still exposed a gender action")
	}
	press("B", "Formation and order")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, term, press)

	state, err := client.Founder(ctx, reconnectActorTestRuler(t, ctx, client, scope))
	if err != nil || len(state.Heroes) != 1 {
		t.Fatalf("saved roster = %+v, %v", state, err)
	}
	got := state.Heroes[0]
	if got.Name != "Cedrik" || got.Gender != founder.Male || got.Ancestry != founder.HalfOrc || got.Appearance.FaceShape() != "narrow" || !got.Appearance.HasScar() || got.Appearance.Palette != "ember" ||
		got.Appearance.EffectiveHairColor() != "blue" || got.Appearance.EffectiveFacialHair() != "beard" {
		t.Fatalf("saved identity = %+v", got)
	}
}
