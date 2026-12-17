package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestMCPControllerContinuesTheNativeWestgateTurn(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "agent", Play: true}
	other := doormcp.Caller{BoardID: caller.BoardID, PlayerID: 44, World: config.WorldID, Grant: "other", Play: true}
	owner, foreign := mcpOwner(caller), mcpOwner(other)
	ruler := createTestRuler(t, ctx, client, owner, "Mara")
	second := createTestRuler(t, ctx, client, foreign, "Kem")
	human, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	entered, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: human, CommandID: "native-entry", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	original := entered.Scene
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	secondAgent := connectRulerMCP(t, ctx, config.Socket, other)
	var active, separate world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &active, false)
	callRulerMCP(t, ctx, secondAgent, "start_session", map[string]any{"ruler_id": ruler.ID}, nil, true)
	callRulerMCP(t, ctx, secondAgent, "start_session", map[string]any{"ruler_id": second.ID}, &separate, false)
	var scene mcpScene
	session := map[string]any{"session_id": active.SessionID}
	session["full_scene"] = true
	callRulerMCP(t, ctx, agent, "get_scene", session, &scene, false)
	delete(session, "full_scene")
	if !reflect.DeepEqual(projectScene(original), scene) {
		t.Fatal("the initial MCP scene differs from the native scene")
	}
	callRulerMCP(t, ctx, secondAgent, "get_scene", session, nil, true)
	find := func(kind expedition.Action) expedition.Command {
		t.Helper()
		i := slices.IndexFunc(scene.Actions, func(c expedition.Command) bool { return c.Kind == kind })
		if i < 0 {
			t.Fatalf("action %q is missing in scene revision %d", kind, scene.Revision)
		}
		return scene.Actions[i]
	}
	var compact mcpScene
	callRulerMCP(t, ctx, agent, "get_scene", session, &compact, false)
	if len(compact.Moves) == 0 || len(compact.Tiles) > 0 || len(compact.Actors) != len(scene.Actors) || compact.CostUnit != "action_points" {
		t.Fatal("expected compact scene with visible roster and movement prices")
	}
	move := find(expedition.Move)
	var path expedition.MovePreview
	callRulerMCP(t, ctx, agent, "preview_move", map[string]any{
		"session_id": active.SessionID, "expected_revision": original.Revision, "at": move.At,
	}, &path, false)
	if move.Cost == nil || *move.Cost != path.Cost || path.Cost < 1 || len(path.Steps) == 0 {
		t.Fatalf("preview = %+v", path)
	}

	order := map[string]any{
		"session_id": active.SessionID, "expected_revision": original.Revision,
		"command_id": "agent-wedge", "order": find(expedition.WedgeChain),
	}
	var receipt, replay mcpReceipt
	callRulerMCP(t, ctx, secondAgent, "act", order, nil, true)
	_, err = client.OrderWestgate(ctx, world.WestgateOrder{
		Scope: human, CommandID: "old-controller", Revision: original.Revision, Order: find(expedition.WedgeChain),
	})
	checkRemoteError(t, err, "invalid_session")
	callRulerMCP(t, ctx, agent, "act", order, &receipt, false)
	callRulerMCP(t, ctx, agent, "act", order, &replay, false)
	if !reflect.DeepEqual(receipt, replay) || len(receipt.Events) != 1 || receipt.Events[0].Kind != "chain_wedged" {
		t.Fatalf("retry = %+v, original = %+v", replay, receipt)
	}
	if !receipt.Scene.PartialActors || len(receipt.Scene.Moves) == 0 || len(receipt.Scene.Tiles) != 0 || len(receipt.Scene.Recent) != 0 || len(receipt.Scene.Actions) == 0 {
		t.Fatal("act should return events and legal orders without the map or repeated history")
	}
	var refreshed mcpScene
	callRulerMCP(t, ctx, agent, "get_scene", map[string]any{"session_id": active.SessionID, "full_scene": true}, &refreshed, false)
	compactBytes, fullBytes := len(encodeFixture(t, receipt)), len(encodeFixture(t, refreshed))
	t.Logf("act receipt %d bytes, full scene %d bytes", compactBytes, fullBytes)
	if len(refreshed.Tiles) == 0 || refreshed.Revision != receipt.Scene.Revision || compactBytes >= fullBytes/2 {
		t.Fatal("get_scene should recover the same revision with the full map")
	}
	order["full_scene"] = true
	var expanded mcpReceipt
	callRulerMCP(t, ctx, agent, "act", order, &expanded, false)
	if !reflect.DeepEqual(expanded.Scene, refreshed) || !reflect.DeepEqual(expanded.Events, receipt.Events) {
		t.Fatal("requesting the full receipt must replay the original action without advancing the scene")
	}
	delete(order, "full_scene")
	scene = receipt.Scene
	order["command_id"], order["order"] = "agent-end-turn", find(expedition.EndTurn)
	callRulerMCP(t, ctx, agent, "act", order, nil, true)
	order["expected_revision"] = scene.Revision
	var advanced mcpReceipt
	callRulerMCP(t, ctx, agent, "act", order, &advanced, false)
	if advanced.Scene.Round <= original.Round || advanced.Scene.Remaining != 87 {
		t.Fatalf("agent did not finish the existing turn: %+v", advanced.Scene)
	}

	var otherEntry mcpReceipt
	callRulerMCP(t, ctx, secondAgent, "start_expedition", map[string]any{
		"session_id": separate.SessionID, "command_id": "agent-wedge",
		"confirmed_entry_cost": 9, "approach": "loading", "party_size": 4,
	}, &otherEntry, false)
	if otherEntry.Scene.Approach != expedition.ApproachLoading || otherEntry.Scene.Revision != 1 || otherEntry.Scene.Remaining != 87 {
		t.Fatalf("independent agent entry = %+v", otherEntry.Scene)
	}
	var round mcpReceipt
	callRulerMCP(t, ctx, secondAgent, "act", map[string]any{"session_id": separate.SessionID, "command_id": "finish-round", "expected_revision": otherEntry.Scene.Revision, "order": map[string]any{"kind": "end_round"}}, &round, false)
	if round.Scene.Round <= otherEntry.Scene.Round {
		t.Fatal("end_round did not advance the party")
	}
	var full mcpScene
	callRulerMCP(t, ctx, agent, "get_scene", map[string]any{"session_id": active.SessionID, "full_scene": true}, &full, false)
	callRulerMCP(t, ctx, agent, "end_session", session, nil, false)
	resumed, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	if fromDoor, err := client.Westgate(ctx, resumed); err != nil || !reflect.DeepEqual(projectScene(fromDoor), full) {
		t.Fatalf("native scene did not resume the MCP turn: %v", err)
	}
}

func TestMCPHiddenValuesDoNotChangeEncounterResponses(t *testing.T) {
	views := func(secret int) string {
		a := expedition.Actor{ID: "foe", Team: expedition.Foes, HP: 5, MaxHP: 8, AP: secret, Defense: secret,
			Perception: secret, GuardAP: secret, SpellPenalty: secret, Founder: &expedition.FounderLoadout{
				StrengthSave: secret, Aim: secret, WeaponSeed: int64(secret), TrapSkill: secret},
			Control: &expedition.ControlEffect{Spell: expedition.CharmPerson, TurnsLeft: 2, Caster: string(rune(secret))}}
		event := expedition.Event{Kind: "trap", Check: &expedition.SkillCheck{Bonus: secret}}
		s := world.WestgateScene{Actors: []expedition.Actor{a}, Recent: []expedition.Event{event, {Kind: "control_resisted", Amount: secret}, {Kind: "guard", Amount: secret}}, Result: &expedition.Result{Items: []expedition.Item{{Name: "Ring", Seed: int64(secret)}}}}
		d := world.Duel{Scene: &s}
		v := []any{projectScene(s), projectFigure(a, s.Active), projectReceipt(world.WestgateReceipt{Scene: s, Events: s.Recent}),
			projectDuel(d), projectDuelReceipt(world.DuelReceipt{Duel: d, Events: s.Recent}), projectTravelReceipt(world.TravelReceipt{Ambush: &s})}
		if s.Recent[0].Check == nil || s.Actors[0].Founder == nil {
			t.Fatal("projection altered persisted data")
		}
		return string(encodeFixture(t, v))
	}
	if views(0) != views(73) {
		t.Fatal("private details changed a public response")
	}
}
