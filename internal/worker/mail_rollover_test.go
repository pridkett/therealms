package worker

import (
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
)

func TestCalendarCommitsDuePrivateMailWithItsCheckpoint(t *testing.T) {
	ctx := t.Context()
	config := testConfig(t)
	clock := time.Date(2026, 12, 9, 23, 59, 58, 0, time.UTC)
	s, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	s.now = func() time.Time { return clock }
	mail, closeMail := realmsmail.Open(s.db, s.worldID, s.now)
	defer closeMail()
	s.mail = mail
	if err := s.initializeCalendar(ctx, "UTC", "00:00", ""); err != nil {
		t.Fatal(err)
	}
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 12)}
	ruler, err := s.createRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "west", Name: "West"})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	scope, err := s.startSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
		MailEntry: &world.MailEntryOptions{BoardID: "board", PlayerID: 12, CopyToBBS: &no},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if err := mail.QueueForRolloverTx(ctx, tx, calendar.NextRollover, realmsmail.NoticeInput{
		RulerID: ruler.ID, EventKey: "winch-repaired", Kind: "mission", Sender: "Westgate",
		Subject: "The winch is repaired", Body: "The road is open.", Format: doormail.Plain, AllowBBSCopy: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(4 * time.Second)
	due, err := s.tick(ctx)
	if err != nil || !due.LastRollover.Equal(calendar.NextRollover) {
		t.Fatalf("calendar after crossing the boundary = %+v, %v", due, err)
	}
	var received int64
	var outbox int
	err = s.db.QueryRowContext(ctx, `
		SELECT n.received_ns, count(o.number) FROM realm_mail_notices n
		LEFT JOIN realm_mail_outbox o ON o.number = n.number WHERE n.kind = 'mission' GROUP BY n.number`).
		Scan(&received, &outbox)
	if err != nil || received != due.LastRollover.UnixNano() || outbox != 0 || scope.BoardDay == due.BoardDay {
		t.Fatalf("rollover mail = %d, copy count %d, pinned day %s, %v", received, outbox, scope.BoardDay, err)
	}
	if _, err := s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM realm_mail_notices WHERE kind = 'mission'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("replayed calendar produced %d mission notices: %v", count, err)
	}
}
