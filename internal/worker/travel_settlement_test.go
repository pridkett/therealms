package worker

import (
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestTravelSeparatesHomeFromUnclaimedNeutralFriendlyAndOccupiedSettlements(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	_, visitor := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, visitor, []founder.Class{founder.Fighter})
	view, err := client.Travel(ctx, visitor)
	if err != nil || view.Home == nil || view.Settlement == nil || view.Home.Name != "Westgate Ford" ||
		view.Location.Hex.Name != view.Home.Name || !view.Settlement.PrimarySeat || view.Settlement.Relation != world.SettlementControlled {
		t.Fatalf("home projection = %+v, %v", view, err)
	}
	for i, at := range testRoute(visitor.WorldID, travel.Home, frontier.Stoneford) {
		move, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: visitor, CommandID: fmt.Sprintf("south-%d", i), Revision: view.Location.Revision, To: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		view = move.View
	}
	if view.Location.Hex.At != frontier.Stoneford || view.Location.Hex.Name != "Stoneford Rise" ||
		view.Settlement == nil || view.Settlement.Kind != world.SettlementFounding || view.Settlement.Relation != world.SettlementUnclaimed ||
		view.Home == nil || view.Home.Name != "Westgate Ford" {
		t.Fatalf("Stoneford arrival = %+v", view)
	}
	survey, err := client.SurveyFrontier(ctx, visitor)
	if err != nil || !slices.ContainsFunc(survey.Settlements, func(site world.Settlement) bool {
		return site.At == frontier.Stoneford && site.Kind == world.SettlementFounding
	}) {
		t.Fatalf("Stoneford survey = %+v, %v", survey.Settlements, err)
	}
	_, err = client.Temple(ctx, world.RulerQueryScope{Scope: visitor, Target: world.LocalTemple})
	checkRemoteError(t, err, "temple_unavailable")

	hostOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "43"}
	hostRuler := createTestRuler(t, ctx, client, hostOwner, "Stonewarden")
	host, err := client.StartSession(ctx, world.RulerRef{WorldID: config.WorldID, OwnerID: hostOwner.OwnerID, RulerID: hostRuler.ID})
	if err != nil {
		t.Fatal(err)
	}
	company := founderOrder(t, ctx, client, host, 0, "claim-stoneford", founder.Command{Kind: founder.ChooseTown, TownID: "stoneford-rise"})
	reserved, err := client.Travel(ctx, visitor)
	if err != nil || reserved.Settlement == nil || reserved.Settlement.Relation != world.SettlementReserved {
		t.Fatalf("pending Stoneford charter = %+v, %v", reserved, err)
	}
	company = founderOrder(t, ctx, client, host, company.Revision, "draft", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	company = founderOrder(t, ctx, client, host, company.Revision, "save", founder.Command{Kind: founder.SaveHero})
	founderOrder(t, ctx, client, host, company.Revision, "confirm", founder.Command{Kind: founder.Confirm})
	view, err = client.Travel(ctx, visitor)
	if err != nil || view.Settlement == nil || view.Settlement.Kind != world.SettlementTown ||
		view.Settlement.Relation != world.SettlementNeutral || view.Settlement.Controller.ID != hostRuler.ID ||
		view.Settlement.Temple || view.Settlement.Guild || view.Settlement.Chest || view.Settlement.Occupied {
		t.Fatalf("neutral Stoneford = %+v, %v", view.Settlement, err)
	}
	_, err = client.Temple(ctx, world.RulerQueryScope{Scope: visitor, Target: world.LocalTemple})
	checkRemoteError(t, err, "temple_unavailable")

	invite, err := client.OrderPact(ctx, world.PactCommand{Scope: host, CommandID: "offer", Action: "offer", Target: visitor.RulerID, Chest: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.OrderPact(ctx, world.PactCommand{Scope: visitor, CommandID: "accept", Action: "accept", PactID: invite.Pact.ID, Revision: invite.Pact.Revision}); err != nil {
		t.Fatal(err)
	}
	view, err = client.Travel(ctx, visitor)
	if err != nil || view.Settlement == nil || view.Settlement.Relation != world.SettlementFriendly ||
		!view.Settlement.Temple || !view.Settlement.Guild || !view.Settlement.Chest {
		t.Fatalf("friendly Stoneford = %+v, %v", view.Settlement, err)
	}
	if temple, err := client.Temple(ctx, world.RulerQueryScope{Scope: visitor, Target: world.LocalTemple}); err != nil || temple.Town != "Stoneford Rise" {
		t.Fatalf("local temple = %+v, %v", temple, err)
	}
	_, err = client.Temple(ctx, world.RulerQueryScope{Scope: visitor})
	checkRemoteError(t, err, "temple_unavailable")

	// Record a change of possession without playing through a field battle in this travel test.
	db, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO occupied_towns (world_id,origin,controller,former,battle_id,q,r,taken_ns)
		VALUES (?,?,?,?,?,0,4,1)`, config.WorldID, hostRuler.ID, visitor.RulerID, hostRuler.ID, "test-capture"); err != nil {
		t.Fatal(err)
	}
	view, err = client.Travel(ctx, visitor)
	if err != nil || view.Settlement == nil || !view.Settlement.Occupied || view.Settlement.Relation != world.SettlementControlled ||
		view.Settlement.PrimarySeat || view.Home == nil || view.Home.Name != "Westgate Ford" {
		t.Fatalf("occupied Stoneford = %+v, home %+v, %v", view.Settlement, view.Home, err)
	}
	if temple, err := client.Temple(ctx, world.RulerQueryScope{Scope: visitor, Target: world.LocalTemple}); err != nil || temple.Town != "Stoneford Rise" || temple.Host.ID != visitor.RulerID {
		t.Fatalf("local temple in the secondary seat = %+v, %v", temple, err)
	}
}
