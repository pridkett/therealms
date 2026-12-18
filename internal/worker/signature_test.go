package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestSignatureTannerySharesVisibleFallAndRiseAcrossClients(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "signature", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Keeper")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := client.StartSignature(ctx, world.WestgateStart{
		Scope: scope, Site: expedition.TannerySite, Approach: expedition.SignatureSouth, CommandID: "tannery-entry",
	})
	if err != nil || entry.Scene.Title != "Cinder Tannery" || entry.Scene.Revision != 1 || entry.Scene.Remaining != 93 {
		t.Fatalf("entry = %+v, %v", entry.Scene, err)
	}
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		current, err := loadSignature(ctx, tx, scope, expedition.TannerySite)
		if err != nil {
			return err
		}
		// Place the same encounter at the first contact square. A seeded
		// combat roll makes the cross-client regression independent of dice.
		for i := range current.state.Actors {
			actor := &current.state.Actors[i]
			switch actor.ID {
			case "fighter":
				actor.At, actor.AP = expedition.Point{X: 7, Y: 9}, 8
			case "vat-troll":
				actor.At, actor.HP = expedition.Point{X: 8, Y: 9}, 1
			}
		}
		attack := expedition.Command{Kind: expedition.Attack, Actor: "fighter", Target: "vat-troll"}
		for seed := uint64(1); seed < 100; seed++ {
			current.state.Seed = seed
			_, events, err := expedition.Apply(current.state, attack)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(events, func(event expedition.Event) bool { return event.Kind == "troll_fell" }) {
				return current.save(ctx, tx, scope, nil)
			}
		}
		t.Fatal("could not seed the near-lethal fight")
		return nil
	})

	client, stop, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	fall, err := client.OrderSignature(ctx, world.WestgateOrder{
		Scope: scope, Site: expedition.TannerySite, CommandID: "native-attack", Revision: entry.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Attack, Actor: "fighter", Target: "vat-troll"},
	})
	if err != nil || !slices.ContainsFunc(fall.Events, func(e expedition.Event) bool { return e.Kind == "troll_fell" }) {
		t.Fatalf("native fight did not record the fall: %+v, %v", fall.Events, err)
	}
	bridge := connectRulerMCP(t, ctx, config.Socket, caller)
	var mcp world.Scope
	callRulerMCP(t, ctx, bridge, "start_session", map[string]any{"ruler_id": ruler.ID}, &mcp, false)
	options := map[string]any{"site": expedition.TannerySite, "session_id": mcp.SessionID}
	var observed mcpScene
	options["full_scene"] = true
	callRulerMCP(t, ctx, bridge, "get_scene", options, &observed, false)
	delete(options, "full_scene")
	payload, err := json.Marshal(observed)
	if err != nil || !reflect.DeepEqual(projectScene(fall.Scene), observed) || strings.Contains(string(payload), "revival_round") || observed.PinFreed != nil || observed.CrossingOpen != nil || observed.LockerOpened != nil || !strings.Contains(observed.Objective, "automatically") ||
		slices.Contains(observed.Initiative, "vat-troll") {
		t.Fatalf("the fallen creature must have no pending trigger in either view: %+v, %v", observed.Initiative, err)
	}
	var fallen world.ObservedEvents
	callRulerMCP(t, ctx, bridge, "read_events", map[string]any{
		"session_id": mcp.SessionID, "after_cursor": 1, "limit": 1,
	}, &fallen, false)
	if fallen.Site != expedition.TannerySite || fallen.Next != fall.Scene.Revision || !sameObservations(fallen.Batches[0].Events, fall.Events) {
		t.Fatalf("native fall did not reach the MCP journal: %+v", fallen)
	}

	stop()
	client, _, ctx = runTimedWorld(t, config)
	bridge = connectRulerMCP(t, ctx, config.Socket, caller)
	var rise mcpReceipt
	for i := 0; i < 3; i++ {
		callRulerMCP(t, ctx, bridge, "act", map[string]any{
			"site": expedition.TannerySite, "session_id": mcp.SessionID, "expected_revision": observed.Revision,
			"full_scene": true, "command_id": "watch-troll-" + string(rune('a'+i)), "order": expedition.Command{Kind: expedition.EndTurn},
		}, &rise, false)
		observed = rise.Scene
		if slices.ContainsFunc(rise.Events, func(event expedition.Event) bool { return event.Kind == "troll_rose" }) {
			break
		}
	}
	if !slices.Contains(rise.Scene.Initiative, "vat-troll") {
		t.Fatalf("the troll failed to rise after reconnect: %+v", rise.Events)
	}
	var caughtUp world.ObservedEvents
	callRulerMCP(t, ctx, bridge, "read_events", map[string]any{
		"site": expedition.TannerySite, "session_id": mcp.SessionID, "after_cursor": fallen.Next,
	}, &caughtUp, false)
	if caughtUp.Next != rise.Scene.Revision || len(caughtUp.Batches) != 1 || !sameObservations(caughtUp.Batches[0].Events, rise.Events) {
		t.Fatalf("reconnected cursor lost the visible rise: %+v", caughtUp)
	}
	callRulerMCP(t, ctx, bridge, "end_session", map[string]any{"session_id": mcp.SessionID}, nil, false)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: expedition.TannerySite})
	if err != nil || !reflect.DeepEqual(rise.Scene, projectScene(resumed)) {
		t.Fatalf("native reconnect diverged from the risen troll: %+v, %v", resumed.Recent, err)
	}
}
