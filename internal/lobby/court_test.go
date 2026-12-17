package lobby

import (
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestHostedDoorStationsAndFieldsAReserveFromTheRulerMenu(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, []founder.Class{founder.Fighter, founder.Thief})
	endActorTestSession(t, ctx, client, scope)

	terminal := openTerminal(t, client)
	output := terminal.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, terminal, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Movement remaining:")
	press("Z", "Court and reserves")
	press("S", "Station at")
	press("2", "Field company 1  /  Reserves 1")
	press("R", "Reserve journeys")
	press("X", "Court and reserves")
	press("F", "Return to the field")
	press("A", "Field company 2  /  Reserves 0")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, terminal, press)
}
