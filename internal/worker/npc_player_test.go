package worker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestNPCQuestionsStayWithRuler(t *testing.T) {
	cfg := testConfig(t)
	c, stop, ctx := runTimedWorld(t, cfg)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 71, World: cfg.WorldID, Grant: "orchard", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, c, owner, "Ada")
	agent := connectRulerMCP(t, ctx, cfg.Socket, caller)
	var scope world.Scope
	start := func(id string) map[string]any {
		callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": id}, &scope, false)
		return map[string]any{"session_id": scope.SessionID}
	}
	session := start(strings.TrimPrefix(ruler.ID, "ruler:"))
	inspect := map[string]any{"session_id": scope.SessionID, "npc_id": "keeper-halwen"}
	callRulerMCP(t, ctx, agent, "inspect_npc", inspect, nil, true)
	var entry world.WestgateReceipt
	var view world.TravelView
	callRulerMCP(t, ctx, agent, "get_overland", session, &view, false)
	var price int
	var tannery bool
	for _, site := range view.Sites {
		if site.ID == world.OrchardSite && site.At == expedition.OrchardGrounds {
			price = site.EntryCost
		}
		if site.ID == expedition.TannerySite && site.EntryCost > 0 {
			tannery = true
		}
	}
	if price <= 1 || !tannery {
		t.Fatalf("site quotes: %+v", view.Sites)
	}
	req := map[string]any{"session_id": scope.SessionID, "command_id": "arrival", "site": world.OrchardSite, "approach": "orchard-upper"}
	requireToolRefusal(t, ctx, agent, "start_expedition", req, "confirmed_entry_cost")
	req["confirmed_entry_cost"] = price + 1
	requireToolRefusal(t, ctx, agent, "start_expedition", req, "confirmed_entry_cost")
	req["confirmed_entry_cost"] = price
	callRulerMCP(t, ctx, agent, "start_expedition", req, &entry, false)
	var inside world.TravelView
	callRulerMCP(t, ctx, agent, "get_overland", session, &inside, false)
	if len(entry.Scene.Tiles) != 0 || len(entry.Scene.Recent) != 0 || len(entry.Scene.Actors) == 0 {
		t.Fatal("expected compact entry with visible figures")
	}
	if inside.Location.EntryCost != price || entry.EntryCost != price || inside.Remaining != entry.Scene.Remaining || entry.Scene.Remaining != view.Remaining-price {
		t.Fatal("entry did not debit the quoted cost exactly once")
	}
	var contacts npcContacts
	callRulerMCP(t, ctx, agent, "list_known_npcs", session, &contacts, false)
	if len(contacts.NPCs) != 3 {
		t.Fatal(contacts)
	}
	var v npcView
	callRulerMCP(t, ctx, agent, "inspect_npc", inspect, &v, false)
	if v.Name != "Keeper Halwen" || len(v.Actions) != 2 || v.Revision != entry.Scene.Revision {
		t.Fatal(v)
	}
	order := map[string]any{"session_id": scope.SessionID, "site": v.Site, "expected_revision": v.Revision, "command_id": "question", "order": v.Actions[0]}
	var answer, replay world.WestgateReceipt
	callRulerMCP(t, ctx, agent, "act", order, &answer, false)
	callRulerMCP(t, ctx, agent, "act", order, &replay, false)
	if !reflect.DeepEqual(answer, replay) || len(answer.Events) != 1 || answer.Events[0].Title != "Keeper Halwen" {
		t.Fatal(answer.Events)
	}
	order["command_id"] = "again"
	order["expected_revision"] = answer.Scene.Revision
	callRulerMCP(t, ctx, agent, "act", order, nil, true)
	callRulerMCP(t, ctx, agent, "end_session", session, nil, false)
	stop()
	c, _, ctx = runTimedWorld(t, cfg)
	agent = connectRulerMCP(t, ctx, cfg.Socket, caller)
	session = start(ruler.ID)
	var journal npcJournal
	callRulerMCP(t, ctx, agent, "get_social_journal", session, &journal, false)
	if len(journal.Entries) != 1 || journal.Entries[0].Reply != answer.Events[0].Text {
		t.Fatal(journal)
	}
	var scene world.WestgateScene
	callRulerMCP(t, ctx, agent, "get_scene", map[string]any{"session_id": scope.SessionID, "site": world.OrchardSite}, &scene, false)
	for _, action := range scene.Actions {
		if action.Kind == expedition.AskCrossing {
			t.Fatal("question repeated")
		}
	}
	callRulerMCP(t, ctx, agent, "end_session", session, nil, false)
	other := createTestRuler(t, ctx, c, owner, "Bert")
	session = start(other.ID)
	callRulerMCP(t, ctx, agent, "get_social_journal", session, &journal, false)
	if len(journal.Entries) != 0 {
		t.Fatal("another ruler's journal leaked")
	}
	callRulerMCP(t, ctx, agent, "list_known_npcs", session, &contacts, false)
	if len(contacts.NPCs) != 0 {
		t.Fatal("another ruler's contacts leaked")
	}
}
