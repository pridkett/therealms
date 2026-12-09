package lobby

import (
	"testing"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestHostedCampPausesAndAppliesPreparationAfterRest(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "camp-door", Name: "Campkeeper"})
	if err != nil {
		t.Fatal(err)
	}

	terminal := openTerminal(t, client)
	landed := terminal.waitFor(t, 0, "\x1b_Ga=p,")
	pressed := func(keys, want string) {
		t.Helper()
		terminal.send(t, keys)
		landed = terminal.waitFor(t, len(landed), want)
	}
	pressed("P", "Your rulers")
	pressed("1", "Continue with Renegade mailbox copies")
	pressed("N", "Choose your town")
	pressed("1", "Found your company")
	pressed("A", "Choose a class")
	pressed("3", "Edit hero")
	pressed("S", "Found your company")
	pressed("C", "Confirm company?")
	pressed("Y", "Movement remaining: 96")
	pressed("R", "Rest until healed")
	pressed("R", "Stop recovery")
	pressed("S", "Resume recovery")
	pressed("P", "Prepare spells")
	pressed("1", "Prepared slots 2/2")
	pressed("1", "Prepared slots 0/2")
	pressed("1", "Prepared slots 1/2")
	pressed("S", "The new preparation will take effect")
	pressed("V", "Cure 2/2")
	pressed("B", "Resume recovery")
	pressed("U", "Stop recovery")
	// The automatic path advances the remaining stretch without any key.
	landed = terminal.waitFor(t, len(landed), "Camp time 0d 8h")
	pressed("V", "Cure 1/1")
	pressed("B", "Break camp")
	pressed("B", "Movement remaining: 96")
	pressed("B", "Your rulers")
	pressed("B", "\x1b_Ga=p,")
	clickLandingExit(t, terminal, false)
	terminal.waitExit(t)

	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	view, err := client.Camp(ctx, scope)
	if err != nil || view.Site != camp.Inn || view.Phase != camp.Recovered || view.Elapsed != camp.StretchSeconds {
		t.Fatalf("saved hosted camp = %+v, %v", view, err)
	}
	company, err := client.Founder(ctx, scope)
	if err != nil || len(company.Heroes) != 1 || len(company.Heroes[0].Prepared) != 1 ||
		company.Heroes[0].Prepared[0] != (founder.PreparedUse{Spell: founder.Cure, Prepared: 1, Remaining: 1}) {
		t.Fatalf("saved term preparation = %+v, %v", company, err)
	}
}
