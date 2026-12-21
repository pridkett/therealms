package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestCampUsesTheFoundedTownAsHome(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	_, scope := foundRecruitTown(t, ctx, client, world.OwnerRef{WorldID: config.WorldID, OwnerID: "settler"}, "Mara", "stoneford-rise", 1)
	view := readCampView(t, ctx, client, scope)
	if view.Site != camp.Inn || !strings.Contains(view.Reason, "camp_order") || !strings.Contains(view.Reason, "begin") {
		t.Fatalf("home inn = %+v", view)
	}
	begun := campOrder(t, ctx, client, scope, view, "begin", camp.Begin)
	if begun.Phase != camp.Resting || begun.Risk != 0 {
		t.Fatalf("home camp = %+v", begun)
	}
}

func TestCampCurePauseAndRecoverySurviveMCPHandoff(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "camp-tester", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Campkeeper")
	ref := world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Wizard, founder.Cleric, founder.Fighter})
	siege := world.CampaignEffect{WorldID: config.WorldID, ID: "approaching-siege", Kind: "siege_arrival", EffectiveAt: now.Add(time.Hour)}
	if err := client.ScheduleCampaignEffect(ctx, siege); err != nil {
		t.Fatal(err)
	}
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		company.Heroes[0].HP = company.Heroes[0].MaxHP - 2
		company.Heroes[2].Prepared[0].Remaining = 0
		_, err := founder.Save(ctx, tx, founderRuler(scope), company)
		return err
	})

	client, stop, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	view := readCampView(t, ctx, client, scope)
	if view.Site != camp.Inn || view.Risk != 0 || len(view.Party) != 3 {
		t.Fatalf("inn view = %+v", view)
	}
	view = campOrder(t, ctx, client, scope, view, "camp-begin", camp.Begin)
	cure := world.CampOrder{Scope: scope, CommandID: "camp-cure", Revision: view.Revision, Order: camp.Command{Action: camp.Step}}
	first, err := client.OrderCamp(ctx, cure)
	if err != nil || first.View.Elapsed != 0 || first.View.Last.Kind != "cure" || first.View.Last.Amount != 2 ||
		first.View.Party[0].HP != company.Heroes[0].MaxHP || first.View.Party[1].Prepared[0].Remaining != 1 ||
		first.View.Party[2].Prepared[0].Remaining != 0 {
		t.Fatalf("cure = %+v, %v", first, err)
	}
	paused := campOrder(t, ctx, client, scope, first.View, "camp-pause", camp.Pause)
	if paused.Phase != camp.Paused {
		t.Fatalf("paused = %+v", paused)
	}
	_, err = client.OrderCamp(ctx, world.CampOrder{Scope: scope, CommandID: "paused-step", Revision: paused.Revision,
		Order: camp.Command{Action: camp.Step}})
	checkRemoteError(t, err, "camp_unavailable")
	stop()

	client, _, ctx = runTimedWorld(t, config)
	connection := connectRulerMCP(t, ctx, config.Socket, caller)
	var control world.Scope
	callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": ruler.ID}, &control, false)
	var durable world.CampView
	callRulerMCP(t, ctx, connection, "get_camp", map[string]any{"session_id": control.SessionID}, &durable, false)
	if !reflect.DeepEqual(durable, paused) {
		t.Fatalf("reopened camp = %+v; before restart %+v", durable, paused)
	}
	order := func(version int64, key string, order camp.Command) world.CampReceipt {
		t.Helper()
		var receipt world.CampReceipt
		callRulerMCP(t, ctx, connection, "camp_order", map[string]any{
			"session_id": control.SessionID, "expected_revision": version, "command_id": key, "order": order,
		}, &receipt, false)
		return receipt
	}
	if replay := order(cure.Revision, cure.CommandID, cure.Order); !reflect.DeepEqual(replay, first) {
		t.Fatalf("replayed cure = %+v, want %+v", replay, first)
	}
	planned := order(paused.Revision, "new-preparation", camp.Command{Action: camp.Prepare, Hero: company.Heroes[1].ID,
		Prepared: []founder.Preparation{{Spell: founder.Cure, Uses: 1}}}).View
	resumed := order(planned.Revision, "camp-resumed", camp.Command{Action: camp.Resume}).View
	recovered := order(resumed.Revision, "camp-settled", camp.Command{Action: camp.Step}).View
	if recovered.Phase != camp.Recovered || recovered.Elapsed != camp.StretchSeconds ||
		recovered.Party[1].Prepared[0] != (founder.PreparedUse{Spell: founder.Cure, Prepared: 1, Remaining: 1}) ||
		recovered.Party[2].Prepared[0].Remaining != 1 {
		t.Fatalf("MCP recovery = %+v", recovered)
	}

	fresh := order(recovered.Revision, "camp-again", camp.Command{Action: camp.Begin}).View
	ready := order(fresh.Revision, "healthy-step", camp.Command{Action: camp.Step}).View
	if ready.Phase != camp.Recovered || ready.Elapsed != 0 || !strings.Contains(ready.Last.Text, "No time passes") {
		t.Fatalf("healthy rest after recovery: %+v", ready)
	}

	callRulerMCP(t, ctx, connection, "end_session", map[string]any{"session_id": control.SessionID}, nil, false)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	state, err := client.Founder(ctx, scope)
	if err != nil || state.Heroes[0].HP != state.Heroes[0].MaxHP || state.Heroes[1].Prepared[0] != recovered.Party[1].Prepared[0] ||
		state.Heroes[2].Prepared[0].Remaining != 1 {
		t.Fatalf("durable recovery = %+v, %v", state, err)
	}
	assertCampClocks(t, ctx, client, scope, now, 96, camp.StretchSeconds)
	clock.Store(now.Add(time.Hour).UnixNano())
	events, err := client.CampaignEvents(ctx, config.WorldID, 0)
	if err != nil || !slices.ContainsFunc(events, func(event world.CampaignEvent) bool { return event.ID == siege.ID }) {
		t.Fatalf("wall clock did not settle scheduled siege: %+v, %v", events, err)
	}
}

func TestPassageAmbushPersistsPatrolAndSkipsStretchRecovery(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, _ := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	party := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Wizard, founder.Cleric, founder.Fighter})
	_, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "westgate-camp-entry", UseCompany: true, Approach: expedition.ApproachLoading,
	})
	if err != nil {
		t.Fatal(err)
	}
	stop()

	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		saved, err := loadWestgate(ctx, tx, scope)
		if err != nil {
			return err
		}
		for i := range saved.state.Actors {
			a := &saved.state.Actors[i]
			if a.Team == expedition.Party {
				switch a.Kind {
				case "fighter":
					a.HP = a.MaxHP - 3
				case "cleric":
					a.Cures = 1
				case "wizard":
					a.Binds = 0
				}
			} else if a.Team == expedition.Foes && a.Kind == "drake" {
				a.At = expedition.Point{X: 12, Y: 10}
			}
		}
		saved.state.Active = party.Heroes[0].ID
		saved.state.Turn = slices.Index(saved.state.Initiative, saved.state.Active)
		if err := saved.save(ctx, tx, scope); err != nil {
			return err
		}
		return saveCompanyConsequences(ctx, tx, scope, expedition.State{}, saved.state)
	})
	client, stop, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	view := readCampView(t, ctx, client, scope)
	if view.Site != camp.Passage || view.Risk != 2 {
		t.Fatalf("unsafe passage = %+v", view)
	}
	view = campOrder(t, ctx, client, scope, view, "passage-begin", camp.Begin)
	cured := campOrder(t, ctx, client, scope, view, "passage-cure", camp.Step)
	if cured.Last.Kind != "cure" || cured.Party[1].Prepared[0].Remaining != 0 ||
		cured.Party[2].Prepared[0].Remaining != 0 || cured.Party[0].HP != party.Heroes[0].MaxHP {
		t.Fatalf("passage cure = %+v", cured)
	}
	paused := campOrder(t, ctx, client, scope, cured, "passage-stop", camp.Pause)
	stop()

	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		saved, err := readCamp(ctx, tx, scope)
		if err != nil {
			return err
		}
		saved.State.Seed = 2 // the next occupied-passage patrol roll is 1 on 2
		return saved.save(ctx, tx, scope)
	})
	client, stop, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	resumed := campOrder(t, ctx, client, scope, paused, "passage-resume", camp.Resume)
	ambushOrder := world.CampOrder{Scope: scope, CommandID: "passage-attempt", Revision: resumed.Revision,
		Order: camp.Command{Action: camp.Step}}
	ambush, err := client.OrderCamp(ctx, ambushOrder)
	if err != nil || ambush.View.Phase != camp.Ambushed || ambush.View.Elapsed != camp.StretchSeconds/2 ||
		ambush.View.Party[1].Prepared[0].Remaining != 0 || ambush.View.Party[2].Prepared[0].Remaining != 0 {
		t.Fatalf("interrupted passage = %+v, %v", ambush, err)
	}
	scene, err := client.Westgate(ctx, scope)
	if err != nil || !slices.ContainsFunc(scene.Actors, func(a expedition.Actor) bool { return a.Name == "Reed patrol" }) ||
		!slices.ContainsFunc(scene.Recent, func(e expedition.Event) bool { return e.Kind == "camp_ambush" }) {
		t.Fatalf("patrol was not present in the battle: %+v, %v", scene, err)
	}
	for _, m := range ambush.View.Party {
		i := slices.IndexFunc(scene.Actors, func(a expedition.Actor) bool { return a.ID == m.ID })
		if i < 0 || scene.Actors[i].HP != m.HP {
			t.Fatalf("camp injury was not synchronized to tactics for %+v", m)
		}
		previous := cured.Party[slices.IndexFunc(cured.Party, func(a camp.Member) bool { return a.ID == m.ID })]
		if m.HP > previous.HP {
			t.Fatalf("ambush healed %s from %d to %d", m.Name, previous.HP, m.HP)
		}
	}
	stop()
	client, _, ctx = runTimedWorld(t, config)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	ambushOrder.Scope = scope
	replay, err := client.OrderCamp(ctx, ambushOrder)
	if err != nil || !reflect.DeepEqual(ambush, replay) {
		t.Fatalf("ambush receipt replay = %+v, %v", replay, err)
	}
	durable, err := client.Westgate(ctx, scope)
	if err != nil || durable.Revision != scene.Revision ||
		slices.IndexFunc(durable.Actors, func(a expedition.Actor) bool { return strings.HasPrefix(a.ID, "camp-patrol-") }) < 0 {
		t.Fatalf("patrol did not survive restart: %+v, %v", durable, err)
	}
	assertCampClocks(t, ctx, client, scope, now, 87, camp.StretchSeconds/2)
}

func editCampFixture(t *testing.T, config Config, apply func(context.Context, *sql.Tx) error) {
	t.Helper()
	ctx := t.Context()
	store, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := apply(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func readCampView(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) world.CampView {
	t.Helper()
	view, err := client.Camp(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func campOrder(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, view world.CampView, id string, action camp.Action) world.CampView {
	t.Helper()
	receipt, err := client.OrderCamp(ctx, world.CampOrder{Scope: scope, CommandID: id, Revision: view.Revision,
		Order: camp.Command{Action: action}})
	if err != nil {
		t.Fatal(err)
	}
	return receipt.View
}

func assertCampClocks(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, now time.Time, movement int, elapsed int64) {
	t.Helper()
	view, err := client.Snapshot(ctx, scope)
	if err != nil || view.RemainingMovement != movement || view.ExpeditionSeconds != elapsed || view.BoardDay != scope.BoardDay {
		t.Fatalf("ruler clock = %+v, %v", view, err)
	}
	board, err := client.Calendar(ctx, scope.WorldID)
	if err != nil || !board.CampaignTime.Equal(now) || board.BoardDay != scope.BoardDay {
		t.Fatalf("board/campaign clock = %+v, %v", board, err)
	}
	events, err := client.CampaignEvents(ctx, scope.WorldID, 0)
	if err != nil || slices.ContainsFunc(events, func(event world.CampaignEvent) bool { return event.ID == "approaching-siege" }) {
		t.Fatalf("expedition time advanced a siege: %+v, %v", events, err)
	}
}
