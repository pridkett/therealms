package lobby

import (
	"strings"
	"testing"
	"time"
)

func TestOperatorSettingsSaveAndCancelAgainstWorker(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Operator","operator":true,"kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, "A  Administration")
	press := actorTestPress(t, term, &output)
	press("A", "The Realms Administration")

	prefill := press("P", "Daily allowance 96 movement units")
	if !strings.Contains(prefill, "Daily steps at maximum cost  8") ||
		!strings.Contains(prefill, "Maximum cost per overland step  12") ||
		!strings.Contains(prefill, "until replaced.") {
		t.Fatal("movement dialog did not explain when the displayed policy applies")
	}
	press("0\t11\r", "Enter a whole number from 1 to 1000 in each field.")
	press("\x1b[Z6\r", "Movement policy saved for board day")

	status, err := client.OperatorStatus(ctx, "westgate")
	if err != nil {
		t.Fatal(err)
	}
	if status.MovementRules.DailyHexes != 8 || status.MovementRules.UnitsPerHex != 12 {
		t.Fatalf("scheduling changed the active policy: %+v", status.MovementRules)
	}
	day, err := time.Parse(time.DateOnly, status.Calendar.BoardDay)
	if err != nil {
		t.Fatal(err)
	}
	next := status.NextMovementRules
	if next == nil || next.DailyHexes != 6 || next.UnitsPerHex != 11 ||
		next.EffectiveOn != day.AddDate(0, 0, 1).Format(time.DateOnly) {
		t.Fatalf("saved policy = %+v, active board day = %s", next, status.Calendar.BoardDay)
	}
	prefill = press("P", "Daily allowance 66 movement units")
	if !strings.Contains(prefill, "Daily steps at maximum cost  6") ||
		!strings.Contains(prefill, "Maximum cost per overland step  11") {
		t.Fatal("reopened movement dialog did not display the saved policy")
	}
	press("\x1b", "The Realms Administration")

	press("L", "Maximum rulers per BBS user  Unlimited")
	term.send(t, "2")
	press("\x1b", "The Realms Administration")
	status, err = client.OperatorStatus(ctx, "westgate")
	if err != nil {
		t.Fatal(err)
	}
	if status.DefaultRulerLimit != nil {
		t.Fatalf("cancel saved ruler limit %d", *status.DefaultRulerLimit)
	}
	press("L", "Maximum rulers per BBS user  Unlimited")
	press("2\r", "Maximum rulers per BBS user saved.")
	status, err = client.OperatorStatus(ctx, "westgate")
	if err != nil {
		t.Fatal(err)
	}
	if status.DefaultRulerLimit == nil || *status.DefaultRulerLimit != 2 {
		t.Fatalf("ruler limit was not saved: %+v", status.DefaultRulerLimit)
	}
	prompt := press("L", "Maximum rulers per BBS user  2")
	if !strings.Contains(prompt, "Type Unlimited to remove the default cap") {
		t.Fatal("ruler limit dialog did not explain how to restore Unlimited")
	}
	press("Unlimited\r", "Maximum rulers per BBS user saved.")
	status, err = client.OperatorStatus(ctx, "westgate")
	if err != nil {
		t.Fatal(err)
	}
	if status.DefaultRulerLimit != nil {
		t.Fatalf("Unlimited saved a numeric limit: %d", *status.DefaultRulerLimit)
	}
	press("B", "A  Administration")
	press("P", "[Q] Return to BBS")
	term.send(t, "Q")
	term.waitExit(t)
}
