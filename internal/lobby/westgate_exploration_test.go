package lobby

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/internal/expedition"
)

func TestWestgateExplorationDetourResizesBeforeContact(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	endActorTestSession(t, ctx, client, scope)

	term := openTerminal(t, client) // 80 × 24, measured at 640 × 384.
	output := term.waitFor(t, 0, "\x1b_Ga=p,")
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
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
	output = term.waitFor(t, len(output), "59 movement left")
	time.Sleep(180 * time.Millisecond) // Allow the resize and old pointer queue to settle.
	press("\x1b[D", "4,7  floor / Move 1 movement")
	press("\x1b[<35;77;21M", "4,8  floor / Move 1 movement")
	press("\x1b[<0;77;21M", "58 movement left")
	contact := press("\r", "Initiative")
	uploadedPNG(t, contact, image.Pt(512, 384))
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, term, press)

	scene, err := client.Westgate(ctx, reconnectActorTestRuler(t, ctx, client, scope))
	if err != nil || scene.Exploring || scene.Remaining != 57 || len(scene.Initiative) == 0 {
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
