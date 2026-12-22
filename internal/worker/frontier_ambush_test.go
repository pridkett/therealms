package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestMarchTempleOffersThePublicHealingServiceOnArrival(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	view, err := client.Travel(ctx, scope)
	if err != nil || view.PublicTemple != "" {
		t.Fatalf("home view = %+v, %v", view, err)
	}
	path, ok := frontier.Region{Seed: 143}.RoadRoute(travel.Home, travel.Hex{Q: frontier.HubSpacing, R: frontier.HubTempleR}, 120)
	if !ok {
		t.Fatal("no road from Westgate to the March temple")
	}
	// The temple is days away; start the company a day's walk out on the
	// same road.
	stop()
	start := path[len(path)-12]
	path = path[len(path)-11:]
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO travel_locations(world_id,ruler_id,q,r,interior,revision) VALUES(?,?,?,?,'',1)
			ON CONFLICT(world_id,ruler_id) DO UPDATE SET q=excluded.q, r=excluded.r`,
			scope.WorldID, scope.RulerID, start.Q, start.R)
		return err
	})
	client, _, ctx = runTimedWorld(t, config)
	if scope, err = client.StartSession(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if view, err = client.Travel(ctx, scope); err != nil || view.Location.Hex.At != start {
		t.Fatalf("company did not start on the road at %v: %+v, %v", start, view.Location, err)
	}
	if len(view.Sites) == 0 || !view.Sites[0].Unreachable {
		t.Fatalf("expected unreachable Westgate from %v: %+v", start, view.Sites)
	}
	if raw, err := json.Marshal(view.Sites[0]); err != nil || strings.Contains(string(raw), "entry_cost") {
		t.Fatalf("unreachable site quoted as free: %s, %v", raw, err)
	}
	for i, at := range path {
		move, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("east-road-%d", i), Revision: view.Location.Revision, To: at,
		})
		if err != nil || move.Ambush != nil {
			t.Fatalf("road to the March temple, step %d = %+v, %v", i, move, err)
		}
		view = move.View
	}
	query := world.RulerQueryScope{Scope: scope, Target: world.LocalTemple}
	temple, err := client.Temple(ctx, query)
	if err != nil || view.PublicTemple != "March Temple 2" || temple.Town != view.PublicTemple || len(temple.Patients) != 1 {
		t.Fatalf("temple at %+v = %+v, %v", view, temple, err)
	}
	query.Target = world.LanternAbbey
	_, err = client.Temple(ctx, query)
	checkRemoteError(t, err, "temple_unavailable")
}

func TestTravelAmbushPersistsUntilRetreatAndStartsOnlyOncePerDay(t *testing.T) {
	config := testConfig(t)
	config.Seed = "143"
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 52, World: config.WorldID, Grant: "ambush", Play: true}
	ruler, scope := foundRecruitTown(t, ctx, client, mcpOwner(caller), "Millward", "westgate-ford", 1)
	ref := world.RulerRef{WorldID: scope.WorldID, OwnerID: scope.OwnerID, RulerID: ruler.ID}
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	region := frontier.Region{Seed: 143}
	var ambushReq world.TravelMove
	route, ok := region.RoadRoute(travel.Home, travel.Hex{Q: frontier.HubSpacing}, 80)
	if !ok {
		t.Fatal("no road from Westgate to March Market 2")
	}
	for q, at := range route {
		if ambushReq.CommandID != "" {
			break
		}
		road, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("road-%d", q), Revision: view.Location.Revision, To: at,
		})
		if err != nil || road.Ambush != nil {
			t.Fatalf("safe road step %d = %+v, %v", q, road, err)
		}
		view = road.View
		if hexDistance(travel.Home, at) < 6 {
			continue
		}
		for _, neighbor := range view.Neighbors {
			tile := region.At(neighbor.At)
			if !tile.Road && (tile.Terrain == "woods" || tile.Terrain == "hills") {
				ambushReq = world.TravelMove{Scope: scope, CommandID: "step-into-cover", Revision: view.Location.Revision, To: tile.At}
				break
			}
		}
	}
	if ambushReq.CommandID == "" {
		t.Fatal("the route never reached ambush terrain")
	}
	for _, tile := range view.Neighbors {
		if tile.At == ambushReq.To {
			guarded := ambushReq
			guarded.SafeSoloCost = tile.Cost
			_, err := client.MoveOverland(ctx, guarded)
			checkRemoteError(t, err, "travel_blocked")
		}
	}
	road := view.Location.Hex.At
	ambushReq.Then = []travel.Hex{road}
	move, err := client.MoveOverland(ctx, ambushReq)
	if err != nil || move.Ambush == nil || move.Ambush.Site != expedition.AmbushSite || move.Ambush.Active == "" ||
		move.View.Location.Interior != expedition.AmbushSite || move.View.Location.Revision != view.Location.Revision+1 ||
		len(move.View.Neighbors) != 0 || move.View.Remaining != view.Remaining-move.Cost {
		t.Fatalf("ambush step = %+v, %v", move, err)
	}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var active world.SessionStart
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &active, false)
	if active.PendingEncounter != expedition.AmbushSite || active.Location.Hex.At != ambushReq.To || len(move.Steps) != 1 {
		t.Fatalf("resumed ambush: %+v, steps %+v", active, move.Steps)
	}
	args := map[string]any{"session_id": active.SessionID, "command_id": "wrong-site", "expected_revision": move.Ambush.Revision + 1, "order": expedition.Command{Kind: expedition.Retreat}}
	requireToolRefusal(t, ctx, agent, "act", args, "missing or wrong site")
	for _, site := range []string{world.WestgateSite, world.OrchardSite, "cinder-tannery"} {
		args["site"] = site
		requireToolRefusal(t, ctx, agent, "act", args, expedition.AmbushSite)
	}
	args["site"] = expedition.AmbushSite
	requireToolRefusal(t, ctx, agent, "act", args, "encounter changed")
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": active.SessionID}, nil, false)
	stop()

	client, _, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	ambushReq.Scope = scope
	if replay, err := client.MoveOverland(ctx, ambushReq); err != nil || !reflect.DeepEqual(replay, move) {
		t.Fatalf("ambush receipt changed after restart: %+v, %v", replay, err)
	}
	view, err = client.Travel(ctx, scope)
	if err != nil || !reflect.DeepEqual(view, move.View) {
		t.Fatalf("ambush location changed after restart: %+v, %v", view, err)
	}
	_, err = client.MoveOverland(ctx, world.TravelMove{
		Scope: scope, CommandID: "walk-out-of-fight", Revision: view.Location.Revision, To: road,
	})
	checkRemoteError(t, err, "travel_in_expedition")
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: expedition.AmbushSite})
	if err != nil || !reflect.DeepEqual(scene, *move.Ambush) {
		t.Fatalf("ambush scene changed after restart: %+v, %v", scene, err)
	}
	order := func(id string, order expedition.Command) world.WestgateScene {
		t.Helper()
		receipt, err := client.OrderSignature(ctx, world.WestgateOrder{
			Scope: scope, Site: expedition.AmbushSite, CommandID: id, Revision: scene.Revision, Order: order,
		})
		if err != nil {
			t.Fatalf("ambush order %s: %v", id, err)
		}
		return receipt.Scene
	}
	if !slices.ContainsFunc(scene.Actions, func(c expedition.Command) bool { return c.Kind == expedition.Retreat }) {
		scene = order("move-to-retreat", expedition.Command{Kind: expedition.Move, At: expedition.Point{X: 2, Y: 3}})
	}
	scene = order("retreat", expedition.Command{Kind: expedition.Retreat})
	if scene.Result == nil || scene.Result.Outcome != expedition.Withdrew {
		t.Fatalf("retreat result = %+v", scene.Result)
	}
	view, err = client.Travel(ctx, scope)
	if err != nil || view.Location.Interior != "" || view.Location.Hex.At != ambushReq.To {
		t.Fatalf("travel after retreat = %+v, %v", view, err)
	}
	_, err = client.OrderSignature(ctx, world.WestgateOrder{Scope: scope, Site: expedition.AmbushSite, CommandID: "after-retreat", Revision: scene.Revision, Order: expedition.Command{Kind: expedition.Retreat}})
	if err == nil || !strings.Contains(err.Error(), "encounter is over") {
		t.Fatalf("after retreat: %v", err)
	}
	for i, at := range []travel.Hex{road, ambushReq.To} {
		step, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("revisit-%d", i), Revision: view.Location.Revision, To: at,
		})
		if err != nil || step.Ambush != nil {
			t.Fatalf("same-day revisit = %+v, %v", step, err)
		}
		view = step.View
	}
}

func TestOpenWildernessBuildsEncounterChanceAcrossSteps(t *testing.T) {
	config := testConfig(t)
	config.Seed = "143"
	client, _, ctx := runTimedWorld(t, config)
	_, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	walk := func(to travel.Hex) world.TravelReceipt {
		t.Helper()
		receipt, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("wilderness-%d", view.Location.Revision),
			Revision: view.Location.Revision, To: to,
		})
		if err != nil {
			t.Fatal(err)
		}
		view = receipt.View
		return receipt
	}

	region := frontier.Region{Seed: 143}
	var open travel.Hex
	for q := 1; q <= 10 && open == (travel.Hex{}); q++ {
		if ambush := walk(travel.Hex{Q: q}).Ambush; ambush != nil {
			t.Fatal("the March road triggered an ambush")
		}
		for _, near := range view.Neighbors {
			if wildernessExposure(region.At(near.At)) == 1 {
				open = near.At
				break
			}
		}
	}
	if open == (travel.Hex{}) {
		t.Fatal("fixture has no exposed open ground")
	}
	road := view.Location.Hex.At
	for range ambushExposureLimit {
		if walk(open).Ambush != nil {
			return
		}
		if walk(road).Ambush != nil {
			t.Fatal("returning to the road triggered an ambush")
		}
	}
	t.Fatal("the daily encounter never arrived after repeated eligible wilderness steps")
}

func TestOverlandReceiptMarksTheFirstVisitToAHex(t *testing.T) {
	config := testConfig(t)
	config.Seed = "143"
	client, _, ctx := runTimedWorld(t, config)
	_, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	view, err := client.Travel(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	start := view.Location.Hex.At
	for i, step := range []struct {
		to    travel.Hex
		first bool
	}{{travel.Hex{Q: start.Q + 1, R: start.R}, true}, {start, true}, {travel.Hex{Q: start.Q + 1, R: start.R}, false}} {
		receipt, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("visit-%d", i), Revision: view.Location.Revision, To: step.to,
		})
		if err != nil {
			t.Fatal(err)
		}
		if receipt.FirstVisit != step.first {
			t.Fatalf("step %d to %v: first visit = %v, want %v", i, step.to, receipt.FirstVisit, step.first)
		}
		view = receipt.View
	}
}
