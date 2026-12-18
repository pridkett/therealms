package worker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func TestRulerOwnershipAndControllerHandoff(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 42)}
	other := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 41)}
	first := createTestRuler(t, ctx, client, owner, "Mara")
	second := createTestRuler(t, ctx, client, owner, "Isha")
	foreign := createTestRuler(t, ctx, client, other, "Asha")

	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner, Limit: 1})
	if err != nil || len(page.Rulers) != 1 || page.Next == "" || page.Rulers[0].ID == foreign.ID {
		t.Fatalf("first page = %+v, %v", page, err)
	}
	next, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner, After: page.Next})
	if err != nil || len(next.Rulers) != 1 || next.Rulers[0].ID == foreign.ID || next.Rulers[0].ID == page.Rulers[0].ID {
		t.Fatalf("next page = %+v, %v", next, err)
	}
	_, err = client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID})
	checkRemoteError(t, err, "selection_required")
	_, err = client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: foreign.ID})
	checkRemoteError(t, err, "wrong_owner")

	door, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	controller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: owner.WorldID, Grant: "agent-grant", Play: true}
	if verified := mcpOwner(controller); verified != owner {
		t.Fatalf("MCP and door owner differ: %+v != %+v", verified, owner)
	}
	original, err := client.SpendMovement(ctx, world.SpendMovement{Scope: door, CommandID: "walk", Amount: 12})
	if err != nil || original.Snapshot.RemainingMovement != 84 {
		t.Fatalf("door order = %+v, %v", original, err)
	}
	agentClient := connectRulerMCP(t, ctx, config.Socket, controller)
	callRulerMCP(t, ctx, agentClient, "start_session", map[string]any{"ruler_id": foreign.ID}, nil, true)
	var agent world.Scope
	callRulerMCP(t, ctx, agentClient, "start_session", map[string]any{"ruler_id": first.ID}, &agent, false)
	_, err = client.SpendMovement(ctx, world.SpendMovement{Scope: door, CommandID: "stale", ExpectedRevision: 1, Amount: 12})
	checkRemoteError(t, err, "invalid_session")
	if err := client.EndSession(ctx, door); err != nil {
		t.Fatal(err)
	}
	differentGrant := controller
	differentGrant.Grant = "different-grant"
	differentAgent := connectRulerMCP(t, ctx, config.Socket, differentGrant)
	callRulerMCP(t, ctx, differentAgent, "get_ruler", map[string]any{"session_id": agent.SessionID}, nil, true)
	var agentOrder world.Receipt
	callRulerMCP(t, ctx, agentClient, "spend_movement", map[string]any{
		"session_id": agent.SessionID, "command_id": "continue", "expected_revision": 1, "amount": 12,
	}, &agentOrder, false)
	if agentOrder.Snapshot.RemainingMovement != 72 || agentOrder.Snapshot.RulerID != first.ID {
		t.Fatalf("agent order = %+v", agentOrder)
	}
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: second.ID, PresenceLease: true}
	_, err = client.StartSession(ctx, ref)
	checkRemoteError(t, err, "active_mcp")
	callRulerMCP(t, ctx, agentClient, "end_session", map[string]any{"session_id": agent.SessionID}, nil, false)
	lone, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := client.Snapshot(ctx, lone)
	if err != nil || snapshot.RemainingMovement != 96 {
		t.Fatalf("other owned ruler's balance = %+v, %v", snapshot, err)
	}
}

func TestMCPFirstRulerLimits(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "play", Play: true}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	create := map[string]any{"name": "Wren", "request_id": "first"}
	setLimit := func(n int64) {
		t.Helper()
		if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: config.WorldID}, Limit: &n}); err != nil {
			t.Fatal(err)
		}
	}
	checkBlocked := func(agent *mcp.ClientSession, count int, reason string, args map[string]any) {
		t.Helper()
		var page world.RulerPage
		callRulerMCP(t, ctx, agent, "list_players", map[string]any{}, &page, false)
		if len(page.Rulers) != count || !strings.Contains(page.CreationBlockedReason, reason) {
			t.Errorf("roster = %+v, want %d rulers and reason containing %q", page, count, reason)
		}
		reply, err := agent.CallTool(ctx, &mcp.CallToolParams{Name: "create_player", Arguments: args})
		if err != nil || !reply.IsError || len(reply.Content) != 1 {
			t.Fatalf("create_player = %+v, %v", reply, err)
		}
		if msg, ok := reply.Content[0].(*mcp.TextContent); !ok || msg.Text != page.CreationBlockedReason {
			t.Errorf("creation refusal = %+v, want %q", reply.Content[0], page.CreationBlockedReason)
		}
	}

	setLimit(0)
	checkBlocked(agent, 0, "disabled", create)
	setLimit(1)
	var page world.RulerPage
	callRulerMCP(t, ctx, agent, "list_players", map[string]any{}, &page, false)
	if len(page.Rulers) != 0 || page.CreationBlockedReason != "" {
		t.Fatalf("expected an open, empty roster, got %+v", page)
	}
	var ruler, replay world.Ruler
	callRulerMCP(t, ctx, agent, "create_player", create, &ruler, false)
	callRulerMCP(t, ctx, agent, "create_player", create, &replay, false)
	if ruler.ID == "" || replay.ID != ruler.ID {
		t.Fatalf("first ruler = %+v, replay = %+v", ruler, replay)
	}
	checkBlocked(agent, 1, "ruler limit of 1", map[string]any{"name": "Teal", "request_id": "second"})
	var scope world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{}, &scope, false)
	if scope.RulerID != ruler.ID {
		t.Fatalf("started %+v, want %s", scope, ruler.ID)
	}

	one := int64(1)
	if err := client.UpdateRealm(ctx, world.UpdateRealm{ID: config.WorldID,
		Settings: &world.RealmSettings{Name: "Westgate", PlayerLimit: &one}}); err != nil {
		t.Fatal(err)
	}
	caller.PlayerID++
	other := connectRulerMCP(t, ctx, config.Socket, caller)
	checkBlocked(other, 0, "world", create)
}

func TestRulerLimitSerializesCreationAndAllowsOverrides(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "account-1"}
	zero, two := int64(0), int64(2)
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: owner.WorldID}, Limit: &two}); err != nil {
		t.Fatal(err)
	}
	first := createTestRuler(t, ctx, client, owner, "First")
	var group sync.WaitGroup
	outcomes := make(chan error, 2)
	for i := range 2 {
		group.Go(func() {
			_, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner,
				RequestID: strconv.Itoa(i), Name: "Contender"})
			outcomes <- err
		})
	}
	group.Wait()
	close(outcomes)
	success, rejected := 0, 0
	for err := range outcomes {
		if err == nil {
			success++
		} else {
			checkRemoteError(t, err, "ruler_limit")
			rejected++
		}
	}
	if success != 1 || rejected != 1 {
		t.Fatalf("creation race = %d accepted, %d rejected", success, rejected)
	}
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: owner.WorldID}, Limit: &zero}); err != nil {
		t.Fatal(err)
	}
	if again := createTestRuler(t, ctx, client, owner, "First"); again != first {
		t.Fatalf("creation replay changed after limit was lowered: %+v != %+v", again, first)
	}
	if _, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: owner}); err != nil {
		t.Fatal(err)
	}
	createTestRuler(t, ctx, client, owner, "Override")
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: owner, Inherit: true}); err != nil {
		t.Fatal(err)
	}
	_, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "after-inherit", Name: "After"})
	checkRemoteError(t, err, "ruler_limit")
}

func createTestRuler(t *testing.T, ctx context.Context, client *world.Client, owner world.OwnerRef, name string) world.Ruler {
	t.Helper()
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: name, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return ruler
}

type rulerMCPTransport struct {
	base   *http.Transport
	caller string
}

func (p rulerMCPTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(doormcp.CallerHeader, p.caller)
	return p.base.RoundTrip(r)
}

func connectRulerMCP(t *testing.T, ctx context.Context, path string, caller doormcp.Caller) *mcp.ClientSession {
	t.Helper()
	encoded, err := caller.Encode()
	if err != nil {
		t.Fatal(err)
	}
	base := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	t.Cleanup(base.CloseIdleConnections)
	client := mcp.NewClient(&mcp.Implementation{Name: "therealms-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: "http://world/mcp", HTTPClient: &http.Client{Transport: rulerMCPTransport{base: base, caller: encoded}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func requireToolRefusal(t *testing.T, ctx context.Context, agent *mcp.ClientSession, tool string, args map[string]any, want string) {
	t.Helper()
	reply, err := agent.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || !reply.IsError || len(reply.Content) == 0 {
		t.Fatalf("%s = %+v, %v", tool, reply, err)
	}
	if msg, ok := reply.Content[0].(*mcp.TextContent); !ok || !strings.Contains(msg.Text, want) {
		t.Fatalf("%s refusal = %+v, want %q", tool, reply.Content[0], want)
	}
}

func toolInputSchema(t *testing.T, ctx context.Context, agent *mcp.ClientSession, name string) string {
	t.Helper()
	for tool, err := range agent.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Name == name {
			return string(encodeFixture(t, tool.InputSchema))
		}
	}
	t.Fatalf("missing tool %s", name)
	return ""
}

func callRulerMCP(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any, dst any, wantError bool) {
	t.Helper()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || reply.IsError != wantError {
		t.Fatalf("%s = %+v, %v", name, reply, err)
	}
	if dst != nil {
		if err := json.Unmarshal(encodeFixture(t, reply.StructuredContent), dst); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCompanionOwnedRulers(t *testing.T) {
	config := testConfig(t)
	_, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "play", Play: true}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	callRulerMCP(t, ctx, agent, "create_player", map[string]any{"name": "Wren", "request_id": "first"}, nil, false)
	caller.Play = false
	reader := connectRulerMCP(t, ctx, config.Socket, caller)
	caller.PlayerID++
	other := connectRulerMCP(t, ctx, config.Socket, caller)
	var skill struct {
		Version int
		Tools   []string
	}
	callRulerMCP(t, ctx, reader, "companion_skill", map[string]any{}, &skill, false)
	if skill.Version != 1 || len(skill.Tools) != 2 {
		t.Fatal(skill)
	}
	for _, name := range skill.Tools {
		var report struct {
			Rulers []struct {
				Ruler  string
				Active bool
			}
		}
		callRulerMCP(t, ctx, reader, name, map[string]any{}, &report, false)
		if len(report.Rulers) != 1 || report.Rulers[0].Ruler != "Wren" || report.Rulers[0].Active {
			t.Fatal(report)
		}
		callRulerMCP(t, ctx, other, name, map[string]any{}, nil, true)
	}
}
