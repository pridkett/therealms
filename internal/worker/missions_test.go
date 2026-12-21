package worker

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestMissionBoardFollowsPhysicalRescueAndKeepsAcceptedTermsReplayable(t *testing.T) {
	f := newWestgateMissionFixture(t)
	finisher, reader, stranger := f.ruler("Mara", 51), f.ruler("Isha", 52), f.ruler("Oren", 53)
	readBoard := func(scope world.Scope) world.MissionBoard {
		t.Helper()
		board, err := f.store.missionBoard(f.ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		return board
	}
	sawyerQuests := func(scope world.Scope) []string {
		t.Helper()
		people, err := f.store.people(f.ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, person := range people.People {
			if person.ID == sawyer {
				return person.Quests
			}
		}
		t.Fatal("missing sawyer")
		return nil
	}
	first := readBoard(reader)
	other := readBoard(stranger)
	if len(first.Offers) != 2 || !reflect.DeepEqual(first, other) ||
		first.Offers[0].ID != "westgate-rescue-v1-1" || first.Offers[1].ID != "westgate-locker-v1-1" {
		t.Fatalf("same physical facts produced different offers: %+v / %+v", first, other)
	}
	if got := f.number("SELECT COUNT(*) FROM westgate_pursuits"); got != 0 {
		t.Fatalf("reading a rumor started %d pursuits", got)
	}
	if got := sawyerQuests(finisher); !slices.Equal(got, []string{first.Offers[0].Title}) {
		t.Fatalf("initial sawyer quests = %v", got)
	}
	// Keep Edda in the contact list after leaving town.
	if _, err := f.store.converse(f.ctx, world.ConversationOrder{Scope: finisher, Conversation: world.Conversation{
		CommandID: "meet-sawyer", NPC: sawyer, Action: "greet",
	}}); err != nil {
		t.Fatal(err)
	}
	accept := world.MissionPursuit{Scope: reader, CommandID: "accept-rescue", OfferID: first.Offers[0].ID}
	accepted, err := f.store.pursueMission(f.ctx, accept)
	if err != nil || accepted.Status != world.MissionPursued || !reflect.DeepEqual(accepted.Offer, first.Offers[0].Offer) {
		t.Fatalf("accepting changed the terms: %+v, %v", accepted, err)
	}
	// The company reached the physical objective before ever reading the board.
	start := f.enter(finisher)
	if active := readBoard(finisher).Offers[0]; active.ID != accepted.ID || active.Status != world.MissionInProgress {
		t.Fatalf("discovered mission was unavailable without acceptance: %+v", active)
	}
	f.stageEndgame(finisher, expedition.Point{X: 11, Y: 2})
	result := f.order(finisher, start, "exit-after-rescue", expedition.Command{Kind: expedition.Leave})
	if result.Result == nil || result.Result.Awards[0].MissionXP != expedition.WestgateMissionXP {
		t.Fatalf("discovering before a rumor changed the reward: %+v", result.Result)
	}
	updated := readBoard(stranger)
	if got := sawyerQuests(finisher); len(got) != 0 {
		t.Fatalf("sawyer still offers completed work: %v", got)
	}
	if len(updated.Offers) != 2 || updated.Offers[0].ID != "westgate-relief-v1-1" ||
		updated.Offers[1].ID != first.Offers[1].ID || updated.Offers[0].Reward != first.Offers[0].Reward {
		t.Fatalf("rescue did not replace only its shared objective: %+v", updated.Offers)
	}
	if got := sawyerQuests(stranger); !slices.Equal(got, []string{updated.Offers[0].Title}) {
		t.Fatalf("sawyer did not update to the relief crew: %v", got)
	}
	if replay, err := f.store.pursueMission(f.ctx, accept); err != nil || !reflect.DeepEqual(replay, accepted) {
		t.Fatalf("replayed acceptance lost its published terms: %+v, %v", replay, err)
	}
	accept.Scope, accept.CommandID = stranger, "stale-accept"
	if _, err := f.store.pursueMission(f.ctx, accept); !errors.Is(err, errMissionUnavailable) {
		t.Fatalf("stale offer was accepted: %v", err)
	}
	if notices := f.number("SELECT COUNT(*) FROM realm_mail_rollover"); notices != 1 {
		t.Fatalf("expected exactly the explicit pursuer to be notified, got %d notices", notices)
	}
	finished := readBoard(finisher)
	if len(finished.Offers) != 1 || len(finished.Recent) != 1 || finished.Recent[0].Status != world.MissionCompleted ||
		finished.Offers[0].Status != world.MissionLead {
		t.Fatalf("the clear site did not leave an actual exploration lead: %+v", finished)
	}
}

func TestMissionDiscoveryUsesActualVisitsAndStaysPrivateThroughMCP(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 55)}
	ruler := createTestRuler(t, ctx, client, owner, "Mara")
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	for i, point := range append(testRoute(scope.WorldID, travel.Home, frontier.Temple), testRoute(scope.WorldID, frontier.Temple, travel.Hex{R: 1})...) {
		view, err := client.Travel(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: fmt.Sprintf("walk-%d", i), Revision: view.Location.Revision, To: point,
		}); err != nil {
			t.Fatal(err)
		}
	}
	board, err := client.MissionBoard(ctx, scope)
	if err != nil || len(board.Recent) != 1 || board.Recent[0].At != frontier.Temple || board.Recent[0].Status != world.MissionDiscovered {
		t.Fatalf("exact landmark visit before reading its lead: %+v, %v", board, err)
	}
	caller := doormcp.Caller{BoardID: "board", PlayerID: 55, Grant: "agent-missions", World: config.WorldID, Play: true}
	peer := caller
	peer.PlayerID, peer.Grant = 56, "agent-peer-missions"
	other := createTestRuler(t, ctx, client, mcpOwner(peer), "Isha")
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	otherAgent := connectRulerMCP(t, ctx, config.Socket, peer)
	var scoped, separate world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scoped, false)
	callRulerMCP(t, ctx, otherAgent, "start_session", map[string]any{"ruler_id": other.ID}, &separate, false)
	var trail, untouched mcpMissionBoard
	callRulerMCP(t, ctx, agent, "get_mission_board", map[string]any{"session_id": scoped.SessionID}, &trail, false)
	callRulerMCP(t, ctx, otherAgent, "get_mission_board", map[string]any{"session_id": separate.SessionID}, &untouched, false)
	callRulerMCP(t, ctx, otherAgent, "get_mission_board", map[string]any{"session_id": scoped.SessionID}, nil, true)
	if !reflect.DeepEqual(trail, projectBoard(scoped.SessionID, board)) || len(untouched.Recent) != 0 {
		t.Fatalf("MCP board did not preserve the same private discoveries: %+v / %+v", trail, untouched)
	}
	var accepted, replay mcpOffer
	request := map[string]any{"session_id": scoped.SessionID, "command_id": "mcp-pursuit", "offer_id": board.Offers[0].ID}
	callRulerMCP(t, ctx, agent, "pursue_mission", request, nil, true)
	request["offer_id"] = trail.Offers[0].ID
	callRulerMCP(t, ctx, agent, "pursue_mission", request, &accepted, false)
	callRulerMCP(t, ctx, agent, "pursue_mission", request, &replay, false)
	if accepted.ID != trail.Offers[0].ID || !reflect.DeepEqual(accepted, replay) {
		t.Fatal("mission selection changed on replay")
	}
	if accepted.Status != world.MissionPursued || slices.ContainsFunc(untouched.Offers, func(offer mcpOffer) bool {
		return offer.Status == world.MissionPursued
	}) {
		t.Fatalf("MCP acceptance failed or leaked interest: %+v / %+v", accepted, untouched)
	}
}

func TestMissionBoardIncludesSignatureReplaysOncePerCompletion(t *testing.T) {
	f := newWestgateMissionFixture(t)
	owner, other := f.ruler("Mara", 51), f.ruler("Isha", 52)
	for run := range 2 {
		entry, err := f.store.startSignature(f.ctx, world.WestgateStart{
			Scope: owner, Site: expedition.TannerySite, Approach: expedition.SignatureNorth, CommandID: fmt.Sprintf("enter-%d", run),
		})
		if err != nil {
			t.Fatal(err)
		}
		f.tx(func(tx *sql.Tx) error {
			current, err := loadSignature(f.ctx, tx, owner, expedition.TannerySite)
			if err != nil {
				return err
			}
			for i := range current.state.Actors {
				actor := &current.state.Actors[i]
				if actor.Team == expedition.Crew {
					actor.Crew, actor.Escaped = expedition.Safe, true
				} else if actor.ID == current.state.Active {
					actor.At = expedition.Point{X: 2, Y: 3}
				}
			}
			return current.save(f.ctx, tx, owner, nil)
		})
		req := world.WestgateOrder{Scope: owner, Site: expedition.TannerySite, Revision: entry.Scene.Revision,
			CommandID: fmt.Sprintf("leave-%d", run), Order: expedition.Command{Kind: expedition.Leave, Actor: entry.Scene.Active}}
		for range 2 {
			done, err := f.store.orderSignature(f.ctx, req)
			if err != nil || done.Scene.Result == nil || done.Scene.Result.Outcome != expedition.Departed {
				t.Fatalf("finish %d: %+v %v", run, done.Scene.Result, err)
			}
		}
	}
	board, err := f.store.missionBoard(f.ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	row := mcpHistory{Title: "Cinder Tannery", Status: world.MissionCompleted}
	if got := projectBoard(owner.SessionID, board).Recent; !slices.Equal(got, []mcpHistory{row, row}) {
		t.Fatalf("replay history: %+v", got)
	}
	if board, err := f.store.missionBoard(f.ctx, other); err != nil || len(board.Recent) != 0 {
		t.Fatalf("private history: %+v %v", board.Recent, err)
	}
}
