package worker

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestTownChestCommitsOneWithdrawalAndRechecksRevokedPacts(t *testing.T) {
	cfg := testConfig(t)
	client, stop, ctx := runTimedWorld(t, cfg)
	hostOwner := world.OwnerRef{WorldID: cfg.WorldID, OwnerID: "host-owner"}
	host, hostScope := foundRecruitTown(t, ctx, client, hostOwner, "Mara", "westgate-ford", 1)
	leadOwner := world.OwnerRef{WorldID: cfg.WorldID, OwnerID: "lead-visitor"}
	lead, leadScope := foundRecruitTown(t, ctx, client, leadOwner, "Asha", "stoneford-rise", 1)
	guestOwner := world.OwnerRef{WorldID: cfg.WorldID, OwnerID: "guest-visitor"}
	guest := createTestRuler(t, ctx, client, guestOwner, "Brin")
	guestScope := instructionSession(t, ctx, client, guestOwner, guest.ID)
	survey, err := client.SurveyFrontier(ctx, guestScope)
	if err != nil || len(survey.Sites) == 0 {
		t.Fatalf("survey for third ruler = %+v, %v", survey, err)
	}
	company := founderOrder(t, ctx, client, guestScope, 0, "choose-town", founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID})
	company = founderOrder(t, ctx, client, guestScope, company.Revision, "draft", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	company = founderOrder(t, ctx, client, guestScope, company.Revision, "save", founder.Command{Kind: founder.SaveHero})
	founderOrder(t, ctx, client, guestScope, company.Revision, "confirm", founder.Command{Kind: founder.Confirm})
	visitScope := []world.Scope{leadScope, guestScope}
	pacts := make([]world.Pact, 2)
	for i, scope := range visitScope {
		pact, err := client.OrderPact(ctx, world.PactCommand{Scope: scope, CommandID: "offer-chest", Action: "offer", Target: host.ID, Chest: true})
		if err != nil {
			t.Fatal(err)
		}
		answered, err := client.OrderPact(ctx, world.PactCommand{Scope: hostScope, CommandID: "accept-" + scope.RulerID, Action: "accept",
			PactID: pact.Pact.ID, Revision: pact.Pact.Revision})
		if err != nil {
			t.Fatal(err)
		}
		pacts[i] = *answered.Pact
		if here := readTownChest(t, ctx, client, scope); here.Controller == nil || here.Controller.ID == host.ID {
			t.Fatalf("a remote party reached the other town's chest: %+v", here)
		}
	}
	stop()
	editCampFixture(t, cfg, func(ctx context.Context, tx *sql.Tx) error {
		company, err := founder.Load(ctx, tx, founderRuler(hostScope))
		if err != nil {
			return err
		}
		hero := company.Heroes[0]
		actor := expedition.Actor{ID: hero.ID, Founder: &expedition.FounderLoadout{}}
		for _, id := range []string{founder.MillwrightHook, founder.ReedSling} {
			if err := recoverWestgateEquipment(ctx, tx, hostScope, 1, expedition.Item{ID: id, Holder: hero.ID},
				expedition.State{Actors: []expedition.Actor{actor}}); err != nil {
				return err
			}
			item, err := readEquipment(tx.QueryRowContext(ctx, `SELECT `+equipmentFields+` FROM recovered_equipment WHERE world_id=? AND id=?`,
				hostScope.WorldID, westgateEquipmentID(1, id)))
			if err != nil {
				return err
			}
			addEquipmentPack(&company.Heroes[0], item)
		}
		if _, err := founder.Save(ctx, tx, founderRuler(hostScope), company); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO travel_locations(world_id,ruler_id,q,r,interior,revision) VALUES(?,?,1,0,'',1)`,
			guestScope.WorldID, guestScope.RulerID)
		return err
	})
	client, stop, ctx = runTimedWorld(t, cfg)
	hostScope = instructionSession(t, ctx, client, hostOwner, host.ID)
	leadScope = instructionSession(t, ctx, client, leadOwner, lead.ID)
	guestScope = instructionSession(t, ctx, client, guestOwner, guest.ID)
	walkRecruitment(t, ctx, client, leadScope, "visit-westgate", travel.Hex{R: 3}, travel.Hex{R: 2}, travel.Hex{R: 1}, travel.Hex{})
	walkRecruitment(t, ctx, client, guestScope, "visit-westgate", travel.Hex{})
	read := func(scope world.Scope) world.TownChest {
		t.Helper()
		return readTownChest(t, ctx, client, scope)
	}
	makeOrder := func(scope world.Scope, chest world.TownChest, item world.EquipmentItem, action, id string) world.ChestOrder {
		return world.ChestOrder{Scope: scope, CommandID: id, Action: action, Origin: chest.Origin, At: chest.At, Revision: chest.Revision,
			ItemID: item.ID, ItemRevision: item.Revision, HeroID: chest.Members[0].Hero.ID}
	}
	hostGear := readEquipmentView(t, ctx, client, hostScope)
	if _, err := client.OrderEquipment(ctx, world.EquipmentOrder{Scope: hostScope, CommandID: "ready-gift", Action: "ready",
		Revision: hostGear.Revision, ItemID: hostGear.Items[0].ID, ItemRevision: hostGear.Items[0].Revision,
		HeroID: hostGear.Members[0].Hero.ID}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"deposit-hook", "deposit-sling"} {
		chest := read(hostScope)
		if !chest.Allowed || len(chest.Deposit) == 0 {
			t.Fatalf("host town refused custody: %+v", chest)
		}
		if _, err := client.OrderChest(ctx, makeOrder(hostScope, chest, chest.Deposit[0], "deposit", id)); err != nil {
			t.Fatal(err)
		}
	}
	if equipment := readEquipmentView(t, ctx, client, hostScope); len(equipment.Items) != 0 || equipment.Members[0].Hero.Readied != nil {
		t.Fatalf("deposit left a second copy readied in the company: %+v", equipment)
	}
	left, right := read(leadScope), read(guestScope)
	if !left.Allowed || !right.Allowed || len(left.Stored) != 2 || !reflect.DeepEqual(left.Stored, right.Stored) {
		t.Fatalf("two eligible physical visitors saw different items: %+v vs %+v", left, right)
	}
	type attempt struct {
		order   world.ChestOrder
		receipt world.ChestReceipt
		err     error
	}
	block := make(chan struct{})
	results := make(chan attempt, 2)
	for _, req := range []world.ChestOrder{
		makeOrder(leadScope, left, left.Stored[0].Item, "withdraw", "try-one"),
		makeOrder(guestScope, right, right.Stored[0].Item, "withdraw", "try-two"),
	} {
		go func() {
			<-block
			receipt, err := client.OrderChest(ctx, req)
			results <- attempt{order: req, receipt: receipt, err: err}
		}()
	}
	close(block)
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	if first.err != nil || second.err == nil || first.receipt.Transfer.Withdrawer == nil ||
		first.receipt.Transfer.Withdrawer.ID != first.order.RulerID || first.receipt.Transfer.Item.Owner != first.order.RulerID {
		t.Fatalf("race did not commit one transfer: %+v %+v", first, second)
	}
	checkRemoteError(t, second.err, "chest_item")
	waiting := read(first.order.Scope)
	pact := pacts[0]
	if first.order.RulerID == guest.ID {
		pact = pacts[1]
	}
	if _, err := client.OrderPact(ctx, world.PactCommand{Scope: hostScope, CommandID: "revoke-winner", Action: "end",
		PactID: pact.ID, Revision: pact.Revision}); err != nil {
		t.Fatal(err)
	}
	_, err = client.OrderChest(ctx, makeOrder(first.order.Scope, waiting, waiting.Stored[0].Item, "withdraw", "cached-permission"))
	checkRemoteError(t, err, "chest_access")
	if replay, err := client.OrderChest(ctx, first.order); err != nil || !reflect.DeepEqual(replay, first.receipt) {
		t.Fatalf("original withdrawal receipt did not survive revocation: %+v, %v", replay, err)
	}
	if denied := read(first.order.Scope); denied.Allowed || len(denied.Stored) != 0 || len(denied.Recent) != 0 {
		t.Fatalf("revoked visitor still sees chest contents: %+v", denied)
	}
	stop()
	client, stop, ctx = runTimedWorld(t, cfg)
	hostScope = instructionSession(t, ctx, client, hostOwner, host.ID)
	owner := leadOwner
	if first.order.RulerID == guest.ID {
		owner = guestOwner
	}
	winner := instructionSession(t, ctx, client, owner, first.order.RulerID)
	history := read(hostScope)
	view := readEquipmentView(t, ctx, client, winner)
	if len(history.Stored) != 1 || history.Stored[0].Item.Owner != host.ID || len(history.Recent) != 1 ||
		history.Recent[0].Depositor.ID != host.ID || history.Recent[0].Withdrawer.ID != winner.RulerID ||
		len(view.Items) != 1 || view.Items[0].Owner != winner.RulerID || view.Items[0].ID != first.receipt.Transfer.Item.ID {
		t.Fatalf("restarting did not retain truthful custody: chest=%+v, holder=%+v", history, view)
	}

	stop()
	editCampFixture(t, cfg, func(ctx context.Context, tx *sql.Tx) error {
		return recordOccupation(ctx, tx, cfg.WorldID, host.ID, winner.RulerID, host.ID, "stormed-town", history.At, time.Now())
	})
	client, _, ctx = runTimedWorld(t, cfg)
	hostScope = instructionSession(t, ctx, client, hostOwner, host.ID)
	winner = instructionSession(t, ctx, client, owner, winner.RulerID)
	former := read(hostScope)
	occupied := read(winner)
	if former.Allowed || len(former.Stored) != 0 || !occupied.Allowed || occupied.Controller.ID != winner.RulerID ||
		occupied.At != history.At || occupied.Origin != history.Origin || !reflect.DeepEqual(occupied.Stored, history.Stored) ||
		!reflect.DeepEqual(occupied.Recent, history.Recent) {
		t.Fatalf("occupation must move permission and preserve the chest and its history: former=%+v, controller=%+v", former, occupied)
	}
	req := makeOrder(winner, occupied, occupied.Stored[0].Item, "withdraw", "take-as-controller")
	if secondGift, err := client.OrderChest(ctx, req); err != nil || secondGift.Transfer.Depositor.ID != host.ID ||
		secondGift.Transfer.Withdrawer.ID != winner.RulerID {
		t.Fatalf("new town controller could not retrieve the gift under the original audit key: %+v, %v", secondGift, err)
	}
}

func readTownChest(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.TownChest {
	t.Helper()
	chest, err := client.TownChest(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return chest
}
