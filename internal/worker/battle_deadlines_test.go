package worker

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestSoloBattleResumesSameDayThenExpiresWithoutReprieveOrLoot(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-10T06:55:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	if _, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scope, CommandID: "solo-deadline-entry",
		Approach: expedition.ApproachGallery, PartySize: 1}); err != nil {
		t.Fatal(err)
	}
	stop()
	editCampFixture(t, config, func(ctx context.Context, tx *sql.Tx) error {
		scene, err := loadWestgate(ctx, tx, scope)
		if err != nil {
			return err
		}
		scene.state.Actors[0].HP = 3
		scene.state.LockerHolder, scene.state.LockerOpened = "fighter", true
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO westgate_property(world_id,cycle,item,ruler_id,holder) VALUES (?,?, 'millwright-hook', ?, 'fighter')`,
			scope.WorldID, scene.cycle, scope.RulerID); err != nil {
			return err
		}
		scene.site, err = writeSiteAction(ctx, tx, scope, scene.site, scene.state)
		if err != nil {
			return err
		}
		return scene.save(ctx, tx, scope)
	})
	client, stop, ctx = runTimedWorld(t, config)
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	before, err := client.Westgate(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EndSession(ctx, scope); err != nil {
		t.Fatal(err)
	}
	clock.Store(instant("2026-12-10T06:57:00Z").UnixNano())
	sameDay, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := client.Westgate(ctx, sameDay)
	if err != nil || !reflect.DeepEqual(resumed, before) {
		t.Fatalf("same-day reconnect reopened a different battle: %+v, %v", resumed, err)
	}
	if err := client.EndSession(ctx, sameDay); err != nil {
		t.Fatal(err)
	}
	stop()
	clock.Store(instant("2026-12-10T07:02:00Z").UnixNano())
	client, stop, ctx = runTimedWorld(t, config)
	fresh, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := client.Westgate(ctx, fresh)
	if err != nil || expired.Revision != before.Revision+1 || expired.Result == nil ||
		expired.Result.Outcome != expedition.Abandoned || len(expired.Result.Items) != 0 ||
		expired.Result.Reprieved != "" || expired.Actors[0].HP != 3 {
		t.Fatalf("solo expiry did not preserve the wound and drop pending loot: %+v, %v", expired, err)
	}
	db, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var claims int
	if err := db.QueryRow("SELECT COUNT(*) FROM westgate_property").Scan(&claims); err != nil || claims != 0 {
		t.Fatalf("pending claim survived expiry: %d, %v", claims, err)
	}
	stop()
	client, _, ctx = runTimedWorld(t, config)
	fresh, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := client.Westgate(ctx, fresh)
	if err != nil || !reflect.DeepEqual(replayed, expired) {
		t.Fatalf("deadline settled twice: %+v, %v", replayed, err)
	}
}

func TestConnectedSoloBattleCrossesResetUntilExplicitDisconnect(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-10T06:55:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	entry, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scope, CommandID: "pinned-entry",
		Approach: expedition.ApproachGallery, PartySize: 1})
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(instant("2026-12-10T07:00:00Z").UnixNano())
	live, err := client.Westgate(ctx, scope)
	if err != nil || live.Result != nil || live.Revision != entry.Scene.Revision {
		t.Fatalf("connected solo expired at reset: %+v, %v", live, err)
	}
	if err := client.EndSession(ctx, scope); err != nil {
		t.Fatal(err)
	}
	fresh, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	closed, err := client.Westgate(ctx, fresh)
	if err != nil || closed.Result == nil || closed.Result.Outcome != expedition.Abandoned || fresh.BoardDay == scope.BoardDay {
		t.Fatalf("old-day disconnect did not expire immediately: %+v, %v", closed, err)
	}
}

func TestSharedBattleKeepsRemainingGraceThroughOutageAndAppliesFallbackOnce(t *testing.T) {
	f, lead, ally := startSharedWestgateFixture(t)
	editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
		scene, err := loadWestgate(ctx, tx, ally)
		if err != nil {
			return err
		}
		active := ""
		for i := range scene.state.Actors {
			a := &scene.state.Actors[i]
			switch {
			case a.Team == expedition.Foes:
				a.Concealed = true
			case a.RulerID == ally.RulerID:
				if active == "" {
					a.At, a.HP, a.AP = expedition.Point{X: 1, Y: 7}, 4, 8
					active = a.ID
				} else {
					a.HP = 0
				}
			}
		}
		scene.state.Active, scene.state.Turn = active, slices.Index(scene.state.Initiative, active)
		scene.state.Threat = nil
		return scene.save(ctx, tx, lead)
	})

	client, stop, ctx := runTimedWorld(t, f.config)
	lead, ally = startJointCampControllers(t, ctx, client, f)
	if err := client.EndSession(ctx, ally); err != nil {
		t.Fatal(err)
	}
	base := instant("2026-12-09T12:00:00Z")
	f.clock.Store(base.Add(40 * time.Second).UnixNano())
	before, err := client.Westgate(ctx, lead)
	if err != nil || before.ActiveController != ally.RulerID {
		t.Fatalf("the absent ally lost their turn during grace: %+v, %v", before, err)
	}
	stop()
	f.clock.Store(base.Add(10 * time.Minute).UnixNano())
	client, _, ctx = runTimedWorld(t, f.config)
	lead, err = client.StartSession(ctx, f.leader)
	if err != nil {
		t.Fatal(err)
	}
	protected, err := client.Westgate(ctx, lead)
	if err != nil || protected.Revision != before.Revision {
		t.Fatalf("outage consumed reconnect grace: %+v, %v", protected, err)
	}
	connection := connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": f.guest.RulerID}, &ally, false)
	var reclaimed world.WestgateScene
	callRulerMCP(t, ctx, connection, "get_scene", map[string]any{"session_id": ally.SessionID}, &reclaimed, false)
	if reclaimed.ActiveController != ally.RulerID || len(reclaimed.Actions) == 0 {
		t.Fatalf("the returning ally did not regain command: %+v", reclaimed)
	}
	callRulerMCP(t, ctx, connection, "end_session", map[string]any{"session_id": ally.SessionID}, nil, false)
	f.clock.Store(base.Add(10*time.Minute + 81*time.Second).UnixNano())
	retreated, err := client.Westgate(ctx, lead)
	if err != nil || retreated.Revision != before.Revision+1 || retreated.ActiveController != lead.RulerID ||
		!slices.ContainsFunc(retreated.Recent, func(e expedition.Event) bool { return e.Kind == "fallback_retreat" }) {
		t.Fatalf("expired shared controller did not retreat to the exit: %+v, %v", retreated, err)
	}
	confirmed, err := client.Westgate(ctx, lead)
	if err != nil || confirmed.Revision != retreated.Revision {
		t.Fatalf("fallback ran twice for the same active actor: %+v, %v", confirmed, err)
	}
}

func TestPactReliefActsAfterGraceAndOwnerReclaimsTheSameTurn(t *testing.T) {
	f, lead, ally := startSharedWestgateFixture(t, func(ctx context.Context, client *world.Client, lead, ally world.Scope) {
		offered, err := client.OrderPact(ctx, world.PactCommand{Scope: lead, CommandID: "relief-pact", Action: "offer", Target: ally.RulerID})
		if err != nil {
			t.Fatal(err)
		}
		pact := offered.Pact
		if _, err := client.OrderPact(ctx, world.PactCommand{Scope: ally, CommandID: "accept-relief-pact", Action: "accept", PactID: pact.ID, Revision: pact.Revision}); err != nil {
			t.Fatal(err)
		}
		resolved, err := client.SetBattleRelief(ctx, world.ReliefOrder{Scope: lead, CommandID: "appoint-relief", Ruler: ally.RulerID})
		if err != nil || resolved.Ruler == nil || resolved.Ruler.ID != ally.RulerID {
			t.Fatalf("appointing allied relief = %+v, %v", resolved, err)
		}
	})
	editCampFixture(t, f.config, func(ctx context.Context, tx *sql.Tx) error {
		saved, err := loadWestgate(ctx, tx, lead)
		if err != nil {
			return err
		}
		staged := false
		for i := range saved.state.Actors {
			a := &saved.state.Actors[i]
			if a.Team == expedition.Foes {
				a.Concealed = true
			}
			if a.RulerID == lead.RulerID && a.Kind == "fighter" && !staged {
				staged = true
				a.AP, a.HP, a.At = 8, a.MaxHP, expedition.Point{X: 7, Y: 9}
				saved.state.Active = a.ID
			}
		}
		saved.state.Threat = nil
		saved.state.Turn = slices.Index(saved.state.Initiative, saved.state.Active)
		return saved.save(ctx, tx, lead)
	})

	client, _, ctx := runTimedWorld(t, f.config)
	lead, err := client.StartSession(ctx, f.leader)
	if err != nil {
		t.Fatal(err)
	}
	connection := connectRulerMCP(t, ctx, f.config.Socket, f.caller)
	callRulerMCP(t, ctx, connection, "start_session", map[string]any{"ruler_id": f.guest.RulerID}, &ally, false)
	if err := client.EndSession(ctx, lead); err != nil {
		t.Fatal(err)
	}
	base := instant("2026-12-09T12:00:00Z")
	f.clock.Store(base.Add(90 * time.Second).UnixNano())
	var waiting world.WestgateScene
	callRulerMCP(t, ctx, connection, "get_scene", map[string]any{"session_id": ally.SessionID}, &waiting, false)
	if waiting.ActiveController != lead.RulerID || len(waiting.Actions) != 0 || waiting.BattleDeadlines == nil ||
		len(waiting.BattleDeadlines.Reconnect) != 1 || waiting.BattleDeadlines.Reconnect[0].Seconds != 30 {
		t.Fatalf("relief skipped its owner's remaining grace: %+v", waiting)
	}
	f.clock.Store(base.Add(121 * time.Second).UnixNano())
	var delegated world.WestgateScene
	callRulerMCP(t, ctx, connection, "get_scene", map[string]any{"session_id": ally.SessionID}, &delegated, false)
	if delegated.Active != waiting.Active || delegated.ActiveController != ally.RulerID ||
		delegated.BattleDeadlines == nil || delegated.BattleDeadlines.ActingFor != lead.RulerID {
		t.Fatalf("the pact ally did not inherit only the tactical turn: %+v", delegated)
	}
	i := slices.IndexFunc(delegated.Actions, func(a expedition.Command) bool { return a.Kind == expedition.Move })
	if i < 0 {
		t.Fatal("the relief commander has no legal movement")
	}
	var ordered world.WestgateReceipt
	callRulerMCP(t, ctx, connection, "act", map[string]any{"session_id": ally.SessionID, "command_id": "relief-walk",
		"expected_revision": delegated.Revision, "order": delegated.Actions[i]}, &ordered, false)
	if len(ordered.Events) == 0 || ordered.Events[0].Kind != "relief_order" {
		t.Fatalf("the authoritative history lost the relief commander: %+v", ordered.Events)
	}
	lead, err = client.StartSession(ctx, f.leader)
	if err != nil {
		t.Fatal(err)
	}
	reclaimed, err := client.Westgate(ctx, lead)
	if err != nil || reclaimed.ActiveController != lead.RulerID || reclaimed.Active != delegated.Active ||
		reclaimed.Revision != ordered.Scene.Revision {
		t.Fatalf("owner did not regain the partially played activation: %+v, %v", reclaimed, err)
	}
	callRulerMCP(t, ctx, connection, "act", map[string]any{"session_id": ally.SessionID,
		"command_id": "relief-revoked", "expected_revision": reclaimed.Revision, "order": expedition.Command{Kind: expedition.EndTurn}}, nil, true)
}

func TestSharedDecisionWarningAndExpiryIgnoreReadPolling(t *testing.T) {
	f, _, _ := startSharedWestgateFixture(t)
	client, _, ctx := runTimedWorld(t, f.config)
	lead, ally := startJointCampControllers(t, ctx, client, f)
	scene, err := client.Westgate(ctx, lead)
	if err != nil {
		t.Fatal(err)
	}
	active, observer := lead, ally
	if scene.ActiveController == ally.RulerID {
		active, observer = ally, lead
	}
	base := instant("2026-12-09T12:00:00Z")
	for _, advance := range []time.Duration{30 * time.Second, 80 * time.Second, 120 * time.Second} {
		f.clock.Store(base.Add(advance).UnixNano())
		view, err := client.Westgate(ctx, active)
		if err != nil || view.Revision != scene.Revision || view.BattleDeadlines == nil {
			t.Fatalf("poll changed the undecided turn at %v: %+v, %v", advance, view, err)
		}
		if advance == 120*time.Second && (!view.BattleDeadlines.Warn || view.BattleDeadlines.DecisionSeconds != 60) {
			t.Fatalf("the two-minute idle warning was missing: %+v", view.BattleDeadlines)
		}
	}
	f.clock.Store(base.Add(181 * time.Second).UnixNano())
	after, err := client.Westgate(ctx, observer)
	if err != nil || after.Revision <= scene.Revision ||
		!slices.ContainsFunc(after.Recent, func(e expedition.Event) bool { return e.Kind == "fallback_retreat" }) {
		t.Fatalf("read polling prevented automatic retreat: %+v, %v", after, err)
	}
	_, err = client.Westgate(ctx, active)
	checkRemoteError(t, err, "invalid_session")
}

func TestSharedDeadlineClosesBothDisconnectedPartiesExactlyOnce(t *testing.T) {
	f, _, _ := startSharedWestgateFixture(t)
	client, _, ctx := runTimedWorld(t, f.config)
	lead, ally := startJointCampControllers(t, ctx, client, f)
	start, err := client.Westgate(ctx, lead)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EndSession(ctx, lead); err != nil {
		t.Fatal(err)
	}
	if err := client.EndSession(ctx, ally); err != nil {
		t.Fatal(err)
	}
	f.clock.Store(instant("2026-12-09T12:02:00Z").UnixNano())
	lead, ally = startJointCampControllers(t, ctx, client, f)
	for _, scope := range []world.Scope{lead, ally} {
		result, err := client.Westgate(ctx, scope)
		if err != nil || result.Revision != start.Revision+1 || result.Result == nil ||
			result.Result.Outcome != expedition.Abandoned || len(result.Result.Awards) != 0 || len(result.Result.Items) != 0 {
			t.Fatalf("deadline resolved two absent companies incorrectly: %+v, %v", result, err)
		}
		journal, err := client.WestgateEvents(ctx, world.WestgateEventRequest{Scope: scope, Cursor: start.Revision})
		if err != nil || len(journal.Batches) != 1 || len(journal.Batches[0].Events) != 1 ||
			journal.Batches[0].Events[0].Kind != "expedition_abandoned" {
			t.Fatalf("both absent controllers produced duplicate settlement: %+v, %v", journal, err)
		}
	}
}
