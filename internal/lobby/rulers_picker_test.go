package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestHostedGraphicalRulerPickerPreviewsPagesAndPreservesControl(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	for i := range 9 {
		name := fmt.Sprintf("March Keeper %d", i+1)
		if _, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: fmt.Sprintf("keeper-%d", i), Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	foreign := world.OwnerRef{WorldID: owner.WorldID, OwnerID: world.BBSOwnerID("board", 43)}
	if _, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: foreign, RequestID: "private", Name: "Foreign Keeper"}); err != nil {
		t.Fatal(err)
	}
	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil || len(page.Rulers) != 9 {
		t.Fatalf("owned ruler list = %+v, %v", page, err)
	}
	var held world.Scope
	var towns [2]string
	for i, ruler := range page.Rulers[:2] {
		ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
		scope, err := client.StartSession(ctx, ref)
		if err != nil {
			t.Fatal(err)
		}
		survey, err := client.SurveyFrontier(ctx, scope)
		if err != nil || len(survey.Sites) == 0 {
			t.Fatalf("founding survey = %+v, %v", survey, err)
		}
		var state world.FounderState
		order := func(command founder.Command) {
			t.Helper()
			receipt, err := client.OrderFounder(ctx, world.FounderOrder{Scope: scope, Revision: state.Revision,
				CommandID: fmt.Sprintf("setup-%d", state.Revision), Order: command})
			if err != nil {
				t.Fatal(err)
			}
			state = receipt.State
		}
		order(founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID})
		towns[i] = state.Town.Name
		for range i + 1 {
			order(founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
			order(founder.Command{Kind: founder.SaveHero})
		}
		order(founder.Command{Kind: founder.Confirm})
		if i == 0 {
			if err := client.EndSession(ctx, scope); err != nil {
				t.Fatal(err)
			}
		} else {
			held = scope
		}
	}
	terminal := openTerminal(t, client)
	shown := terminal.waitFor(t, 0, firstLandingFrame)
	press := func(keys, expect string) string {
		t.Helper()
		terminal.send(t, keys)
		shown = terminal.waitFor(t, len(shown), expect)
		return shown
	}
	if !strings.Contains(press("P", "z=10"), "Hero levels: 1") || !strings.Contains(shown, towns[0]) || strings.Contains(shown, "Foreign Keeper") {
		t.Fatal("initial graphical preview showed the wrong account settlement")
	}
	keyboard := len(shown)
	if !strings.Contains(press("\x1b[B", "z=11")[keyboard:], "Hero levels: 1, 1") || !strings.Contains(shown[keyboard:], towns[1]) {
		t.Fatal("keyboard focus did not change the settlement preview")
	}
	view := layoutRulerPicker(screen.CanvasViewport{Cells: image.Pt(80, 24), Pixels: image.Pt(640, 384)}, 8, 12)
	hover := func(what, code int) string {
		box := view.actions[what]
		center := box.Min.Add(box.Size().Div(2))
		return fmt.Sprintf("\x1b[<%d;%d;%dM", code, center.X/8+1, center.Y/16+1)
	}
	press(hover(0, 35), "1 hero")
	newPage := len(shown)
	if !strings.Contains(press("\x1b[6~", "z=10")[newPage:], page.Rulers[8].Name) || !strings.Contains(shown[newPage:], "Page 2") {
		t.Fatal("next page did not display the ninth ruler")
	}
	press("P", "Page 1")
	if err := pty.Setsize(terminal.master, &pty.Winsize{Cols: 48, Rows: 18, X: 384, Y: 288}); err != nil {
		t.Fatal(err)
	}
	shown = terminal.waitFor(t, len(shown), "c=48,r=18")
	view = layoutRulerPicker(screen.CanvasViewport{Cells: image.Pt(48, 18), Pixels: image.Pt(384, 288)}, 8, 12)
	press(hover(1, 35), "2 heroes")
	if _, err := client.Snapshot(ctx, held); err != nil {
		t.Fatalf("preview replaced the existing session: %v", err)
	}
	inspect, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil || inspect.Rulers[0].Occupied || !inspect.Rulers[1].Occupied {
		t.Fatalf("preview opened a controller: %+v, %v", inspect, err)
	}
	if err := client.EndSession(ctx, held); err != nil {
		t.Fatal(err)
	}
	held, err = client.StartSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: page.Rulers[1].ID, PresenceLease: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The picker was painted before the other terminal joined. The worker
	// must still refuse the stale selection at session start.
	press(hover(1, 0), "Continue with Afterbaud mailbox copies")
	press("N", "Your terminal session is active in this realm.")
	if _, err := client.Snapshot(ctx, held); err != nil {
		t.Fatalf("joining from a stale picker replaced the live controller: %v", err)
	}
	terminal.send(t, "Q")
	terminal.waitExit(t)
}
