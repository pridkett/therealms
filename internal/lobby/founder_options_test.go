package lobby

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestFounderKitCatalogDisplaysArtAndCurrentSheet(t *testing.T) {
	size := image.Pt(640, 400)
	for _, class := range founder.Classes() {
		t.Run(string(class.ID), func(t *testing.T) {
			draft, err := founder.DefaultDraft(class.ID)
			if err != nil {
				t.Fatal(err)
			}
			draft.Scores.Strength = 18
			kits := founder.Kits(class.ID)
			options, err := founderKitOptions(draft, kits)
			if err != nil || len(options) == 0 || len(options) != len(kits) {
				t.Fatalf("starting kits = %+v, %v", options, err)
			}
			for i, kit := range kits {
				frame, err := paintFounderOptions(size, "Starting kit", options, i, '1')
				if err != nil || len(frame.controls) != len(kits)+1 {
					t.Fatalf("could not paint %s: %v", kit.ID, err)
				}
				if class.ID == founder.Fighter && i == 0 && !strings.Contains(strings.Join(frame.text, "\n"), "+6 to hit · 1d8+4 damage") {
					t.Fatalf("kit uses the old default attack values: %v", frame.text)
				}
			}
		})
	}
}

func TestFounderBackgroundPreviewUsesOnlyClassEligibleSkills(t *testing.T) {
	monk, err := founder.DefaultDraft(founder.Monk)
	if err != nil {
		t.Fatal(err)
	}
	backgrounds, _, err := founderBackgroundOptions(monk)
	if err != nil || slices.Contains(backgrounds, founder.Soldier) {
		t.Fatalf("a background without an eligible new skill was offered: %v, %v", backgrounds, err)
	}
	rangers, err := founder.DefaultDraft(founder.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	skills, options, err := founderSkillOptions(rangers, founder.Scout)
	if err != nil || !slices.Equal(skills, []founder.Skill{founder.Stealth}) {
		t.Fatalf("Scout options repeated a Ranger class skill: %v, %v", skills, err)
	}
	if details := strings.Join(options[0].details(), "\n"); !strings.Contains(details, "Ability modifier: +3") ||
		!strings.Contains(details, "Training: +2") || !strings.Contains(details, "Total bonus: +5") {
		t.Fatalf("trained bonus did not reflect the current draft: %s", details)
	}
}

func TestHostedFounderChoosesIllustratedKitAndBackgroundSkill(t *testing.T) {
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
	press("1", "Ida / Fighter")
	compact := image.Pt(640, 384)
	sword := pressFounderFrame(t, term, &output, press, "K", "1d8+3 damage", compact)
	axe := pressFounderFrame(t, term, &output, press, "\x1b[B", "1d6+3 damage", compact)
	pane := image.Rect(compact.X/2, compact.Y/3, compact.X*3/4, compact.Y*2/3)
	if !differsInFounderPane(sword, axe, pane) {
		t.Fatal("keyboard focus did not repaint the equipment preview")
	}
	press("\x1b", "Ida / Fighter")
	pressFounderFrame(t, term, &output, press, "K", "1d8+3 damage", compact)
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 43, X: 640, Y: 688}); err != nil {
		t.Fatal(err)
	}
	expanded := image.Pt(640, 688)
	pressFounderFrame(t, term, &output, press, "", "1d8+3 damage", expanded)
	draft, err := founder.DefaultDraft(founder.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	kits, err := founderKitOptions(draft, founder.Kits(draft.Class))
	if err != nil {
		t.Fatal(err)
	}
	kitView, err := paintFounderOptions(expanded, "Starting kit", kits, 0, '1')
	if err != nil {
		t.Fatal(err)
	}
	click := func(frame founderFrame, row, button int) string {
		box := frame.controls[row].box
		x, y := (box.Min.X+box.Max.X)/16+1, (box.Min.Y+box.Max.Y)/32+1
		return fmt.Sprintf("\x1b[<%d;%d;%dM", button, x, y)
	}
	press(click(kitView, 1, 0), "Ida / Fighter")
	pressFounderFrame(t, term, &output, press, "G", "Background", expanded)
	_, backgrounds, err := founderBackgroundOptions(draft)
	if err != nil {
		t.Fatal(err)
	}
	bgView, err := paintFounderOptions(expanded, "Background", backgrounds, 0, '1')
	if err != nil {
		t.Fatal(err)
	}
	pressFounderFrame(t, term, &output, press, click(bgView, 0, 35), "Locks: +2 training", expanded)
	pressFounderFrame(t, term, &output, press, "\r", "Total bonus: +1", expanded)
	pressFounderFrame(t, term, &output, press, "\x1b[B", "Total bonus: +3", expanded)
	press("\r", "Ida / Fighter")
	press("S", "Found your company")
	press("C", "Confirm company?")
	press("Y", "Movement remaining:")
	leaveActorTestDoor(t, term, press)
	resumed, err := client.StartSession(ctx, world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: scope.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	state, err := client.Founder(ctx, resumed)
	if err != nil || !state.Confirmed || len(state.Heroes) != 1 {
		t.Fatalf("confirmed character = %+v, %v", state, err)
	}
	hero := state.Heroes[0]
	if hero.Gear.ID != "axe-and-shield" || hero.Background != founder.Artisan || hero.BackgroundSkill != founder.Locks || hero.Sheet().Skills[founder.Locks] != 3 {
		t.Fatalf("resumed hero has the wrong kit or trained skill: %+v", hero)
	}
}
