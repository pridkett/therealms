package lobby

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/founder"
)

func TestHostedCharacterSheetAdjustsRollsAndKeepsTheDraft(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, nil)
	endActorTestSession(t, ctx, client, scope)
	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Found your company")
	press("A", "Choose a class")
	size := image.Pt(640, 384)
	pressFounderFrame(t, term, &output, press, "1", "Strength 16 (+3)", size)
	// Ability scores are already shown; A moves focus to them.
	term.send(t, "A")
	output = term.settle(t)
	press("+", "Check the score bounds and available points.")
	press("-", "Strength 15 (+2)")

	draft, err := founder.DefaultDraft(founder.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	draft.Scores.Strength--
	preview, err := draft.Preview()
	if err != nil {
		t.Fatal(err)
	}
	layout := paintCharacterSheet(size, draft, preview, image.NewNRGBA(image.Rect(0, 0, 100, 100)), '1', "")
	var dexterityPlus image.Rectangle
	for _, control := range layout.controls {
		if control.action == scorePlus+door.Key(1) {
			dexterityPlus = control.box
		}
	}
	if dexterityPlus.Empty() {
		t.Fatal("the released point did not enable Dexterity's plus control")
	}
	x, y := (dexterityPlus.Min.X+dexterityPlus.Max.X)/16+1, (dexterityPlus.Min.Y+dexterityPlus.Max.Y)/32+1
	adjusted := press(fmt.Sprintf("\x1b[<0;%d;%dM", x, y), "Dexterity 13 (+1)")
	shown := term.screenText()
	if !strings.Contains(shown, "72/72 points allocated") || !strings.Contains(shown, "Weapon +4 to hit, 1d8+2 damage") || strings.Contains(adjusted, "\x1b[?1049l") {
		t.Fatal("the graphic sheet did not recalculate combat statistics and point budget")
	}
	press("X", "Half-Orc")
	ancestry := press("6", "Strength 15 (+2)")
	ancestry += term.screenText()
	if !strings.Contains(ancestry, "Gnome") || !strings.Contains(ancestry, "Dexterity 13 (+1)") {
		t.Fatal("changing ancestry did not keep the inline adjustments")
	}
	rolled := press("R", "Rolled a suggested build.")
	rolled = term.settle(t)[len(output)-len(rolled):] + term.screenText()
	if !strings.Contains(rolled, "72/72 points allocated") {
		t.Fatal("the dice did not propose a full build")
	}
	press("N", "Hero name:")
	press("\x15Courtney\r", "Courtney / Fighter")
	press("B", "Movement remaining:")
	press("P", "Edit hero")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, term, press)

	scope = reconnectActorTestRuler(t, ctx, client, scope)
	state, err := client.Founder(ctx, scope)
	if err != nil || state.Pending == nil || state.Pending.Scores.Total() != founder.ScoreBudget || state.Pending.Ancestry != founder.Gnome || state.Pending.Name != "Courtney" || len(state.Heroes) != 0 {
		t.Fatalf("the exact draft was not retained without adding a hero: %+v, %v", state, err)
	}
	for i, value := range scoreFields(&state.Pending.Scores) {
		if !strings.Contains(rolled, fmt.Sprintf("%s %d (%+d)", abilityNames[i], *value, founder.AbilityModifier(*value))) {
			t.Fatalf("%s differed from the visible result after reconnect: %d", abilityNames[i], *value)
		}
	}
}
