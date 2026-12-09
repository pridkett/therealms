package worker

import (
	"context"
	"reflect"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestFounderWorkerRestartsAndScopesReceipts(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "founder-owner"}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "founder-1", Name: "Westgate Keeper"})
	if err != nil {
		t.Fatal(err)
	}
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if empty, err := client.Founder(ctx, scope); err != nil || empty.Revision != 0 {
		t.Fatalf("new founder state = %+v, %v", empty, err)
	}

	order := world.FounderOrder{Scope: scope, CommandID: "choose-westgate", Revision: 0,
		Order: founder.Command{Kind: founder.ChooseTown, TownID: "westgate-ford"}}
	initial, err := client.OrderFounder(ctx, order)
	if err != nil || initial.State.Revision != 1 || initial.State.Town.ID != "westgate-ford" {
		t.Fatalf("choose town = %+v, %v", initial, err)
	}
	draft := founderOrder(t, ctx, client, scope, 1, "begin-fighter", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	stale := world.FounderOrder{Scope: scope, CommandID: "stale", Revision: 1,
		Order: founder.Command{Kind: founder.CancelDraft}}
	_, err = client.OrderFounder(ctx, stale)
	checkRemoteError(t, err, "founder_revision")
	stolen := scope
	stolen.OwnerID = "foreign-owner"
	_, err = client.Founder(ctx, stolen)
	checkRemoteError(t, err, "wrong_owner")
	stop()

	restarted, _, restartCtx := runTimedWorld(t, config)
	fresh, err := restarted.StartSession(restartCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	_, err = restarted.Founder(restartCtx, scope)
	checkRemoteError(t, err, "invalid_session")
	resumed, err := restarted.Founder(restartCtx, fresh)
	if err != nil || !reflect.DeepEqual(resumed, draft) || resumed.Pending == nil {
		t.Fatalf("resumed founder draft = %+v, %v", resumed, err)
	}
	order.Scope = fresh
	replayed, err := restarted.OrderFounder(restartCtx, order)
	if err != nil || !reflect.DeepEqual(replayed, initial) {
		t.Fatalf("replayed founder receipt = %+v, %v", replayed, err)
	}
	order.Order.TownID = "stoneford-rise"
	_, err = restarted.OrderFounder(restartCtx, order)
	checkRemoteError(t, err, "command_id_conflict")
	saved := founderOrder(t, restartCtx, restarted, fresh, resumed.Revision, "save-fighter", founder.Command{Kind: founder.SaveHero})
	confirmed := founderOrder(t, restartCtx, restarted, fresh, saved.Revision, "confirm-party", founder.Command{Kind: founder.Confirm})
	if !confirmed.Confirmed || confirmed.Heroes[0].Sheet().Aim != 5 {
		t.Fatalf("confirmed founder = %+v", confirmed)
	}
}

func founderOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, revision int64,
	id string, order founder.Command) world.FounderState {
	t.Helper()
	receipt, err := client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: id, Revision: revision, Order: order})
	if err != nil {
		t.Fatal(err)
	}
	return receipt.State
}
