package worker

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestMCPFieldsCompanyConfirmedThroughNativeWorker(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "agent", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Millward")
	human, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	company := buildWestgateCompany(t, ctx, client, human, []founder.Class{founder.Ranger, founder.Cleric})
	connection := connectRulerMCP(t, ctx, config.Socket, caller)
	var controller world.Scope
	callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": ruler.ID}, &controller, false)
	var entry mcpReceipt
	callRulerMCP(t, ctx, connection, "start_expedition", map[string]any{
		"session_id": controller.SessionID, "command_id": "agent-company-entry",
		"confirmed_entry_cost": 9, "approach": "gallery", "use_company": true,
	}, &entry, false)
	var actual []string
	for _, actor := range entry.Scene.Actors {
		if actor.Team == expedition.Party && actor.Weapon != "" {
			actual = append(actual, actor.ID)
		}
	}
	if !slices.Equal(actual, companyHeroIDs(company)) {
		t.Fatalf("MCP expedition order = %v; want %v", actual, companyHeroIDs(company))
	}
}

func TestWestgateFieldsSixSavedFoundersAcrossRestart(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	req := world.WestgateStart{Scope: scope, CommandID: "depart-westgate", Approach: expedition.ApproachLoading, UseCompany: true}
	_, err := client.StartWestgate(ctx, req)
	checkRemoteError(t, err, "unfounded_company")

	party := buildWestgateCompany(t, ctx, client, scope, []founder.Class{
		founder.Fighter, founder.Thief, founder.Cleric, founder.Wizard, founder.Ranger, founder.Fighter,
	})
	gender := founder.Male
	_, err = client.OrderFounder(ctx, world.FounderOrder{
		Scope: scope, Revision: party.Revision, CommandID: "edit-saved-gender",
		Order: founder.Command{Kind: founder.ChangeAppearance, HeroID: party.Heroes[0].ID, Gender: &gender},
	})
	checkRemoteError(t, err, "invalid_founder")
	appearance := founder.Appearance{Face: "round", Scar: true, FacialHair: "beard", HairColor: "blue", Palette: "forest"}
	edited, err := client.OrderFounder(ctx, world.FounderOrder{
		Scope: scope, Revision: party.Revision, CommandID: "edit-founder-appearance",
		Order: founder.Command{Kind: founder.ChangeAppearance, HeroID: party.Heroes[0].ID, Appearance: &appearance},
	})
	if err != nil || edited.State.Heroes[0].Appearance != appearance {
		t.Fatalf("update founder appearance = %+v, %v", edited, err)
	}
	party = edited.State
	first, err := client.StartWestgate(ctx, req)
	if err != nil || first.Scene.Revision != 1 || first.Scene.Remaining != 87 {
		t.Fatalf("start Westgate = %+v, %v", first, err)
	}
	var lineup []string
	locations := make(map[expedition.Point]bool)
	for _, actor := range first.Scene.Actors {
		if actor.Team != expedition.Party {
			continue
		}
		hero := party.Heroes[len(lineup)]
		if actor.Founder == nil || actor.Founder.Weapon.ID != hero.Gear.Weapon.ID ||
			actor.Founder.Appearance != hero.Appearance || actor.Founder.Aim != hero.Sheet().Aim ||
			actor.Defense != hero.Sheet().Defense ||
			actor.Name != hero.Name || locations[actor.At] {
			t.Fatalf("actor projection = %+v, hero = %+v", actor, hero)
		}
		lineup = append(lineup, actor.ID)
		locations[actor.At] = true
	}
	if !slices.Equal(lineup, companyHeroIDs(party)) {
		t.Fatalf("expedition order = %v, want %v", lineup, companyHeroIDs(party))
	}
	army, err := client.Founder(ctx, scope)
	if err != nil || army.Heroes[0].Location != westgateCompanyLocation || army.Revision != party.Revision+1 {
		t.Fatalf("departed company = %+v, %v", army, err)
	}
	stop()

	restarted, _, restartCtx := runTimedWorld(t, config)
	fresh, err := restarted.StartSession(restartCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	req.Scope = fresh
	replayed, err := restarted.StartWestgate(restartCtx, req)
	if err != nil || !reflect.DeepEqual(replayed, first) {
		t.Fatalf("entry replay = %+v, %v", replayed, err)
	}
	recovered, err := restarted.Founder(restartCtx, fresh)
	if err != nil || !reflect.DeepEqual(recovered, army) {
		t.Fatalf("replay changed company assets = %+v, %v", recovered, err)
	}
}

func TestWestgateCompanyWritesBackWoundsAndAwardsOnce(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	party := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Cleric, founder.Ranger})
	req := world.WestgateStart{Scope: scope, CommandID: "begin-rescue", Approach: expedition.ApproachGallery, UseCompany: true}
	if _, err := client.StartWestgate(ctx, req); err != nil {
		t.Fatal(err)
	}
	stop()

	// Put the restarted worker at the last decision of a rescue. The test
	// exercises the regular command path and receipt against a known outcome.
	seed, err := openStore(t.Context(), config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := seed.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := loadWestgate(t.Context(), tx, scope)
	if err != nil {
		t.Fatal(err)
	}
	active := ""
	for i := range saved.state.Actors {
		actor := &saved.state.Actors[i]
		switch actor.Team {
		case expedition.Crew:
			actor.Crew, actor.Escaped = expedition.Safe, true
		case expedition.Foes:
			actor.HP = 0
		case expedition.Party:
			actor.HP = 4
			if actor.Kind == "cleric" {
				actor.Escaped, actor.Cures = true, 1
			} else {
				actor.At, actor.AP = expedition.Point{X: 1, Y: 8}, 1
				active = actor.ID
			}
		}
	}
	saved.state.Active = active
	saved.state.CrossingOpen, saved.state.PinFreed = true, true
	saved.state.CombatXP = 30
	if err := saved.save(t.Context(), tx, scope); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := seed.db.Close(); err != nil {
		t.Fatal(err)
	}

	restarted, _, restartCtx := runTimedWorld(t, config)
	fresh, err := restarted.StartSession(restartCtx, ref)
	if err != nil {
		t.Fatal(err)
	}
	order := world.WestgateOrder{Scope: fresh, CommandID: "leave-rescue", Revision: 1,
		Order: expedition.Command{Kind: expedition.Leave, Actor: active}}
	result, err := restarted.OrderWestgate(restartCtx, order)
	if err != nil || result.Scene.Result == nil || result.Scene.Result.Outcome != expedition.Departed {
		t.Fatalf("complete rescue = %+v, %v", result, err)
	}
	recovered, err := restarted.Founder(restartCtx, fresh)
	if err != nil {
		t.Fatal(err)
	}
	for i, hero := range recovered.Heroes {
		if hero.ID != party.Heroes[i].ID || hero.HP != 4 || hero.Location != party.Town.ID ||
			hero.Experience.Numerator != 75 || hero.Experience.Denominator != 1 {
			t.Fatalf("settled hero = %+v", hero)
		}
		if hero.Class == founder.Cleric && hero.Prepared[0].Remaining != 1 {
			t.Fatalf("spent prepared use was reissued: %+v", hero.Prepared)
		}
	}
	got, err := restarted.OrderWestgate(restartCtx, order)
	if err != nil || !reflect.DeepEqual(got, result) {
		t.Fatalf("complete rescue replay = %+v, %v", got, err)
	}
	afterReplay, err := restarted.Founder(restartCtx, fresh)
	if err != nil || !reflect.DeepEqual(afterReplay, recovered) {
		t.Fatalf("replay edited the settled company: %+v, %v", afterReplay, err)
	}
}

func createWestgateFounder(t *testing.T, ctx context.Context, client *world.Client, worldID string) (world.RulerRef, world.Scope) {
	t.Helper()
	owner := world.OwnerRef{WorldID: worldID, OwnerID: "company-owner"}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "company", Name: "Millward"})
	if err != nil {
		t.Fatal(err)
	}
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	return ref, scope
}

func buildWestgateCompany(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, classes []founder.Class) founder.State {
	t.Helper()
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil || len(survey.Sites) == 0 {
		t.Fatalf("founding sites: %+v, %v", survey, err)
	}
	party := founderOrder(t, ctx, client, scope, 0, "choose-town", founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID})
	for i, class := range classes {
		n := string(rune('1' + i))
		party = founderOrder(t, ctx, client, scope, party.Revision, "draft-"+n, founder.Command{Kind: founder.BeginHero, Class: class})
		party = founderOrder(t, ctx, client, scope, party.Revision, "save-"+n, founder.Command{Kind: founder.SaveHero})
	}
	order := companyHeroIDs(party)
	slices.Reverse(order)
	party = founderOrder(t, ctx, client, scope, party.Revision, "reorder-ranks", founder.Command{Kind: founder.Reorder, Order: order})
	return founderOrder(t, ctx, client, scope, party.Revision, "confirm-party", founder.Command{Kind: founder.Confirm})
}

func companyHeroIDs(party founder.State) []string {
	ids := make([]string, 0, len(party.Heroes))
	for _, hero := range party.Heroes {
		ids = append(ids, hero.ID)
	}
	return ids
}
