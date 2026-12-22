package worker

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/world"
)

func TestFrontierFoundingClaimsAndRulerMapsRemainSeparate(t *testing.T) {
	config := testConfig(t)
	config.Seed = "143"
	client, stop, ctx := runTimedWorld(t, config)
	first := testSession(t, ctx, client, config.WorldID)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 7, World: config.WorldID, Grant: "survey", Play: true}
	secondRuler := createTestRuler(t, ctx, client, mcpOwner(caller), "Tessa")
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var second world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": secondRuler.ID}, &second, false)
	secondArgs := map[string]any{"session_id": second.SessionID}

	survey, err := client.SurveyFrontier(ctx, first)
	if err != nil || len(survey.Sites) != 2 {
		t.Fatalf("initial survey = %+v, %v", survey, err)
	}
	if len(survey.Known) != 7 {
		t.Fatalf("landscape hints revealed extra terrain: %+v", survey.Known)
	}
	region := frontier.Region{Seed: 143}
	for _, tile := range survey.Known {
		if tile.Landscape == nil || *tile.Landscape != region.Landscape(region.At(tile.At)) {
			t.Fatalf("survey omitted the terrain connections at %v: %+v", tile.At, tile.Landscape)
		}
	}
	var agentSurvey world.FrontierSurvey
	callRulerMCP(t, ctx, agent, "survey_frontier", secondArgs, &agentSurvey, false)
	if !reflect.DeepEqual(survey, agentSurvey) {
		t.Fatal("native and MCP founding surveys differ")
	}
	var compact world.FrontierSurvey
	callRulerMCP(t, ctx, agent, "survey_frontier", map[string]any{"session_id": second.SessionID, "compact": true}, &compact, false)
	if len(compact.Known) != len(survey.Known) || compact.Known[0].Landscape != nil {
		t.Fatal("compact survey omitted terrain or retained art hints")
	}
	var local world.FrontierSurvey
	callRulerMCP(t, ctx, agent, "survey_frontier", map[string]any{"session_id": second.SessionID, "compact": true, "radius": 0}, &local, false)
	if len(local.Known) != 1 || local.Known[0].Landscape != nil {
		t.Fatalf("radius zero: %+v", local)
	}
	order := world.FounderOrder{
		Scope: first, CommandID: "home", Order: founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID},
	}
	town, err := client.OrderFounder(ctx, order)
	if err != nil || town.State.Town.ID != survey.Sites[0].ID {
		t.Fatalf("first town = %+v, %v", town, err)
	}
	conflict := map[string]any{"session_id": second.SessionID, "expected_revision": 0,
		"command_id": "home", "order": order.Order}
	callRulerMCP(t, ctx, agent, "founder_act", conflict, nil, true)
	conflict["order"] = founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[1].ID}
	callRulerMCP(t, ctx, agent, "founder_act", conflict, &town, false)
	var secondMap world.FrontierSurvey
	callRulerMCP(t, ctx, agent, "survey_frontier", secondArgs, &secondMap, false)
	firstLocation, err := client.Travel(ctx, first)
	if err != nil || firstLocation.Location.Hex.At != survey.Sites[0].At {
		t.Fatalf("first party starts at %+v, %v", firstLocation, err)
	}
	var secondView world.TravelView
	callRulerMCP(t, ctx, agent, "get_overland", secondArgs, &secondView, false)
	if secondView.Location.Hex.At != survey.Sites[1].At {
		t.Fatalf("second party starts at %+v", secondView)
	}
	for q, at := range testRoute(first.WorldID, firstLocation.Location.Hex.At, frontier.Market) {
		receipt, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: first, CommandID: "survey-" + strconv.Itoa(q), Revision: firstLocation.Location.Revision,
			To: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		firstLocation = receipt.View
	}
	after, err := client.SurveyFrontier(ctx, first)
	if err != nil || !slices.ContainsFunc(after.Known, func(tile frontier.Tile) bool { return tile.At == frontier.Market }) {
		t.Fatalf("travel did not reveal the market: %+v, %v", after, err)
	}
	var secondAfter world.FrontierSurvey
	callRulerMCP(t, ctx, agent, "survey_frontier", secondArgs, &secondAfter, false)
	if !reflect.DeepEqual(secondMap, secondAfter) {
		t.Fatal("one ruler's travel changed the other ruler's map")
	}
	stop()
	restarted, _, resumed := runTimedWorld(t, config)
	first = testSession(t, resumed, restarted, config.WorldID)
	got, err := restarted.SurveyFrontier(resumed, first)
	if err != nil || !reflect.DeepEqual(after, got) {
		t.Fatalf("restarted frontier did not replay: %v", err)
	}
}
