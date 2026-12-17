package lobby

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestHostedFounderShowsOnlyRealmAncestries(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestRealm(t, "elf,half-orc")
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, nil)
	endActorTestSession(t, ctx, client, scope)

	terminal := openTerminal(t, client)
	output := terminal.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, terminal, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Found your company")
	press("A", "Choose a class")
	press("1", "Edit hero")
	choices := press("X", "[B] Back")
	if !strings.Contains(choices, "[1] Elf") || !strings.Contains(choices, "[2] Half-Orc") || strings.Contains(choices, "[3]") {
		t.Fatal("the ancestry picker did not present the realm's Elf and Half-Orc choices")
	}
	press("2", "Edit hero")
	press("S", "Found your company")
	press("B", "Movement remaining:")
	leaveActorTestDoor(t, terminal, press)

	scope = reconnectActorTestRuler(t, ctx, client, scope)
	state, err := client.Founder(ctx, scope)
	if err != nil || len(state.Heroes) != 1 || state.Heroes[0].Ancestry != founder.HalfOrc {
		t.Fatalf("selected ancestry was not saved in the realm: %+v, %v", state.Heroes, err)
	}
}

func TestHostedFounderSavesExpandedAncestries(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":43,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 43)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "ancestry-pty", Name: "Riverward"})
	if err != nil {
		t.Fatal(err)
	}
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}

	var roster founder.State
	order := func(id string, cmd founder.Command) {
		t.Helper()
		saved, err := client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: id, Revision: roster.Revision, Order: cmd})
		if err != nil {
			t.Fatal(err)
		}
		roster = saved.State
	}
	order("old-town", founder.Command{Kind: founder.ChooseTown, TownID: "westgate-ford"})
	order("old-fighter", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	prior := *roster.Pending
	prior.Ancestry = founder.Dwarf
	order("old-ancestry", founder.Command{Kind: founder.UpdateDraft, Draft: &prior})
	order("old-save", founder.Command{Kind: founder.SaveHero})
	original := roster.Heroes[0]
	if err := client.EndSession(ctx, scope); err != nil {
		t.Fatal(err)
	}

	terminal := openTerminal(t, client)
	landed := terminal.waitFor(t, 0, firstLandingFrame)
	press := func(key, want string) {
		t.Helper()
		terminal.send(t, key)
		landed = terminal.waitFor(t, len(landed), want)
	}
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Found your company")
	want := []founder.Ancestry{founder.Tiefling, founder.Gnome, founder.HalfElf, founder.HalfOrc}
	for i, ancestry := range want {
		press("A", "Choose a class")
		press("1", "Edit hero")
		press("X", "Half-Orc")
		press(string(rune('5'+i)), "Edit hero")
		press("V", ancestry.Label()+" Fighter")
		press("\r", "Edit hero")
		press("S", "Found your company")
	}
	press("C", "Confirm company?")
	press("Y", "Movement remaining:")
	press("B", "Your rulers")
	terminal.send(t, "Q")
	terminal.waitExit(t)

	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := client.Founder(ctx, scope)
	if err != nil || !reopened.Confirmed || len(reopened.Heroes) != 1+len(want) {
		t.Fatalf("reopened company did not contain every saved adventurer: %+v, %v", reopened, err)
	}
	if !reflect.DeepEqual(reopened.Heroes[0], original) {
		t.Fatalf("the preexisting Dwarf changed: %+v", reopened.Heroes[0])
	}
	for i, ancestry := range want {
		if got := reopened.Heroes[i+1].Ancestry; got != ancestry {
			t.Errorf("adventurer %d reopened as %q, expected %q", i+2, got, ancestry)
		}
	}
}
