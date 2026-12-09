package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestRecoveredHookKeepsCustodyAndPersonalPointsAcrossSaveAndReplay(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "hook-owner"}
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", 2)
	stop()
	seedInstruction(t, config, scope, founder.Fighter, 1)
	client, stop, ctx = runTimedWorld(t, config)
	scope = instructionSession(t, ctx, client, owner, ruler.ID)
	for level := 2; level <= 4; level++ {
		guild := readInstruction(t, ctx, client, scope)
		req := instructionCommand(scope, guild, fmt.Sprintf("learn-%d", level), "train", "")
		if _, err := client.OrderInstruction(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	initial := readEquipmentView(t, ctx, client, scope)
	if initial.Members[0].Points != 3 || initial.Members[1].Points != 0 {
		t.Fatalf("actual guild training did not earn personal points: %+v", initial.Members)
	}
	walkRecruitment(t, ctx, client, scope, "to-pump", travel.Hex{Q: 1}, travel.Hex{Q: 2}, travel.PumpHouse)
	entry, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scope, CommandID: "hook-hunt", Approach: expedition.ApproachGallery, UseCompany: true})
	if err != nil {
		t.Fatal(err)
	}
	stage := func(at expedition.Point, ap int) {
		editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
			saved, err := loadWestgate(ctx, tx, scope)
			if err != nil {
				return err
			}
			for i := range saved.state.Actors {
				actor := &saved.state.Actors[i]
				if actor.SavedHeroID() == initial.Members[0].Hero.ID {
					actor.At, actor.AP = at, ap
					saved.state.Active = actor.ID
				}
				if actor.Team == expedition.Party && actor.ID != saved.state.Active && actor.SavedHeroID() != initial.Members[0].Hero.ID {
					actor.Escaped = true
				}
				if actor.Team == expedition.Foes {
					actor.HP = 0
				}
			}
			return saved.save(ctx, tx, scope)
		})
	}
	book := func(id string, kind expedition.Action, target string, rev int64) world.WestgateReceipt {
		t.Helper()
		result, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: scope, CommandID: id, Revision: rev,
			Order: expedition.Command{Kind: kind, Target: target}})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	stage(expedition.Point{X: 14, Y: 8}, 8)
	opened := book("open-locker", expedition.OpenLocker, expedition.LockerID, entry.Scene.Revision)
	if got := readEquipmentView(t, ctx, client, scope); !got.Afield || len(got.Items) != 0 {
		t.Fatalf("pending locker property became usable before escape: %+v", got)
	}
	stage(expedition.Point{X: 11, Y: 2}, 8)
	result := book("withdraw-hook", expedition.Retreat, "", opened.Scene.Revision)
	if result.Scene.Result == nil || len(result.Scene.Result.Items) != 1 {
		t.Fatalf("the real locker did not award its hook: %+v", result.Scene.Result)
	}
	award := result.Scene.Result.Items[0]
	if award.ID != founder.MillwrightHook || award.Instance == "" {
		t.Fatalf("hook award lacks a persistent identity: %+v", award)
	}
	walkRecruitment(t, ctx, client, scope, "to-workshop", travel.Hex{Q: 2}, travel.Hex{Q: 1}, travel.Hex{})
	view := readEquipmentView(t, ctx, client, scope)
	if view.Workshop == "" || len(view.Items) != 1 || view.Items[0].ID != award.Instance ||
		view.Items[0].Seed != award.Seed || len(view.Items[0].Spec.Choices) != 2 {
		t.Fatalf("workshop did not expose both choices on the actual hook: %+v", view)
	}
	makeOrder := func(id, action, hero, choice string) world.EquipmentOrder {
		return world.EquipmentOrder{Scope: scope, CommandID: id, Action: action, HeroID: hero, Choice: choice,
			Revision: view.Revision, ItemID: view.Items[0].ID, ItemRevision: view.Items[0].Revision}
	}
	order := func(req world.EquipmentOrder) world.EquipmentReceipt {
		t.Helper()
		receipt, err := client.OrderEquipment(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		view = receipt.View
		return receipt
	}
	investor, borrower := view.Members[0].Hero.ID, view.Members[1].Hero.ID
	order(makeOrder("ready-hook", "ready", investor, ""))
	baseline := view.Members[0].Hero.Sheet()
	if baseline.AttackRange != 2 || !view.Items[0].Readied {
		t.Fatalf("equipped hook did not take on its tactical reach: %+v", view)
	}
	order(makeOrder("first-socket", "enchant", investor, "true-line"))
	second := makeOrder("second-socket", "enchant", investor, "true-line")
	receipt := order(second)
	if view.Members[0].Points != 0 || view.Members[0].Hero.Sheet().Aim != baseline.Aim+2 {
		t.Fatalf("the two ranks did not cost three points and add two aim: %+v", view)
	}
	if replay, err := client.OrderEquipment(ctx, second); err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("enchantment replay changed its original result: %+v, %v", replay, err)
	}
	order(makeOrder("lend-hook", "lend", borrower, ""))
	if view.Members[0].Hero.Readied != nil || view.Items[0].Holder != borrower || view.Items[0].Investor != investor ||
		view.Items[0].Owner != ruler.ID || view.Members[0].Points != 0 {
		t.Fatalf("lending did not preserve ownership and investment: %+v", view)
	}
	order(makeOrder("borrower-ready", "ready", borrower, ""))
	if gear := view.Members[1].Hero.Readied; gear == nil || gear.Aim != 0 || gear.Instance != award.Instance {
		t.Fatalf("another wearer activated a personal enchantment: %+v", gear)
	}
	stop()
	client, _, ctx = runTimedWorld(t, config)
	scope = instructionSession(t, ctx, client, owner, ruler.ID)
	view = readEquipmentView(t, ctx, client, scope)
	salvage := makeOrder("salvage-hook", "salvage", "", "")
	done := order(salvage)
	if len(view.Items) != 0 || view.Members[0].Points != 3 || view.Members[1].Points != 0 || view.Members[1].Hero.Readied != nil ||
		slices.ContainsFunc(view.Members[1].Hero.Gear.Pack, func(item founder.Item) bool { return item.ID == founder.MillwrightHook }) {
		t.Fatalf("destruction did not release the original investment and remove the item: %+v", view)
	}
	if replay, err := client.OrderEquipment(ctx, salvage); err != nil || !reflect.DeepEqual(replay, done) {
		t.Fatalf("salvage replay issued extra points or a changed receipt: %+v, %v", replay, err)
	}
}

func readEquipmentView(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.EquipmentView {
	t.Helper()
	view, err := client.Equipment(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
