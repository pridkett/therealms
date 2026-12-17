package lobby

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
)

func TestWestgateExplorationDetourResizesBeforeContact(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	endActorTestSession(t, ctx, client, scope)

	term := openTerminal(t, client) // 80 × 24, measured at 640 × 384.
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Choose your town")
	press("B", "Movement remaining: 96")
	press("W", "Explore Westgate")
	press("X", "Choose your company's approach")
	entrance := press("L", "[V View]")
	uploadedPNG(t, entrance, image.Pt(320, 176))
	press("\x1b[C", "4,8  floor / Move 1 movement")

	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 120, Rows: 44, X: 960, Y: 704}); err != nil {
		t.Fatal(err)
	}
	// Queue the old placement's bottom-right floor cell before the new layout
	// can be displayed. It must leave the detour selected and uncommitted.
	term.send(t, "\x1b[<0;54;11M")
	output = term.waitFor(t, len(output), "87 movement left")
	time.Sleep(180 * time.Millisecond) // Allow the resize and old pointer queue to settle.
	press("\x1b[D", "4,7  floor / Move 1 movement")
	press("\x1b[<35;77;21M", "4,8  floor / Move 1 movement")
	press("\x1b[<0;77;21M", "86 movement left")
	start := len(output)
	press("\r", "Initiative")
	waitTacticalPNG(t, term, &output, start, "Initiative", image.Pt(960, 704))
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, term, press)

	scene, err := client.Westgate(ctx, reconnectActorTestRuler(t, ctx, client, scope))
	if err != nil || scene.Exploring || scene.Remaining != 85 || len(scene.Initiative) == 0 {
		t.Fatalf("contact did not preserve dungeon spending and initiative: %+v, %v", scene, err)
	}
	var steps []expedition.Point
	for _, e := range scene.Recent {
		if e.Kind == "explore_step" {
			steps = append(steps, e.At)
		}
	}
	if want := []expedition.Point{{X: 4, Y: 8}, {X: 5, Y: 8}}; !slices.Equal(steps, want) {
		t.Fatalf("pointer after resize committed %v, want %v", steps, want)
	}
}

func TestHostedKittyOpensAndRemembersTheInspectionRoom(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	endActorTestSession(t, ctx, client, scope)

	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Movement remaining: 96")
	press("W", "Explore Westgate")
	press("X", "Choose your company's approach")
	press("L", "[V View]")
	press("V", "4,7")
	press("\x1b[D", "3,7")
	press("H", "Search mode is on")
	press("\x1b[B", "Move 2 movement")
	press("\r", "85 movement left")
	press("H", "Search mode is off")
	press("\x1b[B", "3,9")
	press("\r", "84 movement left")
	press("\x1b[B", "Open door (1 movement)")
	opened := len(output)
	press("\r", "83 movement left")
	output = term.waitUpload(t, opened)
	if term.screen.Errors() != 0 {
		t.Fatal("the terminal rejected the opened room's Kitty update")
	}
	press("\x1b[B", "inspection rack")
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, term, press)

	restored, err := client.Westgate(ctx, reconnectActorTestRuler(t, ctx, client, scope))
	if err != nil || !restored.Exploring || restored.Searching || restored.Remaining != 83 || restored.ExplorationTime != 4 ||
		!restored.Tiles[9][2].Passable || restored.Tiles[10][2].Object != expedition.InspectionRackID {
		t.Fatalf("the caller's inspected room reopened differently: %+v, %v", restored.Tiles, err)
	}
}
