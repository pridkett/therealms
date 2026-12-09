package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWestgateSpellPreviewAndReceiptSurviveHandoff(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "caster-agent", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Tovin")
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	stop()

	// Install a deterministic arena for the real worker APIs. The turn,
	// legal orders, rolls, persistence and receipts use production paths.
	storage, err := openStore(t.Context(), config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := storage.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fixture := savedWestgate{revision: 1, cycle: 1, state: expedition.State{
		Actors: []expedition.Actor{
			{ID: "wizard", Name: "Tovin", Kind: "wizard", Team: expedition.Party, At: expedition.Point{X: 7, Y: 8},
				HP: 20, MaxHP: 20, AP: 8, MaxAP: 8, Spells: []expedition.SpellUse{{Spell: expedition.Fireball, Remaining: 1}}},
			{ID: "fighter", Name: "Ida", Kind: "fighter", Team: expedition.Party, At: expedition.Point{X: 9, Y: 8}, HP: 20, MaxHP: 20, MaxAP: 8},
			{ID: "slinger", Name: "Slinger", Kind: "slinger", Team: expedition.Foes, At: expedition.Point{X: 11, Y: 8}, HP: 20, MaxHP: 20},
		},
		Active: "wizard", Initiative: []string{"wizard", "fighter", "slinger"}, Round: 1, Seed: 13,
	}}
	if err := fixture.save(t.Context(), tx, scope); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := storage.db.Close(); err != nil {
		t.Fatal(err)
	}

	client, stop, ctx = runTimedWorld(t, config)
	human, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: human, Revision: 1, CommandID: "start-fireball",
		Order: expedition.Command{Kind: expedition.StartSpell, Spell: expedition.Fireball}})
	if err != nil || pending.Scene.Active != "fighter" || pending.Scene.Actors[0].Casting == nil {
		t.Fatalf("pending cast = %+v, %v", pending, err)
	}
	ready, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: human, Revision: pending.Scene.Revision, CommandID: "finish-fighter",
		Order: expedition.Command{Kind: expedition.EndTurn}})
	if err != nil || ready.Scene.Actors[0].Casting == nil || !ready.Scene.Actors[0].Casting.Ready {
		t.Fatalf("ready cast = %+v, %v", ready, err)
	}
	at := expedition.Point{X: 10, Y: 8}
	preview, err := client.PreviewWestgateSpell(ctx, world.WestgatePreview{Scope: human, Revision: ready.Scene.Revision, At: at})
	if err != nil || !slices.Contains(preview.Actors, "fighter") || !slices.Contains(preview.Actors, "slinger") {
		t.Fatalf("native spell preview = %+v, %v", preview, err)
	}
	stop()

	client, _, ctx = runTimedWorld(t, config)
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var active world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &active, false)
	request := map[string]any{"session_id": active.SessionID, "expected_revision": ready.Scene.Revision, "at": at}
	var fromMCP expedition.SpellPreview
	callRulerMCP(t, ctx, agent, "preview_spell", request, &fromMCP, false)
	if !reflect.DeepEqual(fromMCP, preview) {
		t.Fatalf("restarted preview = %+v; want %+v", fromMCP, preview)
	}
	request["expected_revision"] = ready.Scene.Revision - 1
	callRulerMCP(t, ctx, agent, "preview_spell", request, nil, true)
	var receipt, replay world.WestgateReceipt
	commit := map[string]any{
		"session_id": active.SessionID, "expected_revision": ready.Scene.Revision, "command_id": "release-fireball",
		"order": expedition.Command{Kind: expedition.ReleaseSpell, Spell: expedition.Fireball, At: at},
	}
	callRulerMCP(t, ctx, agent, "act", commit, &receipt, false)
	callRulerMCP(t, ctx, agent, "act", commit, &replay, false)
	if !reflect.DeepEqual(receipt, replay) || receipt.Scene.Actors[1].HP >= 20 ||
		receipt.Scene.Actors[2].HP >= 20 || receipt.Scene.Actors[0].Casting != nil {
		t.Fatalf("released spell receipt = %+v; replay = %+v", receipt, replay)
	}
}
