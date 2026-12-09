package worker

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/doorgames-common/doormcp"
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
