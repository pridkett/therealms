package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWestgateSiteKeepsFirstClaimsAndResetsOnce(t *testing.T) {
	start := instant("2026-12-09T09:00:00Z")
	config, clock := timedConfig(t, start)
	client, stop, ctx := runTimedWorld(t, config)
	ownerA := world.OwnerRef{WorldID: config.WorldID, OwnerID: "first-owner"}
	ownerB := world.OwnerRef{WorldID: config.WorldID, OwnerID: "second-owner"}
	for _, owner := range []world.OwnerRef{ownerA, ownerB} {
		createTestRuler(t, ctx, client, owner, owner.OwnerID)
	}
	open := func(owner world.OwnerRef) world.Scope {
		t.Helper()
		scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID})
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	first, second := open(ownerA), open(ownerB)
	for _, scope := range []world.Scope{first, second} {
		_, err := client.StartWestgate(ctx, world.WestgateStart{
			Scope: scope, CommandID: "first-visit", Approach: expedition.ApproachGallery, PartySize: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		// Put the actual encounter participants beside the locker and the slinger.
		// Commands still run the ordinary engine and authoritative worker transaction.
		stageWestgate(t, ctx, config.Database, scope, expedition.Point{X: 14, Y: 8})
	}
	old, err := client.Westgate(ctx, second)
	if err != nil || !slices.ContainsFunc(old.Actions, func(a expedition.Command) bool { return a.Kind == expedition.OpenLocker }) {
		t.Fatalf("second party has no initial opportunity to open the locker: %v", err)
	}
	order := func(scope world.Scope, id string, kind expedition.Action) world.WestgateReceipt {
		t.Helper()
		scene, err := client.Westgate(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(scene.Actions, func(c expedition.Command) bool { return c.Kind == kind })
		if i < 0 {
			t.Fatalf("no legal %s at revision %d", kind, scene.Revision)
		}
		receipt, err := client.OrderWestgate(ctx, world.WestgateOrder{
			Scope: scope, CommandID: id, Revision: scene.Revision, SiteRevision: &scene.SiteRevision, Order: scene.Actions[i],
		})
		if err != nil {
			t.Fatalf("failed %s at revision %d: %v", kind, scene.Revision, err)
		}
		return receipt
	}

	clock.Store(start.Add(6 * 24 * time.Hour).UnixNano())
	opened := order(first, "locker", expedition.OpenLocker)
	if !opened.Scene.LockerOpened {
		t.Fatal("locker was not opened")
	}
	_, err = client.OrderWestgate(ctx, world.WestgateOrder{
		Scope: second, CommandID: "competing-locker", Revision: old.Revision, SiteRevision: &old.SiteRevision,
		Order: expedition.Command{Kind: expedition.OpenLocker, Target: expedition.LockerID},
	})
	checkRemoteError(t, err, "westgate_revision")
	clock.Store(start.Add(12 * 24 * time.Hour).UnixNano())
	order(first, "last-hit", expedition.Attack)
	clock.Store(start.Add(14 * 24 * time.Hour).UnixNano())
	order(second, "other-last-hit", expedition.Attack)
	whileActive, err := client.WestgateSiteStatus(ctx, first)
	if err != nil || !whileActive.LockerOpened || whileActive.Cycle != 1 || len(whileActive.Property) != 2 ||
		whileActive.LastAction == nil || !whileActive.LastAction.Equal(start.Add(14*24*time.Hour)) {
		t.Fatalf("active site did not keep both claims after two weeks: %+v, %v", whileActive, err)
	}
	other, err := client.WestgateSiteStatus(ctx, second)
	if err != nil || !other.LockerOpened || len(other.Property) != 0 {
		t.Fatalf("contending ruler claimed another hero’s equipment: %+v, %v", other, err)
	}

	for _, scope := range []world.Scope{first, second} {
		stageWestgate(t, ctx, config.Database, scope, expedition.Point{X: 2, Y: 7})
		order(scope, "withdraw", expedition.Retreat)
	}
	policy, err := client.SetDungeonIdle(ctx, world.DungeonSettings{WorldID: config.WorldID, IdleDays: 5})
	if err != nil || policy.IdleDays != 5 {
		t.Fatalf("dungeon settings = %+v, %v", policy, err)
	}
	recovered, err := client.WestgateSiteStatus(ctx, first)
	if err != nil || len(recovered.Property) != 2 || recovered.ResetAfter == nil ||
		!recovered.Property[0].Recovered || !recovered.Property[1].Recovered ||
		!recovered.ResetAfter.Equal(start.Add(19*24*time.Hour)) {
		t.Fatalf("departing gear was not committed: %+v, %v", recovered, err)
	}

	stop()
	clock.Store(recovered.ResetAfter.Add(time.Second).UnixNano())
	client, _, ctx = runTimedWorld(t, config)
	first = open(ownerA)
	reset, err := client.WestgateSiteStatus(ctx, first)
	if err != nil || reset.Cycle != 2 || reset.LockerOpened || reset.ResetAfter != nil ||
		!reflect.DeepEqual(reset.Property, recovered.Property) {
		t.Fatalf("reset changed carried gear or kept an opened locker: %+v, %v", reset, err)
	}
	clock.Store(recovered.ResetAfter.Add(8 * 24 * time.Hour).UnixNano())
	first = open(ownerA)
	again, err := client.WestgateSiteStatus(ctx, first)
	if err != nil || !reflect.DeepEqual(reset, again) {
		t.Fatalf("same idle cycle reset twice: %+v, %v", again, err)
	}
	visit, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: first, CommandID: "after-reset", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil || visit.Scene.LockerOpened || visit.Scene.Result != nil || visit.Scene.Remaining != 95 {
		t.Fatalf("new entry after reset = %+v, %v", visit, err)
	}
}

func stageWestgate(t *testing.T, ctx context.Context, database string, scope world.Scope, at expedition.Point) {
	t.Helper()
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw []byte
	if err := db.QueryRowContext(ctx, "SELECT state FROM westgate_encounters WHERE world_id=? AND ruler_id=?",
		scope.WorldID, scope.RulerID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var state expedition.State
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	for i := range state.Actors {
		actor := &state.Actors[i]
		switch actor.ID {
		case "fighter":
			actor.At, actor.AP = at, 8
			state.Active = actor.ID
		case "reed-slinger":
			if at.X == 14 {
				actor.At, actor.HP, actor.Defense = expedition.Point{X: 13, Y: 7}, 1, 1
			}
		case "mooring-drake":
			actor.HP = 0
		}
	}
	state.Seed = 26
	_, err = db.ExecContext(ctx, "UPDATE westgate_encounters SET state=? WHERE world_id=? AND ruler_id=?",
		encodeFixture(t, state), scope.WorldID, scope.RulerID)
	if err != nil {
		t.Fatal(fmt.Errorf("prepare encounter coordinates: %w", err))
	}
}
