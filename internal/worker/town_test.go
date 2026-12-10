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
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestTownFundingCompetesForTheLastTimberFromInsideWestgate(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	stop()
	configureTradeFixture(t, config, now.Add(-10*town.Day).Add(town.Day),
		[]tradeFixtureTown{{ref: ref, home: travel.Home, stores: town.Goods{Grain: 12, Timber: 8, Stone: 8, Gold: 120}, reserves: town.Goods{Grain: 2}}})
	client, stop, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, ref)
	_, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "enter-westgate", Approach: expedition.ApproachGallery, UseCompany: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	view := getTown(t, ctx, client, scope)
	if view.State.Stores.Timber != 8 || view.Purse != company.Purse ||
		view.State.Stores.Gold != 120 || view.Estimates.Gold != 8 || view.Estimates.Grain != 1 {
		t.Fatalf("the opening treasury and company purse are wrong: %+v", view)
	}

	type reply struct {
		order   world.TownOrder
		receipt world.TownReceipt
		err     error
	}
	results := make(chan reply, 2)
	for _, project := range []string{"infirmary", "barracks"} {
		order := world.TownOrder{Scope: scope, CommandID: "fund-" + project, Revision: view.State.Revision,
			Directive: "fund", Project: project}
		go func() {
			receipt, err := client.OrderTown(ctx, order)
			results <- reply{order: order, receipt: receipt, err: err}
		}()
	}
	var winning reply
	var misses []world.TownOrder
	for range 2 {
		got := <-results
		if got.err == nil {
			winning = got
			continue
		}
		checkRemoteError(t, got.err, "town_order_unavailable")
		misses = append(misses, got.order)
	}
	if len(misses) != 1 || winning.receipt.View.State.Stores.Timber != 0 ||
		winning.receipt.View.Purse != company.Purse || len(winning.receipt.View.State.Queue) != 1 {
		t.Fatalf("the last timber was not reserved by exactly one project: %+v", winning)
	}
	loser := misses[0]
	loser.Revision = winning.receipt.View.State.Revision
	_, err = client.OrderTown(ctx, loser)
	checkRemoteError(t, err, "town_order_unavailable")

	replayed, err := client.OrderTown(ctx, winning.order)
	if err != nil || !reflect.DeepEqual(replayed, winning.receipt) {
		t.Fatalf("project funding replay = %+v, %v", replayed, err)
	}
	stop()
	clock.Store(now.Add(2 * town.Day).UnixNano())
	freshClient, _, freshCtx := runTimedWorld(t, config)
	fresh, err := freshClient.StartSession(freshCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	after := getTown(t, freshCtx, freshClient, fresh)
	rebuilt, err := freshClient.Founder(freshCtx, fresh)
	if err != nil || !slices.Contains(rebuilt.Town.Services, winning.order.Project) ||
		!slices.Contains(after.State.Completed, winning.order.Project) || len(after.State.Queue) != 0 ||
		after.Purse != company.Purse || after.State.Stores.Grain != view.State.Stores.Grain+2 {
		t.Fatalf("offline work did not finish exactly once: %+v, %+v, %v", after, rebuilt.Town, err)
	}
}

func TestTownPrioritizesPaidWorkWithoutInterruptingActiveConstruction(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	stop()
	starting := town.Goods{Grain: 40, Timber: 30, Stone: 30, Gold: 240}
	reserves := town.Goods{Grain: 2, Timber: 4, Stone: 4, Gold: 20}
	configureTradeFixture(t, config, now.Add(-10*town.Day).Add(town.Day),
		[]tradeFixtureTown{{ref: ref, home: travel.Home, stores: starting, reserves: reserves}})
	client, stop, ctx = runTimedWorld(t, config)
	scope = resumeTradeRuler(t, ctx, client, ref)
	view := getTown(t, ctx, client, scope)
	for _, name := range []string{"infirmary", "barracks", "timber-landing"} {
		receipt, err := client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "fund-" + name,
			Revision: view.State.Revision, Directive: "fund", Project: name})
		if err != nil {
			t.Fatal(err)
		}
		view = receipt.View
	}
	clock.Store(now.Add(town.Day).UnixNano())
	before := getTown(t, ctx, client, scope)
	if len(before.State.Queue) != 3 || before.State.Queue[0].WorkLeft != town.WorkPerDay {
		t.Fatalf("fixture requires partly completed active work and two paid jobs: %+v", before.State.Queue)
	}
	order := world.TownOrder{Scope: scope, CommandID: "promote-landing", Revision: before.State.Revision,
		Directive: "prioritize", Project: "timber-landing"}
	shifted, err := client.OrderTown(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	state := shifted.View.State
	want := []town.FundedProject{before.State.Queue[0], before.State.Queue[2], before.State.Queue[1]}
	if !reflect.DeepEqual(state.Queue, want) || state.Stores != before.State.Stores || state.Reserves != reserves ||
		!state.NextWork.Equal(before.State.NextWork) || state.Revision != before.State.Revision+1 {
		t.Fatalf("priority altered paid work or balance: %+v", state)
	}
	if replay, err := client.OrderTown(ctx, order); err != nil || !reflect.DeepEqual(replay, shifted) {
		t.Fatalf("priority command was not idempotent: %+v, %v", replay, err)
	}
	order.CommandID, order.Project = "stale-priority", "barracks"
	_, err = client.OrderTown(ctx, order)
	checkRemoteError(t, err, "town_order_unavailable")
	order.Revision, order.Project = state.Revision, "infirmary"
	_, err = client.OrderTown(ctx, order)
	checkRemoteError(t, err, "town_order_unavailable")
	clock.Store(now.Add(3 * town.Day).UnixNano())
	completed := getTown(t, ctx, client, scope)
	if !slices.Equal(completed.State.Completed, []string{"infirmary", "timber-landing"}) ||
		len(completed.State.Queue) != 1 || completed.State.Queue[0] != before.State.Queue[1] {
		t.Fatalf("worker did not complete work in the prioritized order: %+v", completed.State)
	}
}

func TestTownGovernorPreservesReservesAndMailsShortageAtRollover(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "governor-board", PlayerID: 36, World: config.WorldID, Grant: "town-agent", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Governorwatch")
	allowBBS := false
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
		MailEntry: &world.MailEntryOptions{BoardID: caller.BoardID, PlayerID: caller.PlayerID, CopyToBBS: &allowBBS}}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	view := getTown(t, ctx, client, scope)
	reserve := town.Goods{Grain: 2, Timber: 12}
	set, err := client.OrderTown(ctx, world.TownOrder{Scope: scope, CommandID: "set-reserves", Revision: view.State.Revision,
		Directive: "reserves", Reserves: reserve})
	if err != nil {
		t.Fatal(err)
	}
	conn := connectRulerMCP(t, ctx, config.Socket, caller)
	var mcpScope world.Scope
	callRulerMCP(t, ctx, conn, "start_session", map[string]any{"ruler_id": ruler.ID, "copy_to_bbs": false}, &mcpScope, false)
	var standing world.TownReceipt
	callRulerMCP(t, ctx, conn, "town_order", map[string]any{"session_id": mcpScope.SessionID, "command_id": "governor-barracks",
		"expected_revision": set.View.State.Revision, "directive": "standing_order", "project": "barracks"}, &standing, false)
	if standing.View.State.Standing != "barracks" {
		t.Fatal("MCP standing order was not saved")
	}
	clock.Store(now.Add(town.Day).UnixNano())
	callRulerMCP(t, ctx, conn, "start_session", map[string]any{"ruler_id": ruler.ID}, &mcpScope, false)
	var waiting world.TownView
	callRulerMCP(t, ctx, conn, "inspect_town", map[string]any{"session_id": mcpScope.SessionID}, &waiting, false)
	if waiting.State.Reserves != reserve || len(waiting.State.Queue) != 0 || waiting.State.Waiting == "" {
		t.Fatalf("the governor spent the protected timber: %+v", waiting.State)
	}
	callRulerMCP(t, ctx, conn, "end_session", map[string]any{"session_id": mcpScope.SessionID}, nil, false)
	stop()

	storage, err := openStore(t.Context(), config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	err = func() error {
		defer storage.db.Close()
		tx, err := storage.db.BeginTx(t.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		key := founder.Key{WorldID: config.WorldID, RulerID: ruler.ID}
		state, err := loadTown(t.Context(), tx, key)
		if err != nil {
			return err
		}
		state.Households, state.Citizens, state.Stores.Grain, state.Fractions.Grain = 19, 12, 0, 0
		if err := saveTown(t.Context(), tx, key, state); err != nil {
			return err
		}
		return tx.Commit()
	}()
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(2 * town.Day).UnixNano())
	newClient, _, newCtx := runTimedWorld(t, config)
	fresh, err := newClient.StartSession(newCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	shortage := getTown(t, newCtx, newClient, fresh)
	if !shortage.State.Shortage || len(shortage.State.Queue) != 0 || shortage.State.Stores.Grain != 0 {
		t.Fatalf("the governor did not suspend work after food ran out: %+v", shortage.State)
	}
	assertTownNoticeCount(t, newCtx, newClient, fresh, 0)
	clock.Store(instant("2026-12-12T07:00:00Z").UnixNano())
	if _, err := newClient.Town(newCtx, fresh); err != nil {
		t.Fatal(err)
	}
	assertTownNoticeCount(t, newCtx, newClient, fresh, 1)
	clock.Store(now.Add(5 * town.Day).UnixNano())
	if _, err := newClient.Town(newCtx, fresh); err != nil {
		t.Fatal(err)
	}
	assertTownNoticeCount(t, newCtx, newClient, fresh, 1)
}

func TestTownLedgerUpgradeKeepsConfirmedRosterAndSeedsOnce(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	stop()
	raw, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec("DELETE FROM town_economies")
	_ = raw.Close()
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(town.Day).UnixNano())
	newClient, _, newCtx := runTimedWorld(t, config)
	fresh, err := newClient.StartSession(newCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	view := getTown(t, newCtx, newClient, fresh)
	if view.State.ID != company.Town.ID || view.Purse != company.Purse || view.State.Stores.Grain != 13 {
		t.Fatalf("the existing town did not receive its offline production: %+v", view)
	}
	if again := getTown(t, newCtx, newClient, fresh); !reflect.DeepEqual(again, view) {
		t.Fatalf("reopening the ledger repeated goods: %+v", again)
	}
}

func getTown(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.TownView {
	t.Helper()
	view, err := client.Town(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func assertTownNoticeCount(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, want int) {
	t.Helper()
	page, err := client.ListMail(ctx, scope, 0, 25)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for _, notice := range page.Notices {
		if notice.Subject == "Grain shortage" && notice.CopyState == world.InGameOnly {
			count++
		}
	}
	if count != want {
		t.Fatalf("grain notices = %d, want %d; %+v", count, want, page)
	}
}
