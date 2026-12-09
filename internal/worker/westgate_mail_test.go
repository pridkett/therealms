package worker

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

func TestWestgateCommittedLateCompletionNotifiesOnlyItsUnfinishedPursuers(t *testing.T) {
	ctx := t.Context()
	now := instant("2026-12-09T23:59:58Z")
	config := testConfig(t)
	s, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	s.now = func() time.Time { return now }
	mail, closeMail := realmsmail.Open(s.db, s.worldID, s.now)
	defer closeMail()
	s.mail = mail
	if err := s.initializeCalendar(ctx, "UTC", "00:00", ""); err != nil {
		t.Fatal(err)
	}
	create := func(name string, player int64) world.Scope {
		t.Helper()
		owner := world.OwnerRef{WorldID: s.worldID, OwnerID: world.BBSOwnerID("board", player)}
		ruler, err := s.createRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "first-ruler", Name: name})
		if err != nil {
			t.Fatal(err)
		}
		yes := true
		scope, err := s.startSession(ctx, world.RulerRef{WorldID: s.worldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
			MailEntry: &world.MailEntryOptions{BoardID: "board", PlayerID: player, CopyToBBS: &yes}})
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	finisher := create("Mara", 42)
	pursuer := create("Ilen", 43)
	optOut := create("Lyra", 44)
	observer := create("Neri", 45)
	otherCycle := create("Ida", 46)
	withdrew := create("Ash", 47)
	inTx := func(apply func(*sql.Tx) error) {
		t.Helper()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := apply(tx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	start := func(scope world.Scope) world.WestgateScene {
		t.Helper()
		receipt, err := s.startWestgate(ctx, world.WestgateStart{
			Scope: scope, CommandID: "enter", Approach: expedition.ApproachGallery, PartySize: 1,
		})
		if err != nil || receipt.Scene.Revision == 0 {
			t.Fatalf("could not enter the real expedition: %+v, %v", receipt, err)
		}
		return receipt.Scene
	}
	begin := start(finisher)
	start(pursuer)
	start(optOut)
	retreat := start(withdrew)
	atStair, err := s.orderWestgate(ctx, world.WestgateOrder{
		Scope: withdrew, CommandID: "stair", Revision: retreat.Revision,
		Order: expedition.Command{Kind: expedition.Move, At: expedition.Point{X: 11, Y: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := s.orderWestgate(ctx, world.WestgateOrder{
		Scope: withdrew, CommandID: "retreat", Revision: atStair.Scene.Revision, Order: expedition.Command{Kind: expedition.Retreat},
	}); err != nil || result.Scene.Result == nil || result.Scene.Result.Outcome != expedition.Withdrew {
		t.Fatalf("could not withdraw from the real expedition: %+v, %v", result, err)
	}
	inTx(func(tx *sql.Tx) error {
		return beginWestgatePursuit(ctx, tx, otherCycle, 2)
	})

	now = now.Add(4 * time.Second)
	current, err := s.tick(ctx)
	if err != nil || current.BoardDay != "2026-12-10" {
		t.Fatalf("expected the world to advance while the mission was in progress: %+v, %v", current, err)
	}
	newDay := create("Jo", 48)
	start(newDay)
	finisher, err = s.startSession(ctx, world.RulerRef{WorldID: s.worldID, OwnerID: finisher.OwnerID, RulerID: finisher.RulerID})
	if err != nil || finisher.BoardDay != current.BoardDay {
		t.Fatalf("new controller did not receive the new allowance day: %+v, %v", finisher, err)
	}
	inTx(func(tx *sql.Tx) error {
		// Set a deterministic endgame so the receipt and notice assertions use
		// the real final action without replaying the entire tactical fixture.
		encounter, err := loadWestgate(ctx, tx, finisher)
		if err != nil {
			return err
		}
		encounter.state.CrossingOpen = true
		for i := range encounter.state.Actors {
			actor := &encounter.state.Actors[i]
			if actor.Team == expedition.Crew {
				actor.Crew, actor.Escaped = expedition.Safe, true
			}
			if actor.ID == encounter.state.Active {
				actor.At = expedition.Point{X: 11, Y: 2}
			}
		}
		return encounter.save(ctx, tx, finisher)
	})
	order := world.WestgateOrder{Scope: finisher, CommandID: "leave", Revision: begin.Revision, Order: expedition.Command{Kind: expedition.Leave}}
	result, err := s.orderWestgate(ctx, order)
	if err != nil || result.Scene.Result == nil || !result.Scene.Result.FreightReady || result.Scene.Result.Outcome != expedition.Departed {
		t.Fatalf("the real completion did not settle: %+v, %v", result, err)
	}
	if replay, err := s.orderWestgate(ctx, order); err != nil || !reflect.DeepEqual(replay, result) {
		t.Fatalf("replayed result differs from the saved receipt: %v", err)
	}
	inTx(func(tx *sql.Tx) error {
		_, err := mail.SetCopiesTx(ctx, tx, optOut, false)
		return err
	})

	var drafts int
	var due int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), MIN(due_ns) FROM realm_mail_rollover WHERE published = 0`).Scan(&drafts, &due); err != nil ||
		drafts != 2 || due != current.NextRollover.UnixNano() {
		t.Fatalf("late completion queued %d drafts for %v: %v", drafts, time.Unix(0, due).UTC(), err)
	}
	if _, err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	list := func(scope world.Scope) world.MailPage {
		t.Helper()
		var page world.MailPage
		inTx(func(tx *sql.Tx) error {
			var err error
			page, err = mail.ListTx(ctx, tx, world.MailListRequest{Scope: scope})
			return err
		})
		return page
	}
	if page := list(pursuer); len(page.Notices) != 1 || page.Notices[0].Subject != "Welcome to The Realms" {
		t.Fatalf("mission appeared before the next actual rollover: %+v", page)
	}
	now = current.NextRollover.Add(time.Second)
	if _, err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		scope world.Scope
		copy  world.MailCopyState
	}{{pursuer, world.CopyPending}, {optOut, world.InGameOnly}} {
		page := list(test.scope)
		if len(page.Notices) != 2 || page.Notices[0].Subject != "Mara completed the Westgate rescue" ||
			!page.Notices[0].ReceivedAt.Equal(current.NextRollover) || page.Notices[0].CopyState != test.copy {
			t.Fatalf("rolled-over mission: %+v", page)
		}
		inTx(func(tx *sql.Tx) error {
			notice, err := mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: test.scope, Number: page.Notices[0].Number})
			if err == nil && !strings.Contains(notice.Body, "brought both engineers to safety") {
				t.Fatalf("notice lost its committed report: %+v", notice)
			}
			return err
		})
	}
	for _, excluded := range []world.Scope{finisher, observer, otherCycle, withdrew, newDay} {
		if page := list(excluded); len(page.Notices) != 1 || page.Notices[0].Subject != "Welcome to The Realms" {
			t.Fatalf("unrelated ruler received a mission letter: %+v", page)
		}
	}
}
