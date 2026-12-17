package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestInspectionTrapSharesDifficultyThroughRestartAndDifferentThieves(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 142, World: config.WorldID, Grant: "search-agent", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Ilen")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	lead, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	other := testSession(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, lead, []founder.Class{founder.Thief, founder.Thief, founder.Fighter})

	for _, member := range []world.Scope{lead, other} {
		company := member.RulerID == lead.RulerID
		if _, err := client.StartWestgate(ctx, world.WestgateStart{Scope: member, CommandID: "start-trap-survey",
			Approach: expedition.ApproachLoading, Explore: true, PartySize: 4, UseCompany: company}); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	var thieves []string
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		for _, member := range []world.Scope{lead, other} {
			d, err := loadWestgate(ctx, tx, member)
			if err != nil {
				return err
			}
			d.state.Inspection.Open, d.state.Inspection.Observed, d.state.Inspection.Trap.Found = true, true, true
			// Seed 7 rolls 8. Both real thieves have Dex +3 and proficiency +2.
			d.state.Seed = 7
			for i := range d.state.Actors {
				a := &d.state.Actors[i]
				if a.ID == d.state.Active {
					a.At = expedition.Point{X: 3, Y: 10}
				}
				if a.Kind == "thief" && member.RulerID == lead.RulerID {
					thieves = append(thieves, a.ID)
				}
			}
			if err := d.save(ctx, tx, member); err != nil {
				return err
			}
		}
		return nil
	})
	if len(thieves) != 2 {
		t.Fatalf("need two independently saved thieves, got %v", thieves)
	}

	action := func(scene world.WestgateScene, thief string) expedition.Command {
		t.Helper()
		at := slices.IndexFunc(scene.Actions, func(cmd expedition.Command) bool {
			return cmd.Kind == expedition.DisarmTrap && cmd.Actor == thief
		})
		if at < 0 {
			t.Fatalf("no legal disarm order for %s", thief)
		}
		return scene.Actions[at]
	}
	requireNarrow := func(receipt world.WestgateReceipt, actor string, dc, movement int) {
		t.Helper()
		if len(receipt.Events) != 1 {
			t.Fatalf("unexpected disarm events %+v", receipt.Events)
		}
		e := receipt.Events[0]
		tile := receipt.Scene.Tiles[10][2]
		if e.Kind != "trap_narrow_miss" || e.Actor != actor || e.Check == nil || e.Check.Bonus != 5 ||
			e.Check.Difficulty != dc || e.Check.Roll+e.Check.Bonus != dc-1 ||
			tile.Trap != expedition.TrapArmed || tile.TrapDifficulty != dc+1 ||
			receipt.Scene.Remaining != movement-1 {
			t.Fatalf("paid attempt did not preserve raised difficulty: event=%+v tile=%+v movement=%d",
				e, tile, receipt.Scene.Remaining)
		}
	}
	client, stop, ctx = runTimedWorld(t, config)
	before, err := client.Westgate(ctx, lead)
	if err != nil {
		t.Fatal(err)
	}
	first, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: lead, CommandID: "first-thief-miss",
		Revision: before.Revision, SiteRevision: &before.SiteRevision, Order: action(before, thieves[0])})
	if err != nil {
		t.Fatal(err)
	}
	requireNarrow(first, thieves[0], 14, before.Remaining)
	peer, err := client.Westgate(ctx, other)
	if err != nil || peer.Tiles[10][2].TrapDifficulty != 15 || peer.SiteRevision != first.Scene.SiteRevision {
		t.Fatalf("an independent party could not see the changed latch, tile=%+v %v", peer.Tiles[10][2], err)
	}
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		d, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		// A roll of 9 would disarm the original latch and now narrowly misses.
		d.state.Seed = 9
		return d.save(ctx, tx, lead)
	})
	client, _, ctx = runTimedWorld(t, config)
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var scope world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": lead.RulerID}, &scope, false)
	var reopened world.WestgateScene
	callRulerMCP(t, ctx, agent, "get_scene", map[string]any{"session_id": scope.SessionID, "full_scene": true}, &reopened, false)
	if reopened.Tiles[10][2].TrapDifficulty != 15 {
		t.Fatal("reconnect lost the first thief's change")
	}
	request := map[string]any{"session_id": scope.SessionID, "command_id": "second-thief-miss", "full_scene": true,
		"expected_revision": reopened.Revision, "expected_site_revision": reopened.SiteRevision,
		"order": action(reopened, thieves[1])}
	var second, repeated world.WestgateReceipt
	callRulerMCP(t, ctx, agent, "act", request, &second, false)
	callRulerMCP(t, ctx, agent, "act", request, &repeated, false)
	if len(second.Events) != 1 || second.Events[0].Kind != "trap_narrow_miss" || second.Events[0].Actor != thieves[1] ||
		second.Events[0].Check != nil || second.Scene.Remaining != reopened.Remaining-1 ||
		second.Scene.Tiles[10][2].Trap != expedition.TrapArmed || second.Scene.Tiles[10][2].TrapDifficulty != 16 {
		t.Fatalf("expected visible outcome without the internal roll: %+v", second.Events)
	}
	if !reflect.DeepEqual(second, repeated) {
		t.Fatal("retry changed the trap difficulty or charged the disarm twice")
	}
	var history world.ObservedEvents
	callRulerMCP(t, ctx, agent, "read_events", map[string]any{"session_id": scope.SessionID, "after_cursor": reopened.Revision}, &history, false)
	if len(history.Batches) != 1 || len(history.Batches[0].Events) != 1 ||
		!reflect.DeepEqual(history.Batches[0].Events[0].Event, second.Events[0]) {
		t.Fatalf("durable check did not match the receipt: %+v", history)
	}
	currentOther, err := client.Westgate(ctx, other)
	if err != nil || currentOther.Tiles[10][2].TrapDifficulty != 16 {
		t.Fatalf("second thief's change was not shared: %+v, %v", currentOther.Tiles[10][2], err)
	}
	_, err = client.OrderWestgate(ctx, world.WestgateOrder{Scope: other, CommandID: "stale-third-thief",
		Revision: peer.Revision, SiteRevision: &peer.SiteRevision, Order: action(peer, "thief")})
	checkRemoteError(t, err, "westgate_revision")
	after, err := client.Westgate(ctx, other)
	if err != nil || after.Remaining != currentOther.Remaining || after.Revision != currentOther.Revision {
		t.Fatal("stale attempt changed the other company's state")
	}
}
