package worker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestNPCReportAfterRescue(t *testing.T) {
	cfg := testConfig(t)
	c, stop, ctx := runTimedWorld(t, cfg)
	source := orchardSource(t, "1.3.0", "Drowned Orchard", "The stair is clear.", []string{"rain-marks"})
	if _, err := c.InstallOrchardPack(ctx, world.OrchardPackInstall{WorldID: cfg.WorldID, Source: source}); err != nil {
		t.Fatal(err)
	}
	scope := testSession(t, ctx, c, cfg.WorldID)
	enter := func(id string) world.WestgateScene {
		r, err := c.StartOrchard(ctx, world.WestgateStart{Scope: scope, CommandID: id, Approach: expedition.ApproachOrchardUpper})
		if err != nil {
			t.Fatal(err)
		}
		return r.Scene
	}
	scene := enter("first")
	if _, err := c.Converse(ctx, world.ConversationOrder{Scope: scope, Conversation: world.Conversation{NPC: keeper, CommandID: "pledge", Action: "promise_rescue"}}); err != nil {
		t.Fatal(err)
	}
	var last world.WestgateOrder
	act := func(kind expedition.Action, target string, x, y int) []expedition.Event {
		t.Helper()
		last = world.WestgateOrder{Scope: scope, CommandID: fmt.Sprintf("step-%d", scene.Revision), Revision: scene.Revision, Order: expedition.Command{Kind: kind, Target: target, At: expedition.Point{X: x, Y: y}}}
		r, err := c.OrderOrchard(ctx, last)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		scene = r.Scene
		return r.Events
	}
	end := func() { act(expedition.EndTurn, "", 0, 0) }
	act(expedition.OfferSafePassage, "orchard-keeper", 0, 0)
	act(expedition.Move, "", 8, 5)
	end()
	act(expedition.TurnWinch, expedition.OrchardSpillway, 0, 0)
	for i, y := range []int{3, 7} {
		end()
		act(expedition.Move, "", 10, y)
		act(expedition.Escort, fmt.Sprintf("pruner-%d", i+1), 0, 0)
	}
	for i := 0; i < 9; i++ {
		safe := 0
		for _, a := range scene.Actors {
			if a.Crew == expedition.Safe {
				safe++
			}
		}
		if safe == 2 {
			break
		}
		end()
	}
	act(expedition.Move, "", 8, 5)
	end()
	act(expedition.Move, "", 3, 5)
	end()
	act(expedition.Leave, "", 0, 0)
	if scene.Result == nil || !scene.Result.HarvestReady {
		t.Fatal("rescue incomplete")
	}
	if _, err := c.OrderOrchard(ctx, last); err != nil {
		t.Fatal(err)
	}
	stop()
	c, _, ctx = runTimedWorld(t, cfg)
	scope = reconnectSiteRuler(t, ctx, c, scope)
	admin := connectRulerMCP(t, ctx, cfg.Socket, doormcp.Caller{BoardID: "board", PlayerID: 2, World: cfg.WorldID, Grant: "agent.admin", Admin: true})
	var memories world.NPCMemories
	callRulerMCP(t, ctx, admin, "operator_list_npc_memories", map[string]any{"npc_id": "keeper-halwen"}, &memories, false)
	if len(memories.Entries) != 1 || memories.Entries[0].SenderName != "Anet" || memories.Entries[0].Revision != scene.Revision || memories.Entries[0].RulerID != scope.RulerID {
		t.Fatal(memories)
	}
	view, e := c.Social(ctx, world.SocialRequest{WorldID: cfg.WorldID, SocialQuery: world.SocialQuery{NPC: keeper, Ruler: scope.RulerID}})
	if e != nil || len(view.Bonds) != 1 || view.Bonds[0].Promise != "" || view.Bonds[0].Trust != 35 {
		t.Fatal(view, e)
	}
	scene = enter("return")
	if events := act(expedition.AskCrew, "orchard-keeper", 0, 0); !strings.Contains(events[0].Text, "Anet told me") {
		t.Fatal(events)
	}
	owner := world.OwnerRef{WorldID: cfg.WorldID, OwnerID: "neighbor"}
	other := createTestRuler(t, ctx, c, owner, "Visitor")
	var err error
	scope, err = c.StartSession(ctx, world.RulerRef{WorldID: cfg.WorldID, OwnerID: owner.OwnerID, RulerID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	scene = enter("visitor")
	if events := act(expedition.AskCrew, "orchard-keeper", 0, 0); strings.Contains(events[0].Text, "Anet") {
		t.Fatal(events)
	}
}
