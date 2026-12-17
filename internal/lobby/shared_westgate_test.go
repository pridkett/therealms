package lobby

import (
	"context"
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestHostedSharedWestgateHandsControlBetweenCallers(t *testing.T) {
	client, ctx := founderTestWorker(t)
	leader := makeSharedDoorRuler(t, ctx, client, 42, "Leader")
	guest := makeSharedDoorRuler(t, ctx, client, 43, "Guest")
	foundSharedDoorParty(t, ctx, client, leader)
	for i, hex := range []travel.Hex{{Q: 1}, travel.Home} {
		at, err := client.Travel(ctx, guest)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.MoveOverland(ctx, world.TravelMove{
			Scope: guest, CommandID: fmt.Sprintf("guest-road-%d", i), Revision: at.Location.Revision, To: hex,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	foundSharedDoorParty(t, ctx, client, guest)
	offer, err := client.OrderRendezvous(ctx, world.RendezvousCommand{
		Scope: leader, CommandID: "group", Action: "invite", Target: guest.RulerID,
		Objective: "Rescue the engineers.", Terms: "Travel together.",
	})
	if err != nil {
		t.Fatal(err)
	}
	invitation := offer.State.Invitations[0]
	for _, action := range []string{"accept", "follow"} {
		receipt, err := client.OrderRendezvous(ctx, world.RendezvousCommand{
			Scope: guest, CommandID: action, Action: action, Invitation: invitation.ID, Revision: invitation.Revision,
		})
		if err != nil {
			t.Fatal(err)
		}
		invitation = receipt.State.Invitations[0]
	}

	leadTerminal := openSharedDoorCaller(t, client, 42)
	guestTerminal := openSharedDoorCaller(t, client, 43)
	pressSharedDoor(t, guestTerminal, "W", "Waiting for Leader to enter")
	pressSharedDoor(t, leadTerminal, "W", "Field both companies")
	pressSharedDoor(t, leadTerminal, "F", "Choose your company's approach")
	leadStart, guestStart := len(leadTerminal.output.String()), len(guestTerminal.output.String())
	leadTerminal.send(t, "G")
	var leadFrame, guestFrame string
	waitTacticalPNG(t, leadTerminal, &leadFrame, leadStart, "Round 1", image.Pt(640, 384))
	waitTacticalPNG(t, guestTerminal, &guestFrame, guestStart, "Round 1", image.Pt(640, 384))
	acting, watching := leadTerminal, guestTerminal
	if strings.LastIndex(leadFrame, "Your turn") < strings.LastIndex(leadFrame, "Ally's turn") {
		acting, watching = guestTerminal, leadTerminal
		leadFrame, guestFrame = guestFrame, leadFrame
	}
	if !strings.Contains(leadFrame, "Your turn") || !strings.Contains(guestFrame, "Ally's turn") {
		t.Fatal("callers did not see opposite turn indicators in the same battle")
	}
	actingBefore, watchingBefore := len(acting.output.String()), len(watching.output.String())
	acting.send(t, "E")
	// Read the acting caller first: its board keeps animating, and a PTY
	// nobody drains would stall it before the turn reaches the server.
	acting.waitFor(t, actingBefore, "Ally's turn")
	watching.waitFor(t, watchingBefore, "Your turn")

	for _, terminal := range []*terminalHarness{leadTerminal, guestTerminal} {
		pressSharedDoor(t, terminal, "Q", "Resume Westgate Pump House")
	}
	pressSharedDoor(t, leadTerminal, "R", "Propose camp")
	pressSharedDoor(t, leadTerminal, "R", "One company proposes making camp.")
	pressSharedDoor(t, guestTerminal, "R", "Join camp")
	pressSharedDoor(t, guestTerminal, "J", "Stop recovery")
	pressSharedDoor(t, guestTerminal, "S", "Resume recovery")
	leadTerminal.waitFor(t, len(leadTerminal.output.String()), "Recovery pauses here.")
	pressSharedDoor(t, guestTerminal, "X", "Propose camp")
	for _, terminal := range []*terminalHarness{leadTerminal, guestTerminal} {
		pressSharedDoor(t, terminal, "B", "Resume Westgate Pump House")
		pressSharedDoor(t, terminal, "B", "Your rulers")
		terminal.send(t, "Q")
		terminal.waitExit(t)
	}
}

func makeSharedDoorRuler(t *testing.T, ctx context.Context, client *world.Client, player int64, name string) world.Scope {
	t.Helper()
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", player)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "shared-door", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func foundSharedDoorParty(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) {
	t.Helper()
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil || len(survey.Sites) == 0 {
		t.Fatalf("founding sites = %+v, %v", survey, err)
	}
	actions := []founder.Command{
		{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID},
		{Kind: founder.BeginHero, Class: founder.Fighter},
		{Kind: founder.SaveHero},
		{Kind: founder.Confirm},
	}
	var revision int64
	for i, order := range actions {
		receipt, err := client.OrderFounder(ctx, world.FounderOrder{
			Scope: scope, CommandID: fmt.Sprintf("found-%d", i), Revision: revision, Order: order,
		})
		if err != nil {
			t.Fatal(err)
		}
		revision = receipt.State.Revision
	}
}

func openSharedDoorCaller(t *testing.T, client *world.Client, player int) *terminalHarness {
	t.Helper()
	t.Setenv("RENEGADE_CONTEXT_JSON", fmt.Sprintf(`{"version":1,"board_id":"board","player_id":%d,"alias":"Keeper","kitty_graphics":true}`, player))
	terminal := openTerminal(t, client)
	terminal.waitFor(t, 0, firstLandingFrame)
	pressSharedDoor(t, terminal, "P", "Your rulers")
	pressSharedDoor(t, terminal, "1", "Continue with Afterbaud mailbox copies")
	pressSharedDoor(t, terminal, "N", "Movement remaining:")
	return terminal
}

func pressSharedDoor(t *testing.T, terminal *terminalHarness, key, want string) {
	t.Helper()
	offset := len(terminal.output.String())
	terminal.send(t, key)
	terminal.waitFor(t, offset, want)
}
