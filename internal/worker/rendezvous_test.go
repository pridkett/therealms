package worker

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestRendezvousCostsOwnTravelUntilFollowingAndFreezesTheRoster(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	leader := testSession(t, ctx, client, config.WorldID)
	makeAgent := func(player int64, name string) (doormcp.Caller, world.Ruler) {
		t.Helper()
		caller := doormcp.Caller{BoardID: "board", PlayerID: player, World: config.WorldID, Grant: name, Play: true}
		return caller, createTestRuler(t, ctx, client, mcpOwner(caller), name)
	}
	follower, guest := makeAgent(42, "Asha")
	visitor, late := makeAgent(43, "Isha")

	guestNative, err := client.StartSession(ctx, world.RulerRef{WorldID: config.WorldID, OwnerID: mcpOwner(follower).OwnerID, RulerID: guest.ID})
	if err != nil {
		t.Fatal(err)
	}
	buildWestgateCompany(t, ctx, client, leader, []founder.Class{founder.Fighter, founder.Cleric})
	walk := func(scope world.Scope, id string, to travel.Hex) world.TravelReceipt {
		t.Helper()
		here, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		moved, err := client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: id, Revision: here.Location.Revision, To: to})
		if err != nil {
			t.Fatal(err)
		}
		return moved
	}
	walk(guestNative, "away", travel.Hex{Q: 1})
	buildWestgateCompany(t, ctx, client, guestNative, []founder.Class{founder.Thief, founder.Wizard})
	out, err := client.SpendMovement(ctx, world.SpendMovement{Scope: guestNative, CommandID: "earlier-trips", ExpectedRevision: 1, Amount: 92})
	if err != nil || out.Snapshot.RemainingMovement != 2 {
		t.Fatalf("guest's prior travel balance = %+v, %v", out, err)
	}
	invite := func(target string) world.Invitation {
		t.Helper()
		receipt, err := client.OrderRendezvous(ctx, world.RendezvousCommand{
			Scope: leader, CommandID: "invite-" + target, Action: "invite", Target: target,
			Objective: "Rescue the pump-house crew.", Terms: "Share the approach; keep personal property.",
		})
		if err != nil {
			t.Fatal(err)
		}
		return receipt.State.Invitations[0]
	}
	agenda, later := invite(guest.ID), invite(late.ID)
	guestMCP := connectRulerMCP(t, ctx, config.Socket, follower)
	var guestScope world.Scope
	callRulerMCP(t, ctx, guestMCP, "start_session", map[string]any{"ruler_id": guest.ID}, &guestScope, false)
	accept := map[string]any{"session_id": guestScope.SessionID, "command_id": "accept", "action": "accept",
		"invitation_id": agenda.ID, "expected_revision": agenda.Revision}
	callRulerMCP(t, ctx, guestMCP, "rendezvous_order", accept, nil, true)
	var away world.TravelView
	callRulerMCP(t, ctx, guestMCP, "get_overland", map[string]any{"session_id": guestScope.SessionID}, &away, false)
	if away.Location.Hex.At != (travel.Hex{Q: 1}) {
		t.Fatalf("accept teleported the guest: %+v", away.Location)
	}
	assertTravelQuote(t, away, travel.Home, 2)
	var arrived world.TravelReceipt
	callRulerMCP(t, ctx, guestMCP, "move_overland", map[string]any{
		"session_id": guestScope.SessionID, "command_id": "meet", "expected_revision": away.Location.Revision, "to": travel.Home,
	}, &arrived, false)
	if arrived.Cost != 2 || arrived.View.Remaining != 0 {
		t.Fatalf("guest did not pay for the road to the meeting: %+v", arrived.View)
	}
	var receipt world.RendezvousReceipt
	callRulerMCP(t, ctx, guestMCP, "rendezvous_order", accept, &receipt, false)
	var joined world.RendezvousReceipt
	callRulerMCP(t, ctx, guestMCP, "rendezvous_order", map[string]any{
		"session_id": guestScope.SessionID, "command_id": "follow", "action": "follow",
		"invitation_id": agenda.ID, "expected_revision": receipt.State.Invitations[0].Revision,
	}, &joined, false)
	if joined.State.Leader != leader.RulerID {
		t.Fatalf("the exhausted party could not follow: %+v", joined.State)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{Scope: leader, CommandID: "solo", To: travel.Hex{Q: 1}, SafeSoloCost: 2})
	checkRemoteError(t, err, "travel_blocked")
	moved := walk(leader, "together", travel.Hex{Q: 1})
	var behind world.TravelView
	callRulerMCP(t, ctx, guestMCP, "get_overland", map[string]any{"session_id": guestScope.SessionID}, &behind, false)
	if moved.View.Remaining != 94 || behind.Remaining != 0 || behind.Location.Hex.At != moved.View.Location.Hex.At {
		t.Fatalf("group travel cost or location diverged: %+v, %+v", moved, behind)
	}
	callRulerMCP(t, ctx, guestMCP, "rendezvous_order", map[string]any{
		"session_id": guestScope.SessionID, "command_id": "chat", "action": "chat", "text": "I can take the gallery.",
	}, nil, false)
	if view, err := client.Rendezvous(ctx, leader); err != nil ||
		!slices.ContainsFunc(view.Signals, func(note world.PartySignal) bool { return note.Author.ID == guest.ID }) {
		t.Fatalf("party signal missing: %+v, %v", view, err)
	}
	rev := moved.View.Location.Revision
	entry, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: leader, CommandID: "westgate", Approach: expedition.ApproachGallery, UseCompany: true, TravelRevision: &rev,
	})
	if err != nil || len(entry.Scene.Participants) != 2 || entry.Scene.Remaining != 87 {
		t.Fatalf("joint threshold = %+v, %v", entry, err)
	}
	var visitorScene world.WestgateScene
	callRulerMCP(t, ctx, guestMCP, "get_scene", map[string]any{"session_id": guestScope.SessionID, "full_scene": true}, &visitorScene, false)
	if visitorScene.Revision != entry.Scene.Revision || visitorScene.Active != entry.Scene.Active ||
		visitorScene.Remaining != 0 || len(visitorScene.Participants) != 2 {
		t.Fatalf("exhausted guest did not share the scene: %+v", visitorScene)
	}
	if (len(visitorScene.Actions) > 0) == (len(entry.Scene.Actions) > 0) {
		t.Fatalf("both or neither controllers could act: leader=%d guest=%d", len(entry.Scene.Actions), len(visitorScene.Actions))
	}
	var guestLocation world.TravelView
	callRulerMCP(t, ctx, guestMCP, "get_overland", map[string]any{"session_id": guestScope.SessionID}, &guestLocation, false)
	if guestLocation.Location.Interior != world.WestgateSite || guestLocation.Remaining != 0 {
		t.Fatalf("guest never crossed the jointly paid threshold: %+v", guestLocation)
	}
	acting := entry.Scene
	if acting.ActiveController == leader.RulerID {
		callRulerMCP(t, ctx, guestMCP, "act", map[string]any{
			"session_id": guestScope.SessionID, "command_id": "forbidden-assist",
			"expected_revision": acting.Revision, "order": expedition.Command{Kind: expedition.EndTurn},
		}, nil, true)
	} else {
		_, err := client.OrderWestgate(ctx, world.WestgateOrder{
			Scope: leader, CommandID: "forbidden-assist", Revision: acting.Revision,
			Order: expedition.Command{Kind: expedition.EndTurn},
		})
		checkRemoteError(t, err, "westgate_illegal")
		acting = visitorScene
	}
	index := slices.IndexFunc(acting.Actions, func(a expedition.Command) bool { return a.Kind == expedition.Move })
	if index < 0 {
		t.Fatal("the first company had no playable map movement")
	}
	var decision world.WestgateReceipt
	if acting.ActiveController == leader.RulerID {
		decision, err = client.OrderWestgate(ctx, world.WestgateOrder{
			Scope: leader, CommandID: "shared-move", Revision: acting.Revision, Order: acting.Actions[index],
		})
		if err != nil {
			t.Fatal(err)
		}
	} else {
		callRulerMCP(t, ctx, guestMCP, "act", map[string]any{
			"session_id": guestScope.SessionID, "command_id": "shared-move",
			"expected_revision": acting.Revision, "order": acting.Actions[index],
		}, &decision, false)
	}
	if decision.Scene.Revision != acting.Revision+1 || len(decision.Events) == 0 {
		t.Fatalf("shared move receipt = %+v", decision)
	}
	var journal world.ObservedEvents
	callRulerMCP(t, ctx, guestMCP, "read_events", map[string]any{
		"session_id": guestScope.SessionID, "after_cursor": acting.Revision,
	}, &journal, false)
	if journal.Revision != decision.Scene.Revision || len(journal.Batches) != 1 ||
		!slices.ContainsFunc(journal.Batches[0].Events, func(e world.ObservedEvent) bool {
			return e.Kind == "move" && e.Actor == acting.Active
		}) {
		t.Fatalf("guest journal missed shared committed action: %+v", journal)
	}
	lateMCP := connectRulerMCP(t, ctx, config.Socket, visitor)
	var lateScope world.Scope
	callRulerMCP(t, ctx, lateMCP, "start_session", map[string]any{"ruler_id": late.ID}, &lateScope, false)
	callRulerMCP(t, ctx, lateMCP, "rendezvous_order", map[string]any{
		"session_id": lateScope.SessionID, "command_id": "late", "action": "accept",
		"invitation_id": later.ID, "expected_revision": later.Revision,
	}, nil, true)
	sqlite, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlite.Close()
	rows, err := sqlite.Query("SELECT member FROM expedition_roster WHERE world_id=? AND leader=? ORDER BY position", config.WorldID, leader.RulerID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var roster []string
	for rows.Next() {
		var member string
		if err := rows.Scan(&member); err != nil {
			t.Fatal(err)
		}
		roster = append(roster, member)
	}
	if err := rows.Err(); err != nil || !slices.Equal(roster, []string{leader.RulerID, guest.ID}) {
		t.Fatalf("frozen roster = %+v, %v", roster, err)
	}
}
