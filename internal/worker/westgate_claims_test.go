package worker

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

func TestSeparateWestgateCompaniesEarnClaimsWithoutReopeningFreight(t *testing.T) {
	f := newWestgateMissionFixture(t)
	first, second := f.ruler("Mara", 61), f.ruler("Ilen", 62)
	start := f.enter(first)
	if start.ReliefCrew || start.CrossingOpen {
		t.Fatalf("first rescue was initialized as a follow-up: %+v", start)
	}
	f.stageEndgame(first, expedition.Point{X: 11, Y: 2})
	leader := f.order(first, start, "leave", expedition.Command{Kind: expedition.Leave})
	if leader.Result == nil || leader.Result.Outcome != expedition.Departed {
		t.Fatalf("first rescue did not complete: %+v", leader.Result)
	}

	followUp := f.enter(second)
	if !followUp.ReliefCrew || !followUp.CrossingOpen || followUp.LeverTested {
		t.Fatalf("later arrival missed the same-cycle relief mission: %+v", followUp)
	}
	for _, actor := range followUp.Actors {
		if actor.Team == expedition.Crew && actor.Name != "Tess" && actor.Name != "Oren" {
			t.Fatalf("later party found an engineer already rescued: %+v", actor)
		}
	}
	f.stageEndgame(second, expedition.Point{X: 11, Y: 3})
	inspected := f.order(second, followUp, "inspect-lever", expedition.Command{Kind: expedition.TestLever, Target: expedition.WinchID})
	if !inspected.LeverTested || !inspected.CrossingOpen {
		t.Fatalf("inspection failed or changed the shared crossing: %+v", inspected)
	}
	atStair := f.order(second, inspected, "stair", expedition.Command{Kind: expedition.Move, At: expedition.Point{X: 11, Y: 2}})
	finished := f.order(second, atStair, "leave", expedition.Command{Kind: expedition.Leave})
	if finished.Result == nil || finished.Result.Outcome != expedition.Departed || !finished.Result.FreightReady {
		t.Fatalf("the completed relief crew missed its mission result: %+v", finished.Result)
	}
	if replay := f.order(second, atStair, "leave", expedition.Command{Kind: expedition.Leave}); !reflect.DeepEqual(replay, finished) {
		t.Fatal("replaying the relief result changed its receipt")
	}
	for _, target := range []struct {
		scope world.Scope
		first bool
	}{{first, true}, {second, false}} {
		records, err := f.store.siteStatus(f.ctx, target.scope)
		if err != nil || !records.FreightReady || len(records.Claims) != 1 {
			t.Fatalf("missing private mission claim: %+v, %v", records, err)
		}
		claim := records.Claims[0]
		if claim.FirstFreight != target.first || claim.BoardDay != first.BoardDay || claim.LeadRulerID != target.scope.RulerID ||
			len(claim.Awards) != 1 || claim.Awards[0].MissionXP != expedition.WestgateMissionXP {
			t.Fatalf("incorrect per-company claim: %+v", claim)
		}
	}
	if got := f.number(`SELECT COUNT(*) FROM westgate_mission_claims WHERE first_freight = 1`); got != 1 {
		t.Fatalf("the freight route was credited %d times", got)
	}
	if got := f.number(`SELECT COUNT(*) FROM public_deeds`); got != 2 {
		t.Fatalf("the witnessed deeds count was %d", got)
	}

	// Restore the preceding schema shape to rehearse upgrading saved pursuits.
	f.tx(func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(f.ctx, "DROP TABLE westgate_mission_claims"); err != nil {
			return err
		}
		_, err := tx.ExecContext(f.ctx, westgateClaimsMigration)
		return err
	})
	for _, scope := range []world.Scope{first, second} {
		legacy, err := f.store.siteStatus(f.ctx, scope)
		if err != nil || len(legacy.Claims) != 1 || legacy.Claims[0].BoardDay != first.BoardDay ||
			len(legacy.Claims[0].Awards) != 1 || legacy.Claims[0].Awards[0].MissionXP != expedition.WestgateMissionXP {
			t.Fatalf("upgrade did not reconstruct the saved claim: %+v, %v", legacy.Claims, err)
		}
	}
}

func TestJointWestgateSettlementCreditsMatchedPursuitsAndReplays(t *testing.T) {
	f := newWestgateMissionFixture(t)
	lead, ally, watcher := f.ruler("Mara", 70), f.ruler("Lyra", 71), f.ruler("Ilen", 72)
	f.tx(func(tx *sql.Tx) error {
		for _, scope := range []world.Scope{lead, ally, watcher} {
			if err := beginWestgatePursuit(f.ctx, tx, scope, 1); err != nil {
				return err
			}
		}
		return nil
	})
	f.now = f.now.Add(4 * time.Second)
	later := f.ruler("Ash", 73)
	if lead.BoardDay == later.BoardDay {
		t.Fatal("fixture did not cross a board day")
	}
	complete := expedition.Result{Outcome: expedition.Departed, CrossingOpen: true, CrewSaved: 2, FreightReady: true}
	roster := func() []westgateContribution {
		return []westgateContribution{
			{scope: lead, awards: []expedition.Award{{Actor: "thief", CombatXP: 45}, {Actor: "ranger", CombatXP: 45}}},
			{scope: ally, awards: []expedition.Award{{Actor: "fighter", CombatXP: 30}}},
			{scope: later, awards: []expedition.Award{{Actor: "wizard", CombatXP: 30, MissionXP: 120}}},
		}
	}
	first := roster()
	f.tx(func(tx *sql.Tx) error {
		if err := beginWestgatePursuit(f.ctx, tx, later, 1); err != nil {
			return err
		}
		return f.store.settleWestgateMission(f.ctx, tx, 1, complete, true, first...)
	})
	if first[0].awards[0].MissionXP != 60 || first[0].awards[1].MissionXP != 60 ||
		first[1].awards[0].MissionXP != 120 || first[2].awards[0].MissionXP != 0 || first[2].awards[0].CombatXP != 30 {
		t.Fatalf("joint qualification or per-company awards changed: %+v", first)
	}
	f.tx(func(tx *sql.Tx) error {
		return f.store.settleWestgateMission(f.ctx, tx, 1, complete, true, roster()...)
	})
	if got := f.number(`SELECT COUNT(*) FROM westgate_mission_claims`); got != 2 {
		t.Fatalf("replaying the joint settlement produced %d claims", got)
	}
	if got := f.number(`SELECT COUNT(*) FROM public_deeds WHERE board_day = '2026-12-09'`); got != 2 {
		t.Fatalf("joint deeds changed or used the wrong allowance day: %d", got)
	}
	if got := f.number(`SELECT COUNT(*) FROM realm_mail_rollover`); got != 1 {
		t.Fatalf("joint settlement queued %d group notices", got)
	}
	var recipient, payload string
	if err := f.store.db.QueryRowContext(f.ctx, `SELECT ruler_id, notice_json FROM realm_mail_rollover`).Scan(&recipient, &payload); err != nil ||
		recipient != watcher.RulerID || !strings.Contains(payload, "A joint company completed the Westgate rescue") ||
		!strings.Contains(payload, "Mara, Lyra") {
		t.Fatalf("joint letter targeted the wrong company or missed a witness: %s, %s, %v", recipient, payload, err)
	}
}

type westgateMissionFixture struct {
	t     *testing.T
	ctx   context.Context
	store *store
	now   time.Time
}

func newWestgateMissionFixture(t *testing.T) *westgateMissionFixture {
	t.Helper()
	ctx := t.Context()
	config := testConfig(t)
	s, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.db.Close() })
	f := &westgateMissionFixture{t: t, ctx: ctx, store: s, now: instant("2026-12-09T23:59:58Z")}
	s.now = func() time.Time { return f.now }
	mail, closeMail := realmsmail.Open(s.db, s.worldID, s.now)
	t.Cleanup(closeMail)
	s.mail = mail
	if err := s.initializeCalendar(ctx, "UTC", "00:00", ""); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *westgateMissionFixture) ruler(name string, player int64) world.Scope {
	f.t.Helper()
	owner := world.OwnerRef{WorldID: f.store.worldID, OwnerID: world.BBSOwnerID("board", player)}
	ruler, err := f.store.createRuler(f.ctx, world.CreateRuler{OwnerRef: owner, RequestID: "create", Name: name})
	if err != nil {
		f.t.Fatal(err)
	}
	scope, err := f.store.startSession(f.ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		f.t.Fatal(err)
	}
	return scope
}

func (f *westgateMissionFixture) enter(scope world.Scope) world.WestgateScene {
	f.t.Helper()
	receipt, err := f.store.startWestgate(f.ctx, world.WestgateStart{
		Scope: scope, CommandID: "enter", Approach: expedition.ApproachGallery, PartySize: 1,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return receipt.Scene
}

func (f *westgateMissionFixture) stageEndgame(scope world.Scope, activeAt expedition.Point) {
	f.t.Helper()
	f.tx(func(tx *sql.Tx) error {
		state, err := loadWestgate(f.ctx, tx, scope)
		if err != nil {
			return err
		}
		state.state.CrossingOpen = true
		for i := range state.state.Actors {
			actor := &state.state.Actors[i]
			if actor.Team == expedition.Crew {
				actor.Crew, actor.Escaped = expedition.Safe, true
			}
			if actor.ID == state.state.Active {
				actor.At = activeAt
			}
		}
		return state.save(f.ctx, tx, scope)
	})
}

func (f *westgateMissionFixture) order(scope world.Scope, scene world.WestgateScene, commandID string, command expedition.Command) world.WestgateScene {
	f.t.Helper()
	receipt, err := f.store.orderWestgate(f.ctx, world.WestgateOrder{
		Scope: scope, Revision: scene.Revision, CommandID: commandID, Order: command,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return receipt.Scene
}

func (f *westgateMissionFixture) number(query string) int {
	f.t.Helper()
	var count int
	if err := f.store.db.QueryRowContext(f.ctx, query).Scan(&count); err != nil {
		f.t.Fatal(err)
	}
	return count
}

func (f *westgateMissionFixture) tx(action func(*sql.Tx) error) {
	f.t.Helper()
	tx, err := f.store.db.BeginTx(f.ctx, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	defer tx.Rollback()
	if err := action(tx); err != nil {
		f.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		f.t.Fatal(err)
	}
}
