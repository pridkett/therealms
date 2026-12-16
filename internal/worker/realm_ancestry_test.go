package worker

import (
	"reflect"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestRealmArtAndAncestryProfilesStaySeparate(t *testing.T) {
	first := testConfig(t)
	first.AllowedAncestries = "elf"
	second := testConfig(t)
	second.WorldID, second.AllowedAncestries = "stoneford", "dwarf"
	a, _, ctxA := runTimedWorld(t, first)
	b, _, ctxB := runTimedWorld(t, second)
	skin, err := artpack.ReadManifest("../../examples/art-packs/copper-river/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	installed, err := a.InstallArt(ctxA, first.WorldID, skin)
	if err != nil || installed.Revision == world.BuiltinArtRevision {
		t.Fatalf("first realm's art was not activated: %+v, %v", installed, err)
	}
	if info, err := b.ArtStatus(ctxB, second.WorldID); err != nil || info.Revision != world.BuiltinArtRevision {
		t.Fatalf("installing art changed the second realm: %+v, %v", info, err)
	}
	firstCatalog, err := a.FounderCatalog(ctxA)
	if err != nil || len(firstCatalog.Ancestries) != 1 || firstCatalog.Ancestries[0].ID != founder.Elf {
		t.Fatalf("first realm catalog = %+v, %v", firstCatalog.Ancestries, err)
	}
	secondCatalog, err := b.FounderCatalog(ctxB)
	if err != nil || len(secondCatalog.Ancestries) != 1 || secondCatalog.Ancestries[0].ID != founder.Dwarf {
		t.Fatalf("second realm catalog = %+v, %v", secondCatalog.Ancestries, err)
	}
}

func TestRealmAncestriesApplyToDoorAndMCP(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 52, World: config.WorldID, Grant: "realm-ancestry-test", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Cinderkeeper")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	defaultCatalog, err := client.FounderCatalog(ctx)
	if err != nil || !reflect.DeepEqual(defaultCatalog.Ancestries, founder.Ancestries()) {
		t.Fatalf("default catalog = %v, %v", defaultCatalog.Ancestries, err)
	}
	state := founderOrder(t, ctx, client, scope, 0, "choose-town", founder.Command{Kind: founder.ChooseTown, TownID: "westgate-ford"})
	state = founderOrder(t, ctx, client, scope, state.Revision, "begin-old-hero", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	oldDraft := *state.Pending
	oldDraft.Ancestry = founder.Gnome
	state = founderOrder(t, ctx, client, scope, state.Revision, "choose-old-ancestry", founder.Command{Kind: founder.UpdateDraft, Draft: &oldDraft})
	stop()

	config.AllowedAncestries = "elf, half-orc"
	client, _, ctx = runTimedWorld(t, config)
	currentCatalog, err := client.FounderCatalog(ctx)
	if err != nil || len(currentCatalog.Ancestries) != 2 || currentCatalog.Ancestries[0].ID != founder.Elf || currentCatalog.Ancestries[1].ID != founder.HalfOrc {
		t.Fatalf("restricted catalog = %v, %v", currentCatalog.Ancestries, err)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var mcpCatalog rosterCatalog
	callRulerMCP(t, ctx, agent, "founder_catalog", map[string]any{}, &mcpCatalog, false)
	if len(mcpCatalog.Ancestries) != 2 || mcpCatalog.Ancestries[0].ID != string(founder.Elf) || mcpCatalog.Ancestries[1].ID != string(founder.HalfOrc) {
		t.Fatal("the terminal and MCP got different ancestry choices")
	}
	if len(mcpCatalog.Classes) != len(currentCatalog.Classes) {
		t.Fatal("class selection mismatch")
	}
	for i, c := range currentCatalog.Classes {
		if got := mcpCatalog.Classes[i]; got.ID != c.ID || len(got.Kits) != len(c.Kits) || !reflect.DeepEqual(got.Known, c.Known) {
			t.Fatalf("missing editor options for %s", c.ID)
		}
	}
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	oldDraft.Name = "First Keeper"
	state = founderOrder(t, ctx, client, scope, state.Revision, "rename-old-draft", founder.Command{Kind: founder.UpdateDraft, Draft: &oldDraft})
	state = founderOrder(t, ctx, client, scope, state.Revision, "save-old-draft", founder.Command{Kind: founder.SaveHero})
	if state.Heroes[0].Ancestry != founder.Gnome {
		t.Fatalf("the preexisting draft was rewritten: %+v", state.Heroes[0])
	}
	state = founderOrder(t, ctx, client, scope, state.Revision, "begin-new-hero", founder.Command{Kind: founder.BeginHero, Class: founder.Wizard})
	if state.Pending.Ancestry != founder.Elf {
		t.Fatalf("new draft default = %v, want Elf", state.Pending.Ancestry)
	}
	draft := *state.Pending
	draft.Ancestry = founder.Dwarf
	order := founder.Command{Kind: founder.UpdateDraft, Draft: &draft}
	_, err = client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: "native-disallowed", Revision: state.Revision, Order: order})
	checkRemoteError(t, err, "invalid_founder")
	callRulerMCP(t, ctx, agent, "founder_act", map[string]any{
		"session_id": scope.SessionID, "expected_revision": state.Revision, "command_id": "mcp-disallowed", "order": order,
	}, nil, true)
	_, err = client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: "save-disallowed", Revision: state.Revision,
		Order: founder.Command{Kind: founder.SaveHero, Draft: &draft}})
	checkRemoteError(t, err, "invalid_founder")
	draft.Ancestry = founder.HalfOrc
	state = founderOrder(t, ctx, client, scope, state.Revision, "choose-new-ancestry", order)
	state = founderOrder(t, ctx, client, scope, state.Revision, "save-new-hero", founder.Command{Kind: founder.SaveHero})
	if state.Heroes[0].Ancestry != founder.Gnome || state.Heroes[1].Ancestry != founder.HalfOrc {
		t.Fatalf("saved ancestry mismatch: %v and %v", state.Heroes[0].Ancestry, state.Heroes[1].Ancestry)
	}
	state = founderOrder(t, ctx, client, scope, state.Revision, "confirm-company", founder.Command{Kind: founder.Confirm})
	view := readRecruitment(t, ctx, client, scope)
	view = orderRecruitment(t, ctx, client, scope, view, "request-realm-recruit", "request", founder.Thief).View
	if view.Offer == nil || view.Offer.Hero.Ancestry != founder.Elf {
		t.Fatalf("guild recruit ancestry = %+v, want Elf", view.Offer)
	}
}
