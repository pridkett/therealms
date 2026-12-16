package worker

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestRosterMCPRollAndDraftReplay(t *testing.T) {
	cfg := testConfig(t)
	client, _, ctx := runTimedWorld(t, cfg)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 7, World: cfg.WorldID, Grant: "editor", Play: true}
	ruler := createTestRuler(t, ctx, client, mcpOwner(caller), "Mara")
	agent := connectRulerMCP(t, ctx, cfg.Socket, caller)
	var session world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &session, false)
	var state founderMCPState
	order := func(id string, cmd any) map[string]any {
		return map[string]any{"session_id": session.SessionID, "command_id": id, "expected_revision": state.Revision, "order": cmd}
	}
	act := func(input map[string]any) {
		t.Helper()
		var result founderMCPReceipt
		callRulerMCP(t, ctx, agent, "founder_act", input, &result, false)
		state = result.State
	}
	const kinds = "choose_town, begin_hero, update_draft, roll_attributes, save_hero, cancel_draft, remove_hero, reorder, change_appearance, confirm"
	schema := toolInputSchema(t, ctx, agent, "founder_act")
	if !strings.Contains(schema, kinds) {
		t.Fatalf("missing founder actions in schema %s", schema)
	}
	requireToolRefusal(t, ctx, agent, "founder_act", order("unknown", rosterCommand{Kind: "start"}), kinds)
	act(order("town", rosterCommand{Kind: founder.ChooseTown, TownID: "westgate-ford"}))
	act(order("begin", rosterCommand{Kind: founder.BeginHero, Class: founder.Fighter}))
	callRulerMCP(t, ctx, agent, "founder_act", order("bad", map[string]any{"kind": "roll_attributes", "seed": 5}), nil, true)
	roll := order("roll", rosterCommand{Kind: founder.RollAttributes})
	act(roll)
	first := state
	act(roll)
	if !reflect.DeepEqual(first, state) {
		t.Fatal("roll retry changed draft")
	}
	state.Pending.Name = "Wren"
	act(order("edit", rosterCommand{Kind: founder.UpdateDraft, Draft: state.Pending}))
	act(order("save", rosterCommand{Kind: founder.SaveHero}))
	if len(state.Heroes) != 1 || state.Heroes[0].Name != "Wren" || state.Heroes[0].ID == "" {
		t.Fatal(state)
	}

	act(order("second", rosterCommand{Kind: founder.BeginHero, Class: founder.Fighter}))
	draft := *state.Pending
	draft.Name, draft.Gender = "", founder.Male
	callRulerMCP(t, ctx, agent, "founder_act", order("invalid", rosterCommand{Kind: founder.SaveHero, Draft: &draft}), nil, true)
	draft.Name = "Reed"
	save := order("inline", rosterCommand{Kind: founder.SaveHero, Draft: &draft})
	act(save)
	act(save)
	if state.Pending != nil || len(state.Heroes) != 2 || state.Heroes[1].Name != draft.Name || state.Heroes[1].Gender != draft.Gender {
		t.Fatalf("inline draft was not saved exactly once: %+v", state)
	}
	act(order("reopen", rosterCommand{Kind: founder.BeginHero, HeroID: state.Heroes[1].ID}))
	state.Pending.Gender = founder.Female
	requireToolRefusal(t, ctx, agent, "founder_act", order("locked", rosterCommand{Kind: founder.SaveHero, Draft: state.Pending}), "only an operator")
}

func TestRosterMCPViews(t *testing.T) {
	h := founder.Hero{ID: "hero-1", Name: "Wren", Level: 2, Class: founder.Fighter, HP: 9,
		Appearance: founder.Appearance{Face: "round", Seed: 9123}, Readied: &founder.ReadiedGear{Instance: "hidden", Seed: 9123},
		Gear: founder.Kit{Name: "Issued", ID: "hidden"}, Location: "hidden", KnownSpells: []founder.Spell{"hidden"}}
	s := founder.State{Heroes: []founder.Hero{h}, Pending: &founder.Draft{Appearance: h.Appearance}, NextHero: 9123}
	roster := rosterState(s)
	edited := rosterCommand{Kind: founder.UpdateDraft, Draft: roster.Pending}.command()
	prepareRosterOrder(&edited, s)
	if edited.Draft.Appearance != h.Appearance {
		t.Fatal("editor dropped stored appearance")
	}
	offer := world.RecruitmentView{Offer: &world.RecruitOffer{Source: "hidden", Hero: h, Revision: 5}, Rerolls: 9, Ceiling: 23}
	recruit := visibleRecruitment(offer)
	if recruit.Rerolls != nil || recruit.Offer.Hero.Gear.Name != "Issued" || recruit.Offer.Hero.ID != h.ID {
		t.Fatal(recruit)
	}
	guild := visibleGuild(world.GuildInstruction{Hall: &world.PublicRuler{}, Lessons: []world.GuildLesson{{Hero: h, MinimumXP: 9123}}})
	item := world.EquipmentItem{ID: "westgate:9123:hidden", Seed: 9123, Owner: "hidden", Rank: 2, Enchantment: "hidden", Investor: "hidden", Revision: 5}
	v := world.TownChest{Allowed: true, Stored: []world.ChestEntry{{Item: item, Depositor: world.PublicRuler{Name: "Mara"}}}}
	chest := visibleChest("here", v)
	if !chest.Stored[0].Enchanted || chest.Stored[0].Depositor != "Mara" {
		t.Fatal(chest)
	}
	v.Allowed = false
	if denied := visibleChest("here", v); denied.Stored != nil || denied.At != nil {
		t.Fatal(denied)
	}
	for _, view := range []any{roster, recruit, guild, chest} {
		raw := string(encodeFixture(t, view))
		for _, secret := range []string{`"hidden"`, ":9123", `"seed"`, "next_hero", "minimum_experience", "level_ceiling"} {
			if strings.Contains(raw, secret) {
				t.Fatalf("exposed %s in %s", secret, raw)
			}
		}
	}
	if s.Heroes[0].Appearance.Seed != 9123 || h.Readied.Seed != 9123 {
		t.Fatal("native record changed")
	}
}

func TestRosterMCPItemSelections(t *testing.T) {
	cfg := testConfig(t)
	client, stop, ctx := runTimedWorld(t, cfg)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 8, World: cfg.WorldID, Grant: "inventory", Play: true}
	ruler, scope := foundRecruitTown(t, ctx, client, mcpOwner(caller), "Mara", "westgate-ford", 1)
	stop()
	editCampFixture(t, cfg, func(ctx context.Context, tx *sql.Tx) error {
		return recoverWestgateEquipment(ctx, tx, scope, 9123, expedition.Item{ID: founder.MillwrightHook}, expedition.State{})
	})
	_, _, ctx = runTimedWorld(t, cfg)
	agent := connectRulerMCP(t, ctx, cfg.Socket, caller)
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scope, false)
	args := map[string]any{"session_id": scope.SessionID}
	var gear gearMCPView
	callRulerMCP(t, ctx, agent, "get_equipment", args, &gear, false)
	raw := westgateEquipmentID(9123, founder.MillwrightHook)
	if len(gear.Items) != 1 || gear.Items[0].ID == raw || gear.Members[0].Points != nil {
		t.Fatalf("%+v", gear)
	}
	ready := map[string]any{"session_id": scope.SessionID, "command_id": "ready", "action": "ready",
		"item_id": raw, "hero_id": gear.Members[0].Hero.ID,
		"expected_item_revision": gear.Items[0].Revision, "expected_company_revision": gear.Revision}
	callRulerMCP(t, ctx, agent, "equipment_order", ready, nil, true)
	ready["item_id"] = gear.Items[0].ID
	var receipt gearMCPReceipt
	callRulerMCP(t, ctx, agent, "equipment_order", ready, &receipt, false)
	if !receipt.View.Items[0].Readied || receipt.View.Members[0].Points == nil {
		t.Fatal(receipt)
	}
	var chest chestMCPView
	callRulerMCP(t, ctx, agent, "get_town_chest", args, &chest, false)
	for _, action := range []string{"deposit", "withdraw"} {
		var item giftMCPItem
		if action == "deposit" {
			item = chest.Deposit[0]
		} else {
			item = chest.Stored[0]
		}
		transfer := map[string]any{"session_id": scope.SessionID, "command_id": action, "action": action, "town_origin": chest.Origin, "at": chest.At,
			"item_id":                item.ID,
			"expected_item_revision": item.Revision, "expected_company_revision": chest.Revision}
		if action == "withdraw" {
			transfer["hero_id"] = gear.Members[0].Hero.ID
		}
		var done, replay chestMCPReceipt
		callRulerMCP(t, ctx, agent, "town_chest_order", transfer, &done, false)
		callRulerMCP(t, ctx, agent, "town_chest_order", transfer, &replay, false)
		if !reflect.DeepEqual(done, replay) || done.Transfer.Name != gear.Items[0].Name {
			t.Fatal(done, replay)
		}
		chest = done.Chest
	}
}
