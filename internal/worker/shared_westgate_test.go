package worker

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type sharedWestgateFixture struct {
	config Config
	clock  *atomic.Int64
	leader world.RulerRef
	guest  world.RulerRef
	caller doormcp.Caller
}

func startSharedWestgateFixture(t *testing.T, configure ...func(context.Context, *world.Client, world.Scope, world.Scope)) (sharedWestgateFixture, world.Scope, world.Scope) {
	t.Helper()
	config, clock := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	leader := testSession(t, ctx, client, config.WorldID)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "guest-controller", Play: true}
	owner := mcpOwner(caller)
	guestRuler := createTestRuler(t, ctx, client, owner, "Isha")
	guestRef := world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: guestRuler.ID}
	guest, err := client.StartSession(ctx, guestRef)
	if err != nil {
		t.Fatal(err)
	}
	classes := []founder.Class{founder.Wizard, founder.Cleric, founder.Fighter, founder.Thief, founder.Fighter, founder.Fighter}
	buildWestgateCompany(t, ctx, client, leader, classes)
	for i, hex := range []travel.Hex{{Q: 1}, travel.Home} {
		view, err := client.Travel(ctx, guest)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.MoveOverland(ctx, world.TravelMove{
			Scope: guest, CommandID: fmt.Sprintf("approach-%d", i), Revision: view.Location.Revision, To: hex,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	buildWestgateCompany(t, ctx, client, guest, classes)
	for _, setup := range configure {
		setup(ctx, client, leader, guest)
	}
	invited, err := client.OrderRendezvous(ctx, world.RendezvousCommand{Scope: leader, CommandID: "invite-member",
		Action: "invite", Target: guest.RulerID, Objective: "Rescue the engineers.", Terms: "Shared approach."})
	if err != nil {
		t.Fatal(err)
	}
	invite := invited.State.Invitations[0]
	for _, action := range []string{"accept", "follow"} {
		receipt, err := client.OrderRendezvous(ctx, world.RendezvousCommand{Scope: guest, CommandID: action,
			Action: action, Invitation: invite.ID, Revision: invite.Revision})
		if err != nil {
			t.Fatal(err)
		}
		invite = receipt.State.Invitations[0]
	}
	entry, err := client.StartWestgate(ctx, world.WestgateStart{Scope: leader, CommandID: "joint-entry",
		Approach: expedition.ApproachLoading, UseCompany: true,
	})
	if err != nil || len(entry.Scene.Participants) != 2 || entry.Scene.Remaining != 87 {
		t.Fatalf("joint entry = %+v, %v", entry, err)
	}
	stop()
	return sharedWestgateFixture{
		config: config, clock: clock, caller: caller, guest: guestRef,
		leader: world.RulerRef{WorldID: leader.WorldID, OwnerID: leader.OwnerID, RulerID: leader.RulerID},
	}, leader, guest
}

func TestSharedWestgateSettlementChargesAndAwardsActualOwners(t *testing.T) {
	f, leader, guest := startSharedWestgateFixture(t)
	leaderHolder, finisher := stageSharedWestgateCompletion(t, f.config, leader, guest)

	client, _, ctx := runTimedWorld(t, f.config)
	leader, err := client.StartSession(ctx, f.leader)
	if err != nil {
		t.Fatal(err)
	}
	connection := connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	var guestControl world.Scope
	callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": f.guest.RulerID}, &guestControl, false)
	var scene world.WestgateScene
	callRulerMCP(t, ctx, connection, "get_scene", map[string]any{"session_id": guestControl.SessionID}, &scene, false)
	request := map[string]any{"session_id": guestControl.SessionID, "command_id": "guest-finishes",
		"expected_revision": scene.Revision, "order": expedition.Command{Kind: expedition.Leave, Actor: finisher}}
	var complete, replay mcpReceipt
	callRulerMCP(t, ctx, connection, "act", request, &complete, false)
	callRulerMCP(t, ctx, connection, "act", request, &replay, false)
	if !reflect.DeepEqual(complete, replay) || complete.Scene.Result == nil ||
		len(complete.Scene.Result.Items) != 0 || complete.Scene.Result.CombatXP == "" && complete.Scene.Result.MissionXP == "" {
		t.Fatalf("guest reward scope or idempotence was lost: %+v", complete)
	}
	leaderView, err := client.Westgate(ctx, leader)
	if err != nil || leaderView.Revision != complete.Scene.Revision || leaderView.Result == nil ||
		len(leaderView.Result.Items) != 1 || leaderView.Result.Items[0].Holder != leaderHolder ||
		len(leaderView.Result.Awards) != 6 {
		t.Fatalf("leader rewards were lost when the guest finished: %+v, %v", leaderView, err)
	}
	callRulerMCP(t, ctx, connection, "end_session", map[string]any{"session_id": guestControl.SessionID}, nil, false)
	guest, err = client.StartSession(ctx, f.guest)
	if err != nil {
		t.Fatal(err)
	}
	guestView, err := client.Westgate(ctx, guest)
	if err != nil || guestView.Result == nil || !guestView.Result.FreightReady || len(guestView.Result.Awards) != 6 || !reflect.DeepEqual(projectResult(guestView.Result), complete.Scene.Result) {
		t.Fatalf("guest report differs from settlement: %+v, %v", guestView.Result, err)
	}
	for _, scope := range []world.Scope{leader, guest} {
		company, err := client.Founder(ctx, scope)
		if err != nil || len(company.Heroes) != 6 {
			t.Fatalf("failed to reopen company: %+v, %v", company, err)
		}
		var total, wounded int64
		for _, hero := range company.Heroes {
			total += hero.Experience.Numerator
			if hero.HP == 2 {
				wounded++
			}
		}
		if total != 132 || scope.RulerID == leader.RulerID && wounded != 1 || scope.RulerID == guest.RulerID && wounded != 0 {
			t.Fatalf("settlement crossed an ownership boundary: xp=%d wounded=%d roster=%+v", total, wounded, company.Heroes)
		}
		at, err := client.Travel(ctx, scope)
		if err != nil || at.Location.Interior != "" || at.Location.Hex.At != travel.PumpHouse {
			t.Fatalf("company did not leave the finished encounter: %+v, %v", at, err)
		}
	}
}

func stageSharedWestgateCompletion(t *testing.T, config Config, leader, guest world.Scope) (string, string) {
	t.Helper()
	var leaderHolder, finisher string
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		saved, err := loadWestgate(ctx, tx, guest)
		if err != nil {
			return err
		}
		if saved.leader != leader.RulerID {
			t.Fatalf("guest loaded a separate encounter: %+v", saved)
		}
		for i := range saved.state.Actors {
			actor := &saved.state.Actors[i]
			switch actor.Team {
			case expedition.Foes:
				actor.HP = 0
			case expedition.Crew:
				actor.Crew, actor.Escaped = expedition.Safe, true
			case expedition.Party:
				actor.HP, actor.Escaped = actor.MaxHP, true
				if leaderHolder == "" && actor.RulerID == leader.RulerID {
					leaderHolder, actor.HP = actor.ID, 2
				}
				if finisher == "" && actor.RulerID == guest.RulerID {
					actor.At, actor.AP, actor.Escaped = expedition.Point{X: 2, Y: 7}, 8, false
					finisher = actor.ID
				}
			}
		}
		saved.state.Active = finisher
		saved.state.Turn = slices.Index(saved.state.Initiative, finisher)
		saved.state.CombatXP = 24
		saved.state.CrossingOpen, saved.state.PinFreed, saved.state.LockerOpened = true, true, true
		saved.state.LockerHolder = leaderHolder
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO westgate_property(world_id, cycle, item, ruler_id, holder) VALUES (?, ?, 'millwright-hook', ?, ?)`,
			leader.WorldID, saved.cycle, leader.RulerID, leaderHolder); err != nil {
			return err
		}
		saved.site, err = writeSiteAction(ctx, tx, leader, saved.site, saved.state)
		if err != nil {
			return err
		}
		return saved.save(ctx, tx, guest)
	})
	return leaderHolder, finisher
}

func arrangeSharedControlTrial(t *testing.T, fixture sharedWestgateFixture, lead, ally world.Scope, spell expedition.Spell) (caster, healer string) {
	t.Helper()
	editCampFixture(t, fixture.config, func(ctx context.Context, tx *sql.Tx) error {
		saved, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		company, err := founder.Load(ctx, tx, founderRuler(lead))
		if err != nil {
			return err
		}
		for i := range saved.state.Actors {
			a := &saved.state.Actors[i]
			switch {
			case a.RulerID == lead.RulerID && a.Kind == "wizard":
				caster, a.At, a.AP = a.ID, expedition.Point{X: 5, Y: 7}, 8
				a.Spells = []expedition.SpellUse{{Spell: spell, Remaining: 1}}
				for j := range company.Heroes {
					if company.Heroes[j].ID == a.SavedHeroID() {
						company.Heroes[j].Prepared = append(company.Heroes[j].Prepared,
							founder.PreparedUse{Spell: founder.Spell(spell), Prepared: 1, Remaining: 1})
					}
				}
			case a.RulerID == ally.RulerID && a.Kind == "cleric":
				healer, a.At, a.Cures = a.ID, expedition.Point{X: 6, Y: 8}, 2
			case a.ID == "reed-slinger":
				a.At, a.HP, a.MaxHP, a.Concealed, a.Escaped = expedition.Point{X: 7, Y: 8}, 2, 20, false, false
			case a.Team == expedition.Foes:
				a.Concealed = true
			}
		}
		saved.state.Actors = append(saved.state.Actors, expedition.Actor{
			ID: "control-sentry", Kind: "slinger", Name: "Sentry", Team: expedition.Foes, At: expedition.Point{X: 9, Y: 8},
			HP: 20, MaxHP: 20, Defense: 1, MaxAP: 6,
		})
		order := []string{caster, healer, "reed-slinger", "control-sentry"}
		for _, id := range saved.state.Initiative {
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
		saved.state.Initiative = order
		saved.state.Active, saved.state.Turn, saved.state.Seed = caster, 0, 2
		if _, err := founder.Save(ctx, tx, founderRuler(lead), company); err != nil {
			return err
		}
		return saved.save(ctx, tx, lead)
	})
	return caster, healer
}

func TestSharedWestgateControlSpellsAcrossNativeAndMCP(t *testing.T) {
	for _, spell := range []expedition.Spell{expedition.CharmPerson, expedition.DominatePerson} {
		t.Run(string(spell), func(t *testing.T) {
			f, lead, ally := startSharedWestgateFixture(t)
			caster, healer := arrangeSharedControlTrial(t, f, lead, ally, spell)
			const controlled, opponent = "reed-slinger", "control-sentry"
			client, _, ctx := runTimedWorld(t, f.config)
			leader, err := client.StartSession(ctx, f.leader)
			if err != nil {
				t.Fatal(err)
			}
			connection := connectRulerMCP(t, ctx, f.config.Socket, f.caller)
			var guest world.Scope
			callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": f.guest.RulerID}, &guest, false)
			scene, err := client.Westgate(ctx, leader)
			if err != nil || scene.Active != caster || scene.ActiveController != leader.RulerID {
				t.Fatalf("leader caster selection = %+v, %v", scene, err)
			}
			native := func(tag string, scene world.WestgateScene, order expedition.Command) world.WestgateReceipt {
				t.Helper()
				receipt, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: leader, CommandID: tag,
					Revision: scene.Revision, Order: order})
				if err != nil {
					t.Fatal(err)
				}
				return receipt
			}
			mcp := func(tag string, scene world.WestgateScene, order expedition.Command, rejected bool) world.WestgateReceipt {
				t.Helper()
				var out world.WestgateReceipt
				callRulerMCP(t, ctx, connection, "act", map[string]any{"session_id": guest.SessionID,
					"command_id": tag, "expected_revision": scene.Revision, "order": order}, &out, rejected)
				return out
			}
			cast := native("apply-control", scene, expedition.Command{Kind: expedition.CastControl, Target: controlled, Spell: spell})
			if len(cast.Events) != 1 || cast.Events[0].Kind != "control_applied" {
				t.Fatalf("control effect was refused: %+v", cast.Events)
			}
			end := native("advance-to-healer", cast.Scene, expedition.Command{Kind: expedition.EndTurn})
			if end.Scene.Active != healer || end.Scene.ActiveController != guest.RulerID || len(end.Scene.Actions) > 0 {
				t.Fatalf("healer turn did not pass to guest: %+v", end.Scene)
			}
			cure := mcp("heal-controlled-foe", end.Scene, expedition.Command{Kind: expedition.Cure, Target: controlled}, false)
			if len(cure.Events) != 1 || cure.Events[0].Kind != "cure" || cure.Events[0].Target != controlled {
				t.Fatalf("guest could not heal the controlled foe: %+v", cure.Events)
			}
			after := mcp("advance-to-controlled-foe", cure.Scene, expedition.Command{Kind: expedition.EndTurn}, false)
			if spell == expedition.CharmPerson {
				if !slices.ContainsFunc(after.Events, func(e expedition.Event) bool {
					return e.Actor == controlled && e.Target == opponent && (e.Kind == "hit" || e.Kind == "miss")
				}) {
					t.Fatalf("charmed NPC did not fight as an ally: %+v", after.Events)
				}
			} else {
				if after.Scene.Active != controlled || after.Scene.ActiveController != leader.RulerID || len(after.Scene.Actions) > 0 {
					t.Fatalf("dominated action was offered to the wrong ruler: %+v", after.Scene)
				}
				mcp("cannot-order-foreign-control", after.Scene, expedition.Command{Kind: expedition.EndTurn}, true)
				directed := native("order-dominated-attack", after.Scene, expedition.Command{Kind: expedition.Attack, Target: opponent})
				if len(directed.Events) == 0 || directed.Events[0].Actor != controlled {
					t.Fatalf("leader did not direct the dominated NPC: %+v", directed.Events)
				}
			}
			company, err := client.Founder(ctx, leader)
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			for _, hero := range company.Heroes {
				for _, prepared := range hero.Prepared {
					if prepared.Spell == founder.Spell(spell) && prepared.Remaining == 0 {
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("spent control use was not carried to the original roster: %+v", company.Heroes)
			}
		})
	}
}
