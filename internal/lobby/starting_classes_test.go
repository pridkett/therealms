package lobby

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestHostedFounderSavesBardMonkAndDruidWithChosenPreparation(t *testing.T) {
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
	size := image.Pt(640, 384)
	pressFounderFrame(t, term, &output, press, "A", "Choose a class", size)
	layout, err := paintClassPicker(size, founder.Classes(), 0, '1')
	if err != nil {
		t.Fatal(err)
	}
	bardButton := layout.controls[5].box
	x, y := (bardButton.Min.X+bardButton.Max.X)/16+1, (bardButton.Min.Y+bardButton.Max.Y)/32+1
	bard := pressFounderFrame(t, term, &output, press, fmt.Sprintf("\x1b[<35;%d;%dM", x, y), "Use trained Influence", size)
	monk := pressFounderFrame(t, term, &output, press, "\x1b[B", "2 AP unarmed strikes", size)
	druid := pressFounderFrame(t, term, &output, press, "\x1b[B", "Cast Thorn at will", size)
	pane := image.Rect(size.X*2/5, size.Y/4, size.X*3/5, size.Y*4/5)
	if !differsInFounderPane(bard, monk, pane) || !differsInFounderPane(monk, druid, pane) {
		t.Fatal("new classes did not render distinct preview art")
	}
	press("6", "Carys / Bard")
	press("S", "Found your company")
	press("A", "Choose a class")
	press("7", "Suri / Monk")
	press("S", "Found your company")
	press("A", "Choose a class")
	press("8", "Rowan / Druid")
	press("M", "Prepared spells")
	press("1", "Prepare Cure")
	press("0", "1 of 2 uses allocated")
	press("2", "Prepare Entangle")
	press("2", "2 of 2 uses allocated")
	press("B", "Rowan / Druid")
	press("S", "Found your company")
	press("C", "Confirm company?")
	press("Y", "Movement remaining:")
	leaveActorTestDoor(t, term, press)
	opened, err := client.StartSession(ctx, world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: scope.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	state, err := client.Founder(ctx, opened)
	if err != nil || len(state.Heroes) != 3 || !state.Confirmed {
		t.Fatalf("saved starting classes = %+v, %v", state, err)
	}
	if state.Heroes[0].Class != founder.Bard || state.Heroes[1].Class != founder.Monk || state.Heroes[2].Class != founder.Druid ||
		!slices.Equal(state.Heroes[2].Prepared, []founder.PreparedUse{{Spell: founder.Entangle, Prepared: 2, Remaining: 2}}) {
		t.Fatalf("saved company did not preserve the three distinct builds: %+v", state.Heroes)
	}
}
