package worker

import (
	"sync"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func TestRealmControllerLeaseAndSavedPlay(t *testing.T) {
	now := instant("2026-12-10T06:50:00Z")
	config, clock := timedConfig(t, now)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "helper", Play: true}
	owner := mcpOwner(caller)
	first := createTestRuler(t, ctx, client, owner, "Mara")
	second := createTestRuler(t, ctx, client, owner, "Isha")
	ref := func(ruler string) world.RulerRef {
		return world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler, PresenceLease: true}
	}

	type attempt struct {
		start world.SessionStart
		err   error
	}
	results := make(chan attempt, 2)
	var group sync.WaitGroup
	for _, id := range []string{first.ID, second.ID} {
		group.Go(func() {
			start, err := client.OpenSession(ctx, ref(id))
			results <- attempt{start, err}
		})
	}
	group.Wait()
	close(results)
	var initial world.Scope
	for result := range results {
		if result.err == nil {
			initial = result.start.Scope
		} else {
			checkRemoteError(t, result.err, "active_terminal")
		}
	}
	if initial.SessionID == "" {
		t.Fatal("neither terminal acquired the world controller")
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": first.ID}, nil, true)

	otherConfig := testConfig(t)
	otherConfig.WorldID = "another-realm"
	otherClient, _, otherCtx := runTimedWorld(t, otherConfig)
	otherOwner := world.OwnerRef{WorldID: otherConfig.WorldID, OwnerID: owner.OwnerID}
	otherRuler := createTestRuler(t, otherCtx, otherClient, otherOwner, "Keeper")
	otherCaller := caller
	otherCaller.World = otherOwner.WorldID
	otherAgent := connectRulerMCP(t, otherCtx, otherConfig.Socket, otherCaller)
	var otherScope world.Scope
	callRulerMCP(t, otherCtx, otherAgent, "start_session", map[string]any{"ruler_id": otherRuler.ID}, &otherScope, false)

	if err := client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: initial, View: world.ViewOverland}); err != nil {
		t.Fatal(err)
	}
	assertActivity := func(controller string, overland, interrupted bool) {
		t.Helper()
		page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner, Limit: 1})
		if err != nil || page.Activity == nil || page.Activity.Controller != controller ||
			page.Activity.Overland != overland || page.Activity.Interrupted != interrupted ||
			!page.Activity.LastConnected.Equal(now) {
			t.Fatalf("realm activity = %+v, %v", page.Activity, err)
		}
	}
	assertActivity(world.TerminalController, true, false)
	clock.Add(int64(battlePresenceTimeout))
	assertActivity("", true, true)
	_, err := client.Snapshot(ctx, initial)
	checkRemoteError(t, err, "invalid_session")
	rejoined, err := client.OpenSession(ctx, ref(initial.RulerID))
	if err != nil || rejoined.Resume == nil || !rejoined.Resume.Interrupted || rejoined.Resume.View != world.ViewOverland {
		t.Fatalf("rejoin = %+v, %v", rejoined, err)
	}
	if err := client.LeaveSession(ctx, world.SessionExit{Scope: rejoined.Scope, Interrupted: true}); err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(11 * time.Minute).UnixNano())
	newDay, err := client.OpenSession(ctx, ref(initial.RulerID))
	if err != nil || newDay.Resume != nil || newDay.BoardDay == initial.BoardDay {
		t.Fatalf("new board day = %+v, %v", newDay, err)
	}
}
