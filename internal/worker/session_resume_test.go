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

func TestTerminalConnectionDropReleasesWorldWithoutWaitingForExpiry(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-10T06:50:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "terminal-owner"}
	ruler := createTestRuler(t, ctx, client, owner, "Mara")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	start, presence, err := client.OpenTerminalSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = presence.Close() })
	if err := client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: start.Scope, View: world.ViewOverland}); err != nil {
		t.Fatal(err)
	}
	_, err = client.OpenSession(ctx, ref)
	checkRemoteError(t, err, "active_terminal")

	// Closing the underlying connection simulates a process killed before
	// it can send an end request. The frozen clock rules out lease expiry.
	_ = presence.Close()
	deadline := time.After(2 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		restored, connection, err := client.OpenTerminalSession(ctx, ref)
		if err == nil {
			defer connection.Close()
			if restored.Resume == nil || !restored.Resume.Interrupted || restored.Resume.View != world.ViewOverland {
				t.Fatalf("rejoined without saved overland state: %+v", restored.Resume)
			}
			if err := client.EndSession(ctx, restored.Scope); err != nil {
				t.Fatal(err)
			}
			break
		}
		checkRemoteError(t, err, "active_terminal")
		select {
		case <-deadline:
			t.Fatal("the terminal controller remained active after closing its live connection")
		case <-ticker.C:
		}
	}
	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil || page.Activity == nil || page.Activity.Interrupted || page.Activity.Controller != "" {
		t.Fatalf("a normal end was recorded as interrupted: %+v, %v", page.Activity, err)
	}
}
