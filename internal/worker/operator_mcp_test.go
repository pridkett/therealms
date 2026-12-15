package worker

import (
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
)

func TestPlayerMCPDoesNotExposeOperatorTools(t *testing.T) {
	config := testConfig(t)
	_, _, ctx := runTimedWorld(t, config)
	session := connectRulerMCP(t, ctx, config.Socket, doormcp.Caller{
		BoardID: "board", PlayerID: 1, World: config.WorldID, Grant: "read-and-play", Play: true,
	})
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(tool.Name, "operator_") {
			t.Errorf("player surface exposes %s", tool.Name)
		}
	}
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "operator_edit_character", Arguments: map[string]any{"ruler_id": "player", "hero_id": "hero", "revision": 1, "name": "Changed"},
	})
	if err == nil && !reply.IsError {
		t.Fatal("ordinary player credential invoked an operator tool")
	}
}

func TestBrokerOperatorToolsOnPlayerSocket(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter, founder.Ranger})
	admin := connectRulerMCP(t, ctx, config.Socket, doormcp.Caller{
		BoardID: "board", PlayerID: 2, World: config.WorldID, Grant: "agent.admin", Admin: true,
	})
	seen := map[string]bool{}
	for tool, err := range admin.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != (!slices.Contains([]string{"operator_edit_character", "operator_edit_npc", "operator_set_npc_behavior", "operator_seed_rumor", "operator_edit_npc_memory", "operator_set_inference_policy", "operator_test_inference_provider"}, tool.Name)) {
			t.Errorf("bad permission hint for %s", tool.Name)
		}
		seen[tool.Name] = true
	}
	if len(seen) != 27 || !seen["operator_list_npc_memories"] || !seen["operator_list_npcs"] || !seen["operator_inspect_npc"] || !seen["operator_edit_npc"] || !seen["operator_list_rulers"] || !seen["operator_inspect_ruler"] || !seen["operator_inspect_character"] || !seen["operator_edit_character"] {
		t.Fatalf("admin catalog: %v", seen)
	}
	reply, err := admin.CallTool(ctx, &mcp.CallToolParams{Name: "list_players", Arguments: map[string]any{}})
	if err == nil && !reply.IsError {
		t.Fatal("admin-only caller used a player tool")
	}
	args := map[string]any{"ruler_id": ref.RulerID, "hero_id": company.Heroes[0].ID}
	var view operatorMCPCharacterView
	callRulerMCP(t, ctx, admin, "operator_inspect_character", args, &view, false)
	if !view.Active || len(view.Warnings) == 0 {
		t.Fatal("missing active warning")
	}
	args["name"], args["revision"] = "Rhea", view.Revision
	callRulerMCP(t, ctx, admin, "operator_edit_character", args, nil, true)
	args["acknowledge_active"] = true
	callRulerMCP(t, ctx, admin, "operator_edit_character", args, nil, false)
	callRulerMCP(t, ctx, admin, "operator_edit_character", args, nil, true)
	saved, err := client.Founder(ctx, scope)
	if err != nil || saved.Heroes[0].Name != "Rhea" {
		t.Fatalf("player did not see admin edit: %v", err)
	}
}
