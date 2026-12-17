package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func duelTestFixture(t *testing.T) (sharedWestgateFixture, world.Scope, world.Scope) {
	t.Helper()
	config, clock := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	leadOwner := mcpOwner(doormcp.Caller{BoardID: "board", PlayerID: 41, World: config.WorldID, Grant: "first", Play: true})
	lr := createTestRuler(t, ctx, client, leadOwner, "Alice")
	lead, e := client.StartSession(ctx, world.RulerRef{WorldID: leadOwner.WorldID, OwnerID: leadOwner.OwnerID, RulerID: lr.ID})
	if e != nil {
		t.Fatal(e)
	}
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "duel-ruler", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Isha")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	guest, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	buildWestgateCompany(t, ctx, client, lead, []founder.Class{founder.Wizard, founder.Fighter})
	for i, hex := range []travel.Hex{{Q: 1}, travel.Home} {
		at, err := client.Travel(ctx, guest)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: guest, CommandID: fmt.Sprintf("duel-road-%d", i), Revision: at.Location.Revision, To: hex,
		}); err != nil {
			t.Fatal(err)
		}
	}
	buildWestgateCompany(t, ctx, client, guest, []founder.Class{founder.Fighter, founder.Fighter, founder.Fighter})
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		company, err := founder.Load(ctx, tx, founderRuler(lead))
		if err != nil {
			return err
		}
		for i, hero := range company.Heroes {
			if hero.Class == founder.Wizard {
				company.Heroes[i].Prepared = []founder.PreparedUse{
					{Spell: founder.Spell(expedition.CharmPerson), Prepared: 1, Remaining: 1},
					{Spell: founder.Spell(expedition.DominatePerson), Prepared: 1, Remaining: 1},
				}
			}
		}
		_, err = founder.Save(ctx, tx, founderRuler(lead), company)
		return err
	})
	return sharedWestgateFixture{config: config, clock: clock, caller: caller, guest: ref,
		leader: world.RulerRef{WorldID: lead.WorldID, OwnerID: lead.OwnerID, RulerID: lead.RulerID}}, lead, guest
}

func duelOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, match world.Duel, command, action string, order *expedition.Command) world.DuelReceipt {
	t.Helper()
	out, err := client.OrderDuel(ctx, world.DuelCommand{
		DuelQuery: world.DuelQuery{Scope: scope, ID: match.ID}, CommandID: command,
		Revision: match.Revision, Action: action, Terms: match.Terms, Order: order,
	})
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return out
}

func duelOffer(t *testing.T, ctx context.Context, client *world.Client, lead world.Scope, other, command string, terms world.DuelTerms) world.Duel {
	t.Helper()
	out, err := client.OrderDuel(ctx, world.DuelCommand{
		DuelQuery: world.DuelQuery{Scope: lead}, CommandID: command, Action: "offer", Target: other, Terms: terms,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Duel
}

func stagedDuelPositions(t *testing.T, f sharedWestgateFixture, lead world.Scope, id string) (wizard, charmed, dominated, spare string) {
	t.Helper()
	editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
		match, err := loadDuel(ctx, tx, lead, id)
		if err != nil {
			return err
		}
		positions := []expedition.Point{{X: 6, Y: 6}, {X: 7, Y: 6}, {X: 7, Y: 7}}
		i := 0
		for n := range match.Battle.Actors {
			a := &match.Battle.Actors[n]
			if a.RulerID == lead.RulerID && a.Kind == "wizard" {
				wizard, a.At, a.AP, a.MaxAP = a.ID, expedition.Point{X: 5, Y: 6}, 9, 9
				continue
			}
			if a.RulerID == lead.RulerID {
				a.At = expedition.Point{X: 4, Y: 6}
				continue
			}
			a.At, a.Defense = positions[i], 1
			a.Founder.WisdomSave = -20
			switch i {
			case 0:
				charmed = a.ID
				a.Founder.Weapon.DamageSides, a.Founder.DamageBonus = 1, 0
			case 1:
				dominated = a.ID
			case 2:
				spare = a.ID
			}
			i++
		}
		order := []string{wizard, charmed, dominated, spare}
		for _, a := range match.Battle.Actors {
			if !slices.Contains(order, a.ID) {
				order = append(order, a.ID)
			}
		}
		match.Battle.Initiative = order
		match.Battle.Active, match.Battle.Turn, match.Battle.Seed = wizard, 0, 2
		return match.save(ctx, tx, lead.WorldID)
	})
	return wizard, charmed, dominated, spare
}

func TestDuelConsentSpellControlAndEscrowThroughNativeAndMCP(t *testing.T) {
	f, lead, guest := duelTestFixture(t)
	client, stop, ctx := runTimedWorld(t, f.config)
	list, err := client.Duels(ctx, lead)
	if err != nil || len(list.Candidates) != 1 || list.Candidates[0].ID != guest.RulerID {
		t.Fatalf("nearby confirmed companies = %+v, %v", list, err)
	}
	mcp := connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	var agent world.Scope
	callRulerMCP(t, ctx, mcp, "start_session", map[string]any{"ruler_id": guest.RulerID}, &agent, false)
	practice := duelOffer(t, ctx, client, lead, guest.RulerID, "offer-practice", world.DuelTerms{})
	var rejected world.DuelReceipt
	callRulerMCP(t, ctx, mcp, "duel_order", map[string]any{"session_id": agent.SessionID, "duel_id": practice.ID,
		"expected_revision": practice.Revision, "command_id": "decline-practice", "action": "decline"}, &rejected, false)
	if rejected.Duel.Status != world.DuelDeclined || rejected.Duel.Scene != nil {
		t.Fatalf("declined invite created a battle: %+v", rejected)
	}

	terms := world.DuelTerms{Consequential: true, Wager: 5}
	offer := duelOffer(t, ctx, client, lead, guest.RulerID, "offer-stakes", terms)
	base := map[string]any{"session_id": agent.SessionID, "duel_id": offer.ID,
		"expected_revision": offer.Revision, "command_id": "accept-stakes", "action": "accept"}
	callRulerMCP(t, ctx, mcp, "duel_order", base, nil, true)
	base["terms"] = terms
	var started world.DuelReceipt
	callRulerMCP(t, ctx, mcp, "duel_order", base, &started, false)
	if started.Duel.Status != world.DuelLive || len(started.Duel.Scene.Actors) != 5 {
		t.Fatalf("exact consent did not stage both companies: %+v", started.Duel)
	}
	checkFigures := func(view world.Duel) {
		t.Helper()
		if view.Scene == nil || len(view.Scene.Actors) != 5 {
			t.Fatal("missing public duel roster")
		}
		for _, a := range view.Scene.Actors {
			if a.Founder != nil || a.Perception != 0 || a.GuardAP != 0 || len(a.Spells) != 0 || a.ID != view.Scene.Active && a.Defense != 0 {
				t.Fatalf("private combat details for %s", a.ID)
			}
		}
	}
	checkFigures(started.Duel)
	var acceptedAgain world.DuelReceipt
	callRulerMCP(t, ctx, mcp, "duel_order", base, &acceptedAgain, false)
	checkFigures(acceptedAgain.Duel)
	leadCompany, err := client.Founder(ctx, lead)
	if err != nil || leadCompany.Purse != founder.FoundingPurse-5 {
		t.Fatalf("escrow reserve = %+v, %v", leadCompany, err)
	}
	callRulerMCP(t, ctx, mcp, "end_session", map[string]any{"session_id": agent.SessionID}, nil, false)
	stop()
	wizard, charmed, dominated, spare := stagedDuelPositions(t, f, lead, offer.ID)
	client, stop, ctx = runTimedWorld(t, f.config)
	mcp = connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	callRulerMCP(t, ctx, mcp, "start_session", map[string]any{"ruler_id": guest.RulerID}, &agent, false)
	match, err := client.Duel(ctx, world.DuelQuery{Scope: lead, ID: offer.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, cast := range []struct {
		spell  expedition.Spell
		target string
	}{{expedition.CharmPerson, charmed}, {expedition.DominatePerson, dominated}} {
		order := expedition.Command{Kind: expedition.CastControl, Actor: wizard, Target: cast.target, Spell: cast.spell}
		if !slices.ContainsFunc(match.Scene.Actions, func(legal expedition.Command) bool {
			return legal.Kind == order.Kind && legal.Spell == order.Spell && legal.Target == order.Target
		}) {
			t.Fatalf("legal opposing adventurer spell absent: %+v", order)
		}
		receipt := duelOrder(t, ctx, client, lead, match, string(cast.spell), "act", &order)
		match = receipt.Duel
		if !slices.ContainsFunc(match.Scene.Actors, func(a expedition.Actor) bool {
			return a.ID == cast.target && a.RulerID == guest.RulerID && a.Control != nil && a.Control.RulerID == lead.RulerID
		}) {
			t.Fatalf("control crossed identity or failed: %+v", receipt.Events)
		}
	}
	end := expedition.Command{Kind: expedition.EndTurn}
	receipt := duelOrder(t, ctx, client, lead, match, "caster-ends", "act", &end)
	match = receipt.Duel
	if match.Scene.Active != dominated || match.Scene.ActiveController != lead.RulerID ||
		!slices.ContainsFunc(receipt.Events, func(e expedition.Event) bool {
			return e.Actor == charmed && (e.Kind == "hit" || e.Kind == "miss")
		}) {
		t.Fatalf("charm and domination did not take different tactical paths: %+v", receipt)
	}
	var waiting world.Duel
	callRulerMCP(t, ctx, mcp, "get_duel", map[string]any{"session_id": agent.SessionID, "duel_id": offer.ID}, &waiting, false)
	checkFigures(waiting)
	if len(waiting.Scene.Actions) != 0 || waiting.Scene.Revision != match.Scene.Revision {
		t.Fatalf("formerly controlling ruler was offered an action: %+v", waiting.Scene)
	}
	callRulerMCP(t, ctx, mcp, "duel_order", map[string]any{"session_id": agent.SessionID, "duel_id": offer.ID,
		"expected_revision": match.Revision, "command_id": "wrong-controlled", "action": "act", "order": end}, nil, true)
	attack := expedition.Command{Kind: expedition.Attack, Actor: dominated, Target: spare}
	receipt = duelOrder(t, ctx, client, lead, match, "dominated-strike", "act", &attack)
	match = receipt.Duel
	if !slices.ContainsFunc(receipt.Events, func(e expedition.Event) bool {
		return e.Actor == dominated && e.Target == spare && (e.Kind == "hit" || e.Kind == "miss")
	}) {
		t.Fatalf("controlled opponent could not strike its former ally: %+v", receipt.Events)
	}
	yield := map[string]any{"session_id": agent.SessionID, "duel_id": offer.ID, "expected_revision": match.Revision,
		"command_id": "guest-yields", "action": "yield"}
	var finished, replay world.DuelReceipt
	callRulerMCP(t, ctx, mcp, "duel_order", yield, &finished, false)
	callRulerMCP(t, ctx, mcp, "duel_order", yield, &replay, false)
	checkFigures(finished.Duel)
	checkFigures(replay.Duel)
	if finished.Duel.Recap == nil || finished.Duel.Recap.Winner != lead.RulerID || finished.Duel.Recap.PurseDelta != -5 ||
		finished.Duel.Recap.Restored || len(finished.Duel.Recap.Company) != 3 || !reflect.DeepEqual(replay, finished) {
		t.Fatalf("concession or durable receipt = %+v, replay %+v", finished.Duel, replay.Duel)
	}
	callRulerMCP(t, ctx, mcp, "end_session", map[string]any{"session_id": agent.SessionID}, nil, false)
	stop()
	client, _, ctx = runTimedWorld(t, f.config)
	match, err = client.Duel(ctx, world.DuelQuery{Scope: lead, ID: offer.ID})
	if err != nil || match.Recap == nil || match.Recap.PurseDelta != 5 || len(match.Recap.Company) != 2 ||
		len(match.Scene.Result.Items) != 0 || len(match.Scene.Result.Awards) != 0 {
		t.Fatalf("other ruler's recap after restart = %+v, %v", match, err)
	}
	guest, err = client.StartSession(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	for i, scope := range []world.Scope{lead, guest} {
		at, err := client.Travel(ctx, scope)
		if err != nil || at.Location.Interior != "" || at.Location.Hex.At != travel.Home {
			t.Fatalf("company %d did not leave the yard: %+v, %v", i, at, err)
		}
		company, err := client.Founder(ctx, scope)
		wantPurse := founder.FoundingPurse + 5 - 10*i
		if err != nil || company.Purse != wantPurse {
			t.Fatalf("company %d purse = %d, want %d, %v", i, company.Purse, wantPurse, err)
		}
		for _, hero := range company.Heroes {
			if hero.Class == founder.Wizard {
				for _, use := range hero.Prepared {
					if use.Remaining != 0 {
						t.Fatalf("consequential duel restored a cast spell: %+v", use)
					}
				}
			}
		}
	}
}

func TestDuelDoubleDisconnectRestoresPracticeOrReturnsEscrow(t *testing.T) {
	for _, consequential := range []bool{false, true} {
		t.Run(fmt.Sprintf("consequential=%t", consequential), func(t *testing.T) {
			f, lead, guest := duelTestFixture(t)
			client, stop, ctx := runTimedWorld(t, f.config)
			before, err := client.Founder(ctx, lead)
			if err != nil {
				t.Fatal(err)
			}
			terms := world.DuelTerms{Consequential: consequential}
			if consequential {
				terms.Wager = 5
			}
			match := duelOffer(t, ctx, client, lead, guest.RulerID, "offer-timeout", terms)
			duelOrder(t, ctx, client, guest, match, "accept-timeout", "accept", nil)
			stop()
			editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
				d, err := loadDuel(ctx, tx, lead, match.ID)
				if err != nil {
					return err
				}
				next := d.Battle
				next.Actors = slices.Clone(next.Actors)
				for i, a := range next.Actors {
					if a.RulerID == lead.RulerID && a.Kind == "wizard" {
						next.Actors[i].HP = 1
					}
				}
				st := &store{worldID: lead.WorldID}
				if err := st.applyDuel(ctx, tx, lead.WorldID, &d, next, nil, f.config.Now()); err != nil {
					return err
				}
				return d.save(ctx, tx, lead.WorldID)
			})
			client, stop, ctx = runTimedWorld(t, f.config)
			if err := client.EndSession(ctx, lead); err != nil {
				t.Fatal(err)
			}
			f.clock.Add(int64(25 * time.Second))
			if err := client.EndSession(ctx, guest); err != nil {
				t.Fatal(err)
			}
			stop()
			f.clock.Add(int64(10 * time.Minute))
			client, _, ctx = runTimedWorld(t, f.config)
			f.clock.Add(int64(2*time.Minute + time.Second))
			lead, err = client.StartSession(ctx, f.leader)
			if err != nil {
				t.Fatal(err)
			}
			after, err := client.Duel(ctx, world.DuelQuery{Scope: lead, ID: match.ID})
			if err != nil || after.Recap == nil || after.Recap.Winner != "" || after.Recap.Reason != "both_disconnected" ||
				after.Recap.PurseDelta != 0 || after.Recap.Restored == consequential {
				t.Fatalf("draw recap = %+v, %v", after, err)
			}
			party, err := client.Founder(ctx, lead)
			if err != nil || party.Purse != before.Purse {
				t.Fatalf("draw failed to restore the original purse: %+v, %v", party, err)
			}
			for i, hero := range party.Heroes {
				want := before.Heroes[i].HP
				if hero.Class == founder.Wizard && consequential {
					want = 1
				}
				if hero.HP != want {
					t.Fatalf("hero HP = %d, want %d", hero.HP, want)
				}
			}
		})
	}
}

func TestDuelQuotesLapseOnRosterAndLocationChanges(t *testing.T) {
	f, lead, guest := duelTestFixture(t)
	client, _, ctx := runTimedWorld(t, f.config)
	quote := duelOffer(t, ctx, client, lead, guest.RulerID, "quote-roster", world.DuelTerms{})
	party, err := client.Founder(ctx, guest)
	if err != nil {
		t.Fatal(err)
	}
	order := companyHeroIDs(party)
	reverse := slices.Clone(order)
	slices.Reverse(reverse)
	party = founderOrder(t, ctx, client, guest, party.Revision, "reverse-duel-ranks", founder.Command{Kind: founder.Reorder, Order: reverse})
	founderOrder(t, ctx, client, guest, party.Revision, "restore-duel-ranks", founder.Command{Kind: founder.Reorder, Order: order})
	assertLapsed := func(original world.Duel) {
		t.Helper()
		match, err := client.Duel(ctx, world.DuelQuery{Scope: lead, ID: original.ID})
		if err != nil || match.Status != world.DuelLapsed || match.Revision != original.Revision+1 {
			t.Fatalf("changed quote remained open: %+v, %v", match, err)
		}
		if _, err := client.OrderDuel(ctx, world.DuelCommand{DuelQuery: world.DuelQuery{Scope: guest, ID: original.ID},
			CommandID: original.ID + "-old", Revision: original.Revision, Action: "accept"}); err == nil {
			t.Fatal("accepted stale consent")
		}
	}
	assertLapsed(quote)
	quote = duelOffer(t, ctx, client, lead, guest.RulerID, "quote-location", world.DuelTerms{})
	for i, hex := range []travel.Hex{{Q: 1}, travel.Home} {
		view, err := client.Travel(ctx, guest)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.MoveOverland(ctx, world.TravelMove{Scope: guest, CommandID: fmt.Sprintf("move-after-quote-%d", i),
			Revision: view.Location.Revision, To: hex}); err != nil {
			t.Fatal(err)
		}
	}
	assertLapsed(quote)
}

func TestDuelSingleDisconnectUsesRemainingGraceAndSettlesOnce(t *testing.T) {
	f, lead, guest := duelTestFixture(t)
	client, _, ctx := runTimedWorld(t, f.config)
	match := duelOffer(t, ctx, client, lead, guest.RulerID, "reconnect-quote", world.DuelTerms{Consequential: true, Wager: 5})
	started := duelOrder(t, ctx, client, guest, match, "accept-reconnect", "accept", nil)
	if err := client.EndSession(ctx, guest); err != nil {
		t.Fatal(err)
	}
	f.clock.Add(int64(45 * time.Second))
	guest, err := client.StartSession(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := client.Duel(ctx, world.DuelQuery{Scope: guest, ID: match.ID})
	if err != nil || resumed.Revision != started.Duel.Revision || resumed.Scene.Active != started.Duel.Scene.Active {
		t.Fatalf("active decision moved on reconnect: %+v, %v", resumed, err)
	}
	if err := client.EndSession(ctx, guest); err != nil {
		t.Fatal(err)
	}
	f.clock.Add(int64(74 * time.Second))
	live, err := client.Duel(ctx, world.DuelQuery{Scope: lead, ID: match.ID})
	if err != nil || live.Status != world.DuelLive {
		t.Fatalf("remaining grace expired early: %+v, %v", live, err)
	}
	f.clock.Add(int64(2 * time.Second))
	result, err := client.Duel(ctx, world.DuelQuery{Scope: lead, ID: match.ID})
	if err != nil || result.Recap == nil || result.Recap.Reason != "disconnected" || result.Recap.PurseDelta != 5 ||
		result.Revision != live.Revision+1 || result.Recap.Winner != lead.RulerID {
		t.Fatalf("wrong reconnect concession: %+v, %v", result, err)
	}
	guest, err = client.StartSession(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	last, err := client.Duel(ctx, world.DuelQuery{Scope: guest, ID: match.ID})
	if err != nil || last.Recap == nil || last.Recap.Winner != lead.RulerID || last.Recap.PurseDelta != -5 ||
		result.Revision != last.Revision {
		t.Fatalf("reconnect applied a second settlement: %+v, %v", last, err)
	}
}

func TestTwoMCPRulersExchangeTurnsAndSettleOnce(t *testing.T) {
	f, lead, guest := duelTestFixture(t)
	_, _, ctx := runTimedWorld(t, f.config)
	first := f.caller
	first.PlayerID, first.Grant = 41, "first"
	a, b := connectRulerMCP(t, ctx, f.config.Socket, first), connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	var s1, s2 world.Scope
	type args = map[string]any
	callRulerMCP(t, ctx, a, "start_session", args{"ruler_id": lead.RulerID}, &s1, false)
	callRulerMCP(t, ctx, b, "start_session", args{"ruler_id": guest.RulerID}, &s2, false)
	var nearby world.DuelList
	callRulerMCP(t, ctx, a, "list_duels", args{"session_id": s1.SessionID}, &nearby, false)
	if len(nearby.Candidates) != 1 || nearby.Candidates[0].ID != guest.RulerID {
		t.Fatalf("nearby companies: %+v", nearby)
	}
	var offer, accepted, ended, replay world.DuelReceipt
	terms := world.DuelTerms{Consequential: true, Wager: 5}
	callRulerMCP(t, ctx, a, "duel_order", args{"session_id": s1.SessionID, "command_id": "create", "action": "offer", "opponent_ruler_id": guest.RulerID, "terms": terms}, &offer, false)
	id := offer.Duel.ID
	callRulerMCP(t, ctx, b, "duel_order", args{"session_id": s2.SessionID, "command_id": "agree", "duel_id": id, "expected_revision": offer.Duel.Revision, "action": "accept", "terms": terms}, &accepted, false)
	if accepted.Duel.Status != world.DuelLive {
		t.Fatal(accepted)
	}
	match := accepted.Duel
	seen := map[string]bool{}
	for i := 0; i < 6 && len(seen) < 2; i++ {
		c, s := a, s1
		if match.Scene.ActiveController == guest.RulerID {
			c, s = b, s2
		}
		var receipt world.DuelReceipt
		callRulerMCP(t, ctx, c, "duel_order", args{"session_id": s.SessionID, "command_id": fmt.Sprintf("turn-%d", i), "duel_id": id, "expected_revision": match.Revision, "action": "act", "order": expedition.Command{Kind: expedition.EndTurn}}, &receipt, false)
		seen[s.SessionID] = true
		match = receipt.Duel
	}
	if len(seen) != 2 {
		t.Fatal("did not exchange turns")
	}
	concede := args{"session_id": s2.SessionID, "command_id": "concede", "duel_id": id, "expected_revision": match.Revision, "action": "yield"}
	callRulerMCP(t, ctx, b, "duel_order", concede, &ended, false)
	callRulerMCP(t, ctx, b, "duel_order", concede, &replay, false)
	var winner world.Duel
	callRulerMCP(t, ctx, a, "get_duel", args{"session_id": s1.SessionID, "duel_id": id}, &winner, false)
	if winner.Recap == nil || ended.Duel.Recap == nil || !reflect.DeepEqual(ended, replay) || winner.Recap.Winner != lead.RulerID || winner.Recap.PurseDelta != 5 || ended.Duel.Recap.PurseDelta != -5 {
		t.Fatal("incorrect settlement")
	}
	t.Log("Two MCP players offered and accepted, both ended turns, second yielded, receipt replayed, recaps +5/-5")
}
