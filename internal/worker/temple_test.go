package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/temple"
	"github.com/pridkett/therealms/world"
)

func TestWipeAndTempleTreatmentResumeWithoutReprieveOrPaymentReplay(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	scope := testSession(t, ctx, client, config.WorldID)
	company := founderOrder(t, ctx, client, scope, 0, "founding-town", founder.Command{Kind: founder.ChooseTown, TownID: "westgate-ford"})
	for i := range 6 {
		command := strconv.Itoa(i)
		company = founderOrder(t, ctx, client, scope, company.Revision, "draft-"+command, founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
		company = founderOrder(t, ctx, client, scope, company.Revision, "save-"+command, founder.Command{Kind: founder.SaveHero})
	}
	company = founderOrder(t, ctx, client, scope, company.Revision, "confirm", founder.Command{Kind: founder.Confirm})
	start, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "field", UseCompany: true, Approach: expedition.ApproachLoading,
	})
	if err != nil {
		t.Fatal(err)
	}
	last := company.Heroes[0].ID
	stageWipe(t, ctx, config.Database, scope, last, company.Heroes[5].ID)
	request := world.WestgateOrder{Scope: scope, CommandID: "last-activation", Revision: start.Scene.Revision, Order: expedition.Command{Kind: expedition.EndTurn}}
	wipe, err := client.OrderWestgate(ctx, request)
	if err != nil || wipe.Scene.Result == nil || wipe.Scene.Result.Reprieved != last {
		t.Fatalf("real battle did not settle a wipe: %+v, %v", wipe.Scene.Result, err)
	}
	stop()
	resumed, _, ctx := runTimedWorld(t, config)
	scope = testSession(t, ctx, resumed, config.WorldID)
	request.Scope = scope
	if repeat, err := resumed.OrderWestgate(ctx, request); err != nil || !reflect.DeepEqual(repeat, wipe) {
		t.Fatalf("reconnect changed the reprieve result: %v", err)
	}
	view, err := resumed.Temple(ctx, world.RulerQueryScope{Scope: scope})
	if err != nil || len(view.Patients) != 6 || view.Patients[0].Patient != last ||
		view.Patients[0].HP != 1 || view.Patients[1].Status != founder.Dead || view.Patients[5].Status != founder.Gone {
		t.Fatalf("restored home treatment view = %+v, %v", view, err)
	}
	for _, patient := range view.Patients[1:] {
		if patient.Service != "" {
			t.Fatalf("basic temple offered treatment beyond its capability: %+v", patient)
		}
	}
	denied := world.TempleOrder{Scope: scope, CommandID: "raise", Service: temple.RaiseDead,
		Revision: view.Revision, Patient: view.Patients[5].Patient}
	_, err = resumed.OrderTemple(ctx, denied)
	checkRemoteError(t, err, "temple_unavailable")
	treatment := world.TempleOrder{Scope: scope, CommandID: "healing", Service: temple.HealOrdinary,
		Revision: view.Revision, Patient: last}
	healed, err := resumed.OrderTemple(ctx, treatment)
	if err != nil || healed.Cost != 2 || healed.View.Purse != view.Purse-2 ||
		healed.View.Patients[0].HP != healed.View.Patients[0].MaxHP {
		t.Fatalf("ordinary healing = %+v, %v", healed, err)
	}
	if retry, err := resumed.OrderTemple(ctx, treatment); err != nil || !reflect.DeepEqual(healed, retry) {
		t.Fatalf("repeated treatment = %+v, %v", retry, err)
	}
}

func stageWipe(t *testing.T, ctx context.Context, database string, scope world.Scope, last, gone string) {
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
		if actor.Team != expedition.Party {
			continue
		}
		actor.HP = -10
		if actor.ID == gone {
			actor.Destroyed = true
		}
		if actor.ID == last {
			actor.HP, actor.Defense, actor.At = 1, 1, expedition.Point{X: 7, Y: 7}
		}
	}
	state.Active, state.Turn, state.Seed = last, 0, 26
	state.Initiative = []string{last, "mooring-drake"}
	state.InitiativeRolls = nil
	state.DrakeCanShove = false
	if _, err := db.ExecContext(ctx, "UPDATE westgate_encounters SET state=? WHERE world_id=? AND ruler_id=?",
		encodeFixture(t, state), scope.WorldID, scope.RulerID); err != nil {
		t.Fatal(err)
	}
}
