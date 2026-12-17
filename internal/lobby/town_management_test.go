package lobby

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestDungeonTownOrderFundsInfirmaryAndResumesTheSameSquare(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	original, err := client.Town(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	homeChest, err := client.TownChest(ctx, scope)
	if err != nil || !homeChest.Allowed {
		t.Fatalf("home chest is unavailable at the town: %+v, %v", homeChest, err)
	}
	travel, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	player, err := client.Snapshot(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.SpendMovement(ctx, world.SpendMovement{
		Scope: scope, CommandID: "spend-before-entry", ExpectedRevision: player.Revision, Amount: player.RemainingMovement - travel.ThresholdCost,
	})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "sample-at-gallery", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	point := expedition.Point{X: 12, Y: 3}
	moved, err := client.OrderWestgate(ctx, world.WestgateOrder{
		Scope: scope, CommandID: "gallery-step", Revision: entry.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Move, Actor: entry.Scene.Active, At: point},
	})
	if err != nil || moved.Scene.Remaining != 0 {
		t.Fatalf("a moved party with zero movement is required: remaining %d, %v", moved.Scene.Remaining, err)
	}
	endActorTestSession(t, ctx, client, scope)

	terminal := openTerminal(t, client)
	output := terminal.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, terminal, &output)
	press("P", "Your rulers")
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Resume play")
	press("\r", "[T Town]")
	press("\x1b[C", "13,3  boards / Move 1 AP")
	press("T", "Fund a project")
	press("H", "Home reserve at")
	press("B", "Fund a project")
	press("F", "Temple infirmary")
	quote := press("1", "Fund from town stores")
	if !strings.Contains(quote, "8 timber") || !strings.Contains(quote, "6 stone") ||
		!strings.Contains(quote, "80 gold") || !strings.Contains(quote, "Estimated completion") {
		t.Fatalf("incomplete infirmary quote: %q", quote)
	}
	press("F", "Reserved 0 grain")
	press("Q", "Temple infirmary")
	press("1", "Paid")
	press("B", "Construction queue")
	press("B", "Fund a project")
	press("S", "Clear standing order")
	press("2", "Standing order  barracks")
	press("V", "Routes and caravans")
	press("B", "Fund a project")
	press("C", "Visit a town whose controller grants your company chest access.")
	press("B", "Fund a project")
	press("T", "travel to your home temple")
	press("B", "Fund a project")
	press("B", "13,3  boards / Move 1 AP")
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, terminal, press)

	scope = reconnectActorTestRuler(t, ctx, client, scope)
	after, err := client.Town(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	cost := town.Goods{
		Grain: original.State.Stores.Grain - after.State.Stores.Grain, Timber: original.State.Stores.Timber - after.State.Stores.Timber,
		Stone: original.State.Stores.Stone - after.State.Stores.Stone, Gold: original.State.Stores.Gold - after.State.Stores.Gold,
	}
	if cost != (town.Goods{Timber: 8, Stone: 6, Gold: 80}) || after.Purse != original.Purse ||
		len(after.State.Queue) != 1 || after.State.Queue[0].Project.Cost != cost || after.State.Standing != "barracks" {
		t.Fatalf("town ledger did not charge the quoted materials once: %+v, %+v", cost, after)
	}
	scene, err := client.Westgate(ctx, scope)
	if err != nil || !reflect.DeepEqual(scene, moved.Scene) {
		t.Fatalf("town management changed the expedition: actor %+v, AP %d, revision %d, %v",
			scene.Active, scene.Remaining, scene.Revision, err)
	}
	_, err = client.OrderChest(ctx, world.ChestOrder{
		Scope: scope, CommandID: "remote-transfer", Action: "withdraw", Origin: homeChest.Origin, At: homeChest.At,
		Revision: homeChest.Revision, ItemID: "gift",
	})
	var remote *world.RemoteError
	if !errors.As(err, &remote) || !strings.Contains(remote.Message, "visit") {
		t.Fatalf("the town chest did not enforce physical arrival: %v", err)
	}
}

func TestWagonRouteStatusExplainsPausedCrossing(t *testing.T) {
	wagon := world.TradeWagon{
		Wagon: caravan.Wagon{At: travel.Hex{Q: 2}, Battle: "crossing-fight", PausedLeg: 11 * time.Minute},
		ETA:   time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
	}
	status := wagonRouteStatus(marketpack.MustBuiltin(), world.TradeView{}, wagon)
	if !strings.Contains(status, "Caught in a fight at River bend") ||
		!strings.Contains(status, "11m0s left on this leg") || strings.Contains(status, "Arrives") {
		t.Fatalf("misleading date for a paused wagon: %q", status)
	}
}
