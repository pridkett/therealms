package worker

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/therealms/world"
)

func (t operatorTools) registerNPCs(server *mcp.Server, id string) {
	mcp.AddTool(server, operatorMCPTool("operator_list_npc_memories", "Read reports delivered to this NPC, optionally about one ruler. Follow next_cursor while more is true.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in world.NPCMemoryFilter) (*mcp.CallToolResult, world.NPCMemories, error) {
			out, err := t.memories(ctx, world.NPCMemoryQuery{WorldID: id, NPCMemoryFilter: in})
			return nil, out, operatorToolError(err)
		})
	mcp.AddTool(server, operatorMCPTool("operator_list_npcs", "List the realm's Orchard cast, posts and quest roles.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct{}) (*mcp.CallToolResult, world.NPCList, error) {
			out, err := t.npcs(ctx, world.NPCQuery{WorldID: id})
			return nil, out, operatorToolError(err)
		})
	mcp.AddTool(server, operatorMCPTool("operator_inspect_npc", "Inspect a post, active encounter positions, quests and name revision.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
			ID string `json:"npc_id"`
		}) (*mcp.CallToolResult, world.OperatorNPC, error) {
			if in.ID == "" {
				return nil, world.OperatorNPC{}, errInput
			}
			out, err := t.npcs(ctx, world.NPCQuery{WorldID: id, ID: in.ID})
			if err != nil {
				return nil, world.OperatorNPC{}, operatorToolError(err)
			}
			if len(out.NPCs) != 1 {
				return nil, world.OperatorNPC{}, errInput
			}
			return nil, out.NPCs[0], nil
		})
	mcp.AddTool(server, operatorMCPTool("operator_edit_npc", "Rename an NPC for future visits using its inspected revision. Saved visits keep their cast.", false),
		func(ctx context.Context, _ *mcp.CallToolRequest, in world.NPCRename) (*mcp.CallToolResult, world.OperatorNPC, error) {
			out, err := t.editNPC(ctx, world.NPCEdit{WorldID: id, NPCRename: in})
			return nil, out, operatorToolError(err)
		})
}
