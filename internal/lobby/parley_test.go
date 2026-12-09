package lobby

import (
	"testing"

	"github.com/pridkett/therealms/world"
)

func TestDefaultDoorCanNegotiateForTheEngineers(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	_, err := client.CreateRuler(ctx, world.CreateRuler{
		OwnerRef:  world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)},
		RequestID: "negotiator", Name: "Dain",
	})
	if err != nil {
		t.Fatal(err)
	}
	terminal := openTerminal(t, client)
	pos := len(terminal.waitFor(t, 0, "\x1b_Ga=p,"))
	press := func(key, text string) {
		t.Helper()
		terminal.send(t, key)
		pos = len(terminal.waitFor(t, pos, text))
	}
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Choose your town")
	press("B", "Movement remaining: 96")
	press("W", "Toll collector")
	press("O", "The toll collector wants safe passage")
	press("\x1b[D", "Alda the toll collector conscious")
	press("\r", "Westgate actions")
	press("2", "Engineers safe: 2 of 2")
	press("B", "Westgate expedition report")
	press("B", "Your rulers")
	press("B", "\x1b_Ga=p,")
	clickLandingExit(t, terminal, false)
	terminal.waitExit(t)
}
