package lobby

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestDefaultLoadingDoorUsesPreviewBeforeReleasingSpell(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{
		OwnerRef: owner, RequestID: "spell-playtest", Name: "Millward",
	})
	if err != nil {
		t.Fatal(err)
	}
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, "\x1b_Ga=p,")
	press := func(keys, want string) string {
		t.Helper()
		start := len(output)
		term.send(t, keys)
		output = term.waitFor(t, start, want)
		return output[start:]
	}
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Choose your town")
	press("B", "Movement remaining: 96")
	press("W", "Loading doors")
	turn := press("L", "[E End turn]")
	for i := 0; !strings.Contains(turn, "Tovin  HP") && i < 4; i++ {
		turn = press("E", "[E End turn]")
	}
	if !strings.Contains(turn, "Tovin  HP") {
		t.Fatal("the sample wizard never became active")
	}
	press("A", "Begin Fireball")
	turn = press("\x1b[F\x1b[A\x1b[A\r", "[E End turn]")
	for i := 0; !strings.Contains(turn, "Fireball is ready") && i < 5; i++ {
		turn = press("E", "[E End turn]")
	}
	if !strings.Contains(turn, "Fireball is ready") || !strings.Contains(turn, "Fireball reaches") || !strings.Contains(turn, "friendly") {
		t.Fatalf("the release footprint was not presented: %q", turn[max(0, len(turn)-500):])
	}
	var aim string
	for range 5 {
		aim = press("\x1b[C", "[E End turn]")
	}
	center := regexp.MustCompile(`([0-9]+,[0-9]+)  Fireball`).FindStringSubmatch(aim)
	if len(center) != 2 {
		t.Fatalf("keyboard selection lost the spell area: %q", aim[max(0, len(aim)-350):])
	}
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 120, Rows: 44, X: 960, Y: 704}); err != nil {
		t.Fatal(err)
	}
	beforeResize := len(output)
	output = term.waitFor(t, beforeResize, "Initiative")
	if !strings.Contains(output[beforeResize:], center[1]+"  Fireball") {
		t.Fatal("resizing dropped the chosen spell center")
	}
	var selected expedition.Point
	if _, err := fmt.Sscanf(center[1], "%d,%d", &selected.X, &selected.Y); err != nil {
		t.Fatal(err)
	}
	press("\r", "[E End turn]")
	press("Q", "Resume Westgate Pump House")
	press("B", "Your rulers")
	press("B", "\x1b_Ga=p,")
	clickLandingExit(t, term, false)
	term.waitExit(t)

	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := client.Westgate(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(saved.Recent, func(event expedition.Event) bool {
		return event.Kind == "spell_released" && event.Actor == "wizard" && event.At == selected
	}) {
		t.Fatalf("the default door did not release the spell at %+v after resize: %+v", selected, saved.Recent)
	}
}
