package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/world"
)

func TestAdventureHubKeepsEveryRulerActionAcrossTabs(t *testing.T) {
	for _, ready := range []bool{false, true} {
		hub := adventureHub{ruler: "Ruler", company: world.FounderState{Confirmed: ready},
			items: adventureHubItems(world.WestgateScene{}, ready)}
		for _, size := range []image.Point{image.Pt(384, 256), image.Pt(640, 400), image.Pt(640, 688)} {
			t.Run(fmt.Sprintf("%dx%d/confirmed=%t", size.X, size.Y, ready), func(t *testing.T) {
				count := make(map[door.Key]int)
				for group := range adventureGroups {
					frame := paintAdventureHub(size, hub, group, hub.firstIn(group), hub.firstIn(group))
					for _, control := range frame.controls {
						if control.box.Empty() || !control.box.In(frame.Bounds()) {
							t.Fatalf("control %c has invalid bounds %v", control.action, control.box)
						}
						if hit, ok := frame.hit(control.box.Min.Add(control.box.Size().Div(2))); !ok || hit.action != control.action {
							t.Fatalf("control %c does not own its hit target", control.action)
						}
						count[control.action]++
					}
				}
				for _, item := range hub.items {
					want := 1
					if item.Disabled {
						want = 0
					} else if item.Key == 'B' {
						want = len(adventureGroups)
					}
					if got := count[door.Key(item.Key)]; got != want {
						t.Errorf("control %c appears %d times, want %d", item.Key, got, want)
					}
				}
			})
		}
	}
}

func TestHostedAdventureHubPreviewsArtAndKeepsShortcuts(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	endActorTestSession(t, ctx, client, scope)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Choose your town")
	size := image.Pt(640, 384)
	pumpHouse := pressFounderFrame(t, term, &output, press, "B", "Lead a company into the flooded pump house", size)
	hub := adventureHub{items: adventureHubItems(world.WestgateScene{}, false)}
	layout := paintAdventureHub(size, hub, 0, 'W', 'W')
	for _, control := range layout.controls {
		if control.action != 'E' {
			continue
		}
		mid := control.box.Min.Add(control.box.Size().Div(2))
		hover := fmt.Sprintf("\x1b[<35;%d;%dM", mid.X/8+1, mid.Y/16+1)
		start := len(output)
		orchard := pressFounderFrame(t, term, &output, press, hover, "Search the flooded orchard", size)
		if !differsInFounderPane(pumpHouse, orchard, image.Rect(290, 140, 590, 243)) {
			t.Fatal("hovering the Orchard kept the Pump House illustration")
		}
		if strings.Contains(output[start:], "\x1b[?1049l") {
			t.Fatal("hovering a destination left the graphical hub")
		}
	}
	pressFounderFrame(t, term, &output, press, "2", "Choose a home town and finish creating", size)
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 43, X: 640, Y: 688}); err != nil {
		t.Fatal(err)
	}
	start := len(output)
	const placement = "c=80,r=43,z=10"
	const final = "\x1b_Gm=0;"
	output = term.waitFor(t, start, placement)
	if !strings.Contains(output[start:], "Choose a home town and finish creating") {
		t.Fatal("resizing changed the selected group or destination")
	}
	upload := start + strings.Index(output[start:], placement) + len(placement)
	output = term.waitFor(t, upload, final)
	end := upload + strings.Index(output[upload:], final) + len(final)
	output = term.waitFor(t, end, "\x1b\\")
	_ = uploadedPNG(t, output[start:], image.Pt(640, 688))
	press("q", "The company has no recovered weapons.")
	press("B", "Review recovered weapons")
	leaveActorTestDoor(t, term, press)
}
