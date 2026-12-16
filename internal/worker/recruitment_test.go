package worker

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestRecruitOrderDistinguishesMissingFieldsAndAvoidsNamesakes(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 51, World: config.WorldID, Grant: "applicants", Play: true}
	ruler, scope := foundRecruitTown(t, ctx, client, mcpOwner(caller), "Mara", "westgate-ford", 1)
	view := readRecruitment(t, ctx, client, scope)
	view = orderRecruitment(t, ctx, client, scope, view, "fighter", "request", founder.Fighter).View
	if view.Offer.Hero.Name == view.Company[0].Name {
		t.Fatal("guild offered a namesake")
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scope, false)
	args := map[string]any{"session_id": scope.SessionID, "command_id": "accept", "expected_company_revision": view.Revision}
	for _, action := range []string{"dismiss", "reroll", "pass", "hire"} {
		args["action"] = action
		requireToolRefusal(t, ctx, agent, "recruit_order", args, "hero_id is required")
	}
	args["hero_id"] = view.Offer.Hero.ID
	requireToolRefusal(t, ctx, agent, "recruit_order", args, "expected_offer_revision is required")
	args["expected_offer_revision"] = view.Offer.Revision + 1
	requireToolRefusal(t, ctx, agent, "recruit_order", args, "offer has changed")
	args["expected_offer_revision"] = view.Offer.Revision
	var result recruitMCPReceipt
	callRulerMCP(t, ctx, agent, "recruit_order", args, &result, false)
	if len(result.View.Company) != 2 || result.View.Company[1].Name != view.Offer.Hero.Name {
		t.Fatalf("unexpected hire: %+v", result.View)
	}
}

func TestWildernessRecruitAvoidsCompanyNames(t *testing.T) {
	company := founder.State{Town: &founder.Town{}, Heroes: []founder.Hero{{Name: "BRIN"}, {Name: "Nessa"}, {Name: "Hale"}, {Name: "Aisla"}, {Name: "Tern"}}}
	offer, err := (&store{}).makeWanderingRecruit(company, 1, 1, 0)
	if err != nil || offer.Hero.Name != "Rowan" {
		t.Fatalf("wilderness recruit = %q, %v", offer.Hero.Name, err)
	}
}

func TestTwoGuildsShareOneRerollBalanceAcrossControllerSwitchAndBoardReset(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-10T06:59:30Z"))
	client, _, ctx := runTimedWorld(t, config)
	controller := doormcp.Caller{BoardID: "board", PlayerID: 51, World: config.WorldID, Grant: "recruitment-test", Play: true}
	ruler, lead := foundRecruitTown(t, ctx, client, mcpOwner(controller), "Mara", "westgate-ford", 5)
	_, ally := foundRecruitTown(t, ctx, client, world.OwnerRef{WorldID: config.WorldID, OwnerID: "ally"}, "Asha", "stoneford-rise", 1)
	invited, err := client.OrderPact(ctx, world.PactCommand{Scope: lead, CommandID: "pact-offer", Action: "offer", Target: ally.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.OrderPact(ctx, world.PactCommand{Scope: ally, CommandID: "pact-accept", Action: "accept",
		PactID: invited.Pact.ID, Revision: invited.Pact.Revision}); err != nil {
		t.Fatal(err)
	}
	home := readRecruitment(t, ctx, client, lead)
	if home.Hall == nil || home.Hall.ID != lead.RulerID || home.Rerolls != 10 {
		t.Fatalf("starting station did not report its daily balance: %+v", home)
	}
	home = orderRecruitment(t, ctx, client, lead, home, "home-ranger", "request", founder.Ranger).View
	baseline := home.Offer.Hero
	for i := 0; i < 4; i++ {
		command := recruitmentOrder(lead, home, fmt.Sprintf("home-roll-%d", i), "reroll", "")
		rolled, err := client.OrderRecruit(ctx, command)
		if err != nil {
			t.Fatal(err)
		}
		if replay, err := client.OrderRecruit(ctx, command); err != nil || !reflect.DeepEqual(rolled, replay) {
			t.Fatalf("reroll replay = %+v, %v", replay, err)
		}
		if rolled.View.Rerolls != 9-i || rolled.View.Offer.Hero.Background == home.Offer.Hero.Background {
			t.Fatalf("reroll failed to persist one roll and change the background: %+v", rolled.View.Offer)
		}
		home = rolled.View
	}
	recruit := home.Offer.Hero
	if recruit.Name != baseline.Name || recruit.ID != baseline.ID || recruit.Experience != baseline.Experience ||
		!reflect.DeepEqual(recruit.Gear, baseline.Gear) || recruit.Level != baseline.Level {
		t.Fatalf("reroll changed a fixed recruit field: %+v", recruit)
	}
	walkRecruitment(t, ctx, client, lead, "to-allied-hall", frontier.Stoneford)
	allyView := readRecruitment(t, ctx, client, lead)
	if allyView.Hall == nil || allyView.Hall.ID != ally.RulerID || allyView.Rerolls != 6 || allyView.Offer != nil {
		t.Fatalf("another guild changed the budget or used the home applicant: %+v", allyView)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, controller)
	var controlled world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &controlled, false)
	_, err = client.Recruitment(ctx, lead)
	checkRemoteError(t, err, "invalid_session")
	callRulerMCP(t, ctx, agent, "get_recruitment", map[string]any{"session_id": controlled.SessionID}, &allyView, false)
	var result world.RecruitReceipt
	callRulerMCP(t, ctx, agent, "recruit_order", map[string]any{
		"session_id": controlled.SessionID, "command_id": "allied-ranger", "action": "request", "class": founder.Ranger,
		"expected_company_revision": allyView.Revision,
	}, &result, false)
	if result.View.Offer.Hero.Scores != baseline.Scores {
		t.Fatal("a free applicant at the second hall rerolled its baseline ability scores")
	}
	for i := 0; i <= 6; i++ {
		request := map[string]any{
			"session_id": controlled.SessionID, "command_id": fmt.Sprintf("allied-roll-%d", i), "action": "reroll",
			"hero_id": result.View.Offer.Hero.ID, "expected_company_revision": result.View.Revision,
			"expected_offer_revision": result.View.Offer.Revision,
		}
		if i == 6 {
			callRulerMCP(t, ctx, agent, "recruit_order", request, nil, true)
			break
		}
		callRulerMCP(t, ctx, agent, "recruit_order", request, &result, false)
		if result.View.Rerolls != 5-i {
			t.Fatalf("second controller got a different budget, remaining %d", result.View.Rerolls)
		}
	}
	var spent world.RecruitmentView
	callRulerMCP(t, ctx, agent, "get_recruitment", map[string]any{"session_id": controlled.SessionID}, &spent, false)
	if spent.Rerolls != 0 || !reflect.DeepEqual(spent.Offer, result.View.Offer) {
		t.Fatalf("an exhausted guild hid or changed its candidate: %+v", spent)
	}
	clock.Store(home.NextRollover.Add(time.Minute).UnixNano())
	callRulerMCP(t, ctx, agent, "get_recruitment", map[string]any{"session_id": controlled.SessionID}, &spent, false)
	if spent.Rerolls != 0 {
		t.Fatal("a pinned old-day controller received the new allowance")
	}
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": controlled.SessionID}, nil, false)
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &controlled, false)
	callRulerMCP(t, ctx, agent, "get_recruitment", map[string]any{"session_id": controlled.SessionID}, &spent, false)
	if spent.Rerolls != 10 || spent.RerollDay == lead.BoardDay || !reflect.DeepEqual(spent.Offer, result.View.Offer) {
		t.Fatalf("new-day handoff reset the wrong information: %+v", spent)
	}
}

func TestWildernessRecruitRequiresAVacancyAndKeepsItsBuildOnReconnect(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "founder"}
	ruler, scope := foundRecruitTown(t, ctx, client, owner, "Mara", "westgate-ford", 6)
	causeway := travel.Hex{Q: 1}
	walkRecruitment(t, ctx, client, scope, "full-walk", causeway)
	if full := readRecruitment(t, ctx, client, scope); full.Offer != nil || full.Vacancies != 0 {
		t.Fatalf("a full party encountered a wanderer: %+v", full)
	}
	walkRecruitment(t, ctx, client, scope, "return", travel.Home)
	home := readRecruitment(t, ctx, client, scope)
	dismiss := recruitmentOrder(scope, home, "release-hero", "dismiss", "")
	dismiss.HeroID = home.Company[0].ID
	if _, err := client.OrderRecruit(ctx, dismiss); err != nil {
		t.Fatal(err)
	}
	walkRecruitment(t, ctx, client, scope, "open-walk", causeway)
	first := readRecruitment(t, ctx, client, scope)
	if first.Offer == nil || first.Offer.Source != "wilderness" || first.Offer.Hero.Level > first.Ceiling || first.Vacancies != 1 {
		t.Fatalf("a vacancy did not reveal a valid wandering recruit: %+v", first)
	}
	_, err := client.OrderRecruit(ctx, recruitmentOrder(scope, first, "wild-reroll", "reroll", ""))
	checkRemoteError(t, err, "recruitment_location")
	stop()
	client, _, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	again := readRecruitment(t, ctx, client, scope)
	if !reflect.DeepEqual(first.Offer, again.Offer) || again.Rerolls != 10 {
		t.Fatalf("reopening changed the recruit's kit, stats, or budget: %+v", again)
	}
	joined := orderRecruitment(t, ctx, client, scope, again, "invite-wanderer", "hire", "").View
	if joined.Vacancies != 0 || joined.Offer != nil || !reflect.DeepEqual(joined.Company[len(joined.Company)-1], first.Offer.Hero) {
		t.Fatalf("the fixed wanderer did not join into the final slot: %+v", joined)
	}
}

func foundRecruitTown(t *testing.T, ctx context.Context, client *world.Client, owner world.OwnerRef, name, town string, count int) (world.Ruler, world.Scope) {
	t.Helper()
	ruler := createTestRuler(t, ctx, client, owner, name)
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	company := founderOrder(t, ctx, client, scope, 0, "choose-town", founder.Command{Kind: founder.ChooseTown, TownID: town})
	for i := range count {
		company = founderOrder(t, ctx, client, scope, company.Revision, fmt.Sprintf("add-%d", i), founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
		company = founderOrder(t, ctx, client, scope, company.Revision, fmt.Sprintf("save-%d", i), founder.Command{Kind: founder.SaveHero})
	}
	founderOrder(t, ctx, client, scope, company.Revision, "confirm-company", founder.Command{Kind: founder.Confirm})
	return ruler, scope
}

func walkRecruitment(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, identity string, waypoints ...travel.Hex) {
	t.Helper()
	step := 0
	for _, goal := range waypoints {
		view, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range testRoute(scope.WorldID, view.Location.Hex.At, goal) {
			view, err := client.Travel(ctx, scope)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.MoveOverland(ctx, world.TravelMove{Scope: scope, CommandID: fmt.Sprintf("%s-%d", identity, step), Revision: view.Location.Revision, To: at})
			if err != nil {
				t.Fatalf("walk %s to %v (toward %v): %v", identity, at, goal, err)
			}
			step++
		}
	}
}

// testRoute is the cheapest walk between two hexes, preferring roads, for
// tests that name only the places a party visits. Neighbouring hexes are one
// step.
func testRoute(worldID string, from, to travel.Hex) []travel.Hex {
	if frontier.Distance(from, to) <= 1 {
		return []travel.Hex{to}
	}
	region := defaultRegion(worldID)
	path, _, ok := frontier.CheapestRoute(from, to, func(a, b travel.Hex) int {
		if frontier.Distance(from, b) > 64 {
			return 0
		}
		return frontier.TravelCost(12, region.At(a), region.At(b))
	})
	if !ok {
		return []travel.Hex{to}
	}
	return path
}

func recruitmentOrder(scope world.Scope, view world.RecruitmentView, command, action string, class founder.Class) world.RecruitOrder {
	req := world.RecruitOrder{Scope: scope, CommandID: command, Action: action, Revision: view.Revision, Class: class}
	if view.Offer != nil {
		req.HeroID, req.OfferRevision = view.Offer.Hero.ID, view.Offer.Revision
	}
	return req
}

func orderRecruitment(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, view world.RecruitmentView, command, action string,
	class founder.Class) world.RecruitReceipt {
	t.Helper()
	receipt, err := client.OrderRecruit(ctx, recruitmentOrder(scope, view, command, action, class))
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func readRecruitment(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.RecruitmentView {
	t.Helper()
	view, err := client.Recruitment(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
