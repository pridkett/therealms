package worker

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestPersonalPactOfflineNoticeAndLiveFacilityAccess(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	visitor := testSession(t, ctx, client, config.WorldID)
	hostCaller := doormcp.Caller{BoardID: "board", PlayerID: 30, World: config.WorldID, Grant: "host", Play: true}
	hostOwner := mcpOwner(hostCaller)
	hostRuler := createTestRuler(t, ctx, client, hostOwner, "Gella")
	startHost := func() world.Scope {
		t.Helper()
		host, err := client.StartSession(ctx, world.RulerRef{WorldID: hostOwner.WorldID, OwnerID: hostOwner.OwnerID, RulerID: hostRuler.ID})
		if err != nil {
			t.Fatal(err)
		}
		return host
	}
	host := startHost()
	company := founderOrder(t, ctx, client, host, 0, "host-town", founder.Command{Kind: founder.ChooseTown, TownID: "stoneford-rise"})
	company = founderOrder(t, ctx, client, host, company.Revision, "draft", founder.Command{Kind: founder.BeginHero, Class: founder.Fighter})
	company = founderOrder(t, ctx, client, host, company.Revision, "hero", founder.Command{Kind: founder.SaveHero})
	founderOrder(t, ctx, client, host, company.Revision, "confirm", founder.Command{Kind: founder.Confirm})
	if err := client.EndSession(ctx, host); err != nil {
		t.Fatal(err)
	}

	proposal := world.PactCommand{Scope: visitor, CommandID: "offer", Action: "offer", Target: hostRuler.ID, Chest: true}
	offered, err := client.OrderPact(ctx, proposal)
	if err != nil || offered.Pact == nil || offered.Pact.Status != world.PactOffered {
		t.Fatalf("offline proposal = %+v, %v", offered, err)
	}
	if replay, err := client.OrderPact(ctx, proposal); err != nil || !reflect.DeepEqual(replay, offered) {
		t.Fatalf("proposal changed when repeated: %+v, %v", replay, err)
	}
	_, err = client.OrderPact(ctx, world.PactCommand{
		Scope: visitor, CommandID: "own-accept", Action: "accept", PactID: offered.Pact.ID, Revision: offered.Pact.Revision,
	})
	checkRemoteError(t, err, "pact_changed")
	hostMCP := connectRulerMCP(t, ctx, config.Socket, hostCaller)
	callRulerMCP(t, ctx, hostMCP, "start_session", map[string]any{"ruler_id": hostRuler.ID, "copy_to_bbs": false}, &host, false)
	var hostInbox world.MailPage
	callRulerMCP(t, ctx, hostMCP, "read_inbox", map[string]any{"session_id": host.SessionID}, &hostInbox, false)
	if !slices.ContainsFunc(hostInbox.Notices, func(n world.MailNotice) bool { return n.Subject == "Personal pact offered" }) {
		t.Fatalf("missing durable offline offer: %+v", hostInbox)
	}
	var accepted world.PactReceipt
	callRulerMCP(t, ctx, hostMCP, "pact_order", map[string]any{
		"session_id": host.SessionID, "command_id": "accept", "action": "accept",
		"pact_id": offered.Pact.ID, "expected_revision": offered.Pact.Revision,
	}, &accepted, false)
	if accepted.Pact == nil || accepted.Pact.Status != world.PactActive || !accepted.Pact.Chest {
		t.Fatalf("accepted pact = %+v", accepted)
	}
	var initialHostMap world.FrontierSurvey
	callRulerMCP(t, ctx, hostMCP, "survey_frontier", map[string]any{"session_id": host.SessionID}, &initialHostMap, false)
	callRulerMCP(t, ctx, hostMCP, "end_session", map[string]any{"session_id": host.SessionID}, nil, false)

	visit := world.RulerQueryScope{Scope: visitor, Target: hostRuler.ID}
	if access, err := client.AlliedAccess(ctx, visit); err != nil || access.Present || access.Chest || access.Temple {
		t.Fatalf("pact granted access remotely: %+v, %v", access, err)
	}
	for i, at := range testRoute(visitor.WorldID, travel.Home, frontier.Stoneford) {
		position, err := client.Travel(ctx, visitor)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.MoveOverland(ctx, world.TravelMove{
			Scope: visitor, CommandID: "visit-" + strconv.Itoa(i), Revision: position.Location.Revision, To: at,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if access, err := client.AlliedAccess(ctx, visit); err != nil || !access.Present || !access.Chest || !access.Temple {
		t.Fatalf("offline host facilities = %+v, %v", access, err)
	}
	_, err = client.OrderPact(ctx, world.PactCommand{
		Scope: visitor, CommandID: "endorsement", Action: "endorse", Target: hostRuler.ID, Text: "Led us home along the river.",
	})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := client.RulerProfile(ctx, visit)
	if err != nil || len(profile.Endorsements) != 1 || profile.Endorsements[0].Author.ID != visitor.RulerID {
		t.Fatalf("signed public endorsement = %+v, %v", profile, err)
	}
	ended, err := client.OrderPact(ctx, world.PactCommand{
		Scope: visitor, CommandID: "end", Action: "end", PactID: offered.Pact.ID, Revision: accepted.Pact.Revision,
	})
	if err != nil || ended.Pact.Status != world.PactEnded {
		t.Fatalf("offline pact end = %+v, %v", ended, err)
	}
	if access, err := client.AlliedAccess(ctx, visit); err != nil || access.Chest || access.Temple {
		t.Fatalf("revocation failed to update live access: %+v, %v", access, err)
	}

	stop()
	client, _, ctx = runTimedWorld(t, config)
	host = startHost()
	after, err := client.SurveyFrontier(ctx, host)
	if err != nil || !reflect.DeepEqual(initialHostMap, after) {
		t.Fatal("the visitor's travel changed the host's private map")
	}
	inbox, err := client.ListMail(ctx, host, 0, 20)
	if err != nil || !slices.ContainsFunc(inbox.Notices, func(n world.MailNotice) bool { return n.Subject == "Personal pact ended" }) {
		t.Fatalf("pact revocation was not delivered offline: %+v, %v", inbox, err)
	}
}
