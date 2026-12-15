package worker

import (
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
	"testing"
)

func TestNPCRegistry(t *testing.T) {
	cfg := testConfig(t)
	c, stop, ctx := runTimedWorld(t, cfg)
	scope := testSession(t, ctx, c, cfg.WorldID)
	_, err := c.StartOrchard(ctx, world.WestgateStart{Scope: scope, CommandID: "first", Approach: expedition.ApproachOrchardUpper})
	if err != nil {
		t.Fatal(err)
	}
	admin := connectRulerMCP(t, ctx, cfg.Socket, doormcp.Caller{BoardID: "board", PlayerID: 2, World: cfg.WorldID, Grant: "agent.admin", Admin: true})
	var list world.NPCList
	callRulerMCP(t, ctx, admin, "operator_list_npcs", map[string]any{}, &list, false)
	if len(list.NPCs) != 5 || list.NPCs[1].ID == list.NPCs[3].ID {
		t.Fatal(list)
	}
	var keeper world.OperatorNPC
	args := map[string]any{"npc_id": "keeper-halwen"}
	callRulerMCP(t, ctx, admin, "operator_inspect_npc", args, &keeper, false)
	if len(keeper.Instances) != 1 || len(keeper.Quests) != 2 || keeper.Instances[0].At != keeper.Post {
		t.Fatal(keeper)
	}
	args["revision"] = keeper.Revision
	args["name"] = "Keeper Moss"
	callRulerMCP(t, ctx, admin, "operator_edit_npc", args, &keeper, false)
	callRulerMCP(t, ctx, admin, "operator_edit_npc", args, nil, true)
	stop()
	c, _, ctx = runTimedWorld(t, cfg)
	list, err = c.OperatorNPCs(ctx, world.NPCQuery{WorldID: cfg.WorldID, ID: keeper.ID})
	if err != nil || len(list.NPCs) != 1 || list.NPCs[0].Name != "Keeper Moss" || list.NPCs[0].Instances[0].Name != "Keeper Halwen" {
		t.Fatal(list, err)
	}
	owner := world.OwnerRef{WorldID: cfg.WorldID, OwnerID: "neighbor"}
	other := createTestRuler(t, ctx, c, owner, "Neighbor")
	session, err := c.StartSession(ctx, world.RulerRef{WorldID: cfg.WorldID, OwnerID: owner.OwnerID, RulerID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.StartOrchard(ctx, world.WestgateStart{Scope: session, CommandID: "second", Approach: expedition.ApproachOrchardUpper})
	if err != nil {
		t.Fatal(err)
	}
	list, err = c.OperatorNPCs(ctx, world.NPCQuery{WorldID: cfg.WorldID, ID: keeper.ID})
	if err != nil || len(list.NPCs[0].Instances) != 2 {
		t.Fatal(list, err)
	}
	for _, a := range list.NPCs[0].Instances {
		if a.RulerID == session.RulerID && a.Name != "Keeper Moss" {
			t.Fatal(a)
		}
	}
}
