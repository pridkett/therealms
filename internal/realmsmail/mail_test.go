package realmsmail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/world"
	_ "modernc.org/sqlite"
)

const testWorld = "westgate"

var (
	alice = world.MailAccount{WorldID: testWorld, OwnerID: "alice", BoardID: "board", PlayerID: 101}
	bob   = world.MailAccount{WorldID: testWorld, OwnerID: "bob", BoardID: "board", PlayerID: 102}
	west  = world.Scope{WorldID: testWorld, OwnerID: alice.OwnerID, RulerID: "west"}
	iron  = world.Scope{WorldID: testWorld, OwnerID: alice.OwnerID, RulerID: "iron"}
	north = world.Scope{WorldID: testWorld, OwnerID: bob.OwnerID, RulerID: "north"}
	epoch = time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC)
)

func TestFirstEntryIsAccountWideAndRulerMessagesArePrivate(t *testing.T) {
	ctx := t.Context()
	db, _ := testDatabase(t)
	mail := newStore(db, testWorld, func() time.Time { return epoch }, doormail.Binding{BoardID: "board"}, nil)
	if prefs, err := mail.Entry(ctx, alice); err != nil || !prefs.FirstEntryRequired || !prefs.CopyToBBS {
		t.Fatalf("new entry = %+v, %v", prefs, err)
	}
	no := false
	prefs := firstEntry(t, mail, alice, &no)
	if prefs.FirstEntryRequired || prefs.CopyToBBS {
		t.Fatalf("opted-out entry = %+v", prefs)
	}
	if prefs = firstEntry(t, mail, alice, nil); prefs.CopyToBBS {
		t.Fatalf("a later entry changed Alice's preference: %+v", prefs)
	}
	firstEntry(t, mail, bob, &no)

	first := publish(t, mail, NoticeInput{
		RulerID: west.RulerID, Kind: "campaign", EventKey: "siege:w", Sender: "Westgate",
		Subject: "The west bank is under siege", Body: "Raise the bridge at dawn.", Format: doormail.Plain,
		ReceivedAt: epoch, AllowBBSCopy: true,
	})
	second := publish(t, mail, NoticeInput{
		RulerID: iron.RulerID, Kind: "invitation", EventKey: "raid:i", Sender: "Mara", Subject: "Escort the quarry crew",
		Body: "Meet at the mill.", Format: doormail.Plain, ReceivedAt: epoch, AllowBBSCopy: true,
	})
	if first == second {
		t.Fatal("ruler notice IDs collided")
	}
	page := list(t, mail, world.MailListRequest{Scope: west, Limit: 1})
	if len(page.Notices) != 1 || page.Notices[0].Number != first || page.Notices[0].Body != "" ||
		page.Notices[0].CopyState != world.InGameOnly || page.NextBefore != first || page.Unread != 2 {
		t.Fatalf("first page = %+v", page)
	}
	welcome := list(t, mail, world.MailListRequest{Scope: west, Before: page.NextBefore})
	if len(welcome.Notices) != 1 || welcome.Notices[0].Subject != welcomeSubject || welcome.NextBefore != 0 {
		t.Fatalf("one account welcome expected: %+v", welcome)
	}
	alt := list(t, mail, world.MailListRequest{Scope: iron})
	if len(alt.Notices) != 2 || alt.Notices[0].Number != second || alt.Notices[1].Number != welcome.Notices[0].Number {
		t.Fatalf("second ruler got a private notice or duplicate welcome: %+v", alt)
	}
	other := list(t, mail, world.MailListRequest{Scope: north})
	if len(other.Notices) != 1 || other.Notices[0].Number == welcome.Notices[0].Number {
		t.Fatalf("other owner saw somebody else's mail: %+v", other)
	}
	if _, err := within(ctx, db, func(tx *sql.Tx) (world.MailNotice, error) {
		return mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: iron, Number: first})
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ruler isolation: %v", err)
	}
	read, err := within(ctx, db, func(tx *sql.Tx) (world.MailNotice, error) {
		return mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: west, Number: first})
	})
	if err != nil || read.Body != "Raise the bridge at dawn." || read.Unread || !read.FirstRead {
		t.Fatalf("read notice = %+v, %v", read, err)
	}
	readAgain, err := within(ctx, db, func(tx *sql.Tx) (world.MailNotice, error) {
		return mail.ReadTx(ctx, tx, world.MailReadRequest{Scope: west, Number: first})
	})
	if err != nil || readAgain.FirstRead || readAgain.Unread {
		t.Fatalf("reopened notice = %+v, %v", readAgain, err)
	}
	if page := list(t, mail, world.MailListRequest{Scope: west}); page.Unread != 1 {
		t.Fatalf("read state did not persist: %+v", page)
	}
}

func TestOfflineMailRepairsBindingAndReplaysLostReceiptOnce(t *testing.T) {
	ctx := t.Context()
	db, path := testDatabase(t)
	board := startTestBoard(t)
	now := epoch
	config := func() (*Store, func()) {
		return Open(db, testWorld, func() time.Time { return now })
	}
	mail, closeTransport := config()
	firstEntry(t, mail, alice, nil)
	firstEntry(t, mail, alice, nil)

	board.setState(doormail.Disabled)
	if err := mail.deliverBatch(ctx); err != nil {
		t.Fatal(err)
	}
	if diag, err := mail.Diagnostics(ctx); err != nil || diag.Binding.State != doormail.Disabled ||
		diag.Pending != 1 || diag.OldestPending == nil || diag.LastAck != nil {
		t.Fatalf("disabled diagnostic = %+v, %v", diag, err)
	}
	if got := board.receipts(); got != 0 {
		t.Fatalf("disabled identity received %d letters", got)
	}
	board.setState(doormail.Ready)
	board.loseNextAck()
	if err := mail.deliverBatch(ctx); err != nil {
		t.Fatal(err)
	}
	if got := board.receipts(); got != 1 {
		t.Fatalf("board did not file one copy before losing its acknowledgment: %d", got)
	}
	if diag, err := mail.Diagnostics(ctx); err != nil || diag.Pending != 1 || diag.LastAck != nil {
		t.Fatalf("ambiguous copy diagnostic = %+v, %v", diag, err)
	}

	closeTransport()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openTestDatabase(t, path)
	defer db.Close()
	now = epoch.Add(time.Minute)
	mail, closeTransport = config()
	defer closeTransport()
	if err := mail.recoverClaims(ctx); err != nil {
		t.Fatal(err)
	}
	if err := mail.deliverBatch(ctx); err != nil {
		t.Fatal(err)
	}
	notice := list(t, mail, world.MailListRequest{Scope: west}).Notices
	if len(notice) != 1 || notice[0].CopyState != world.CopyDelivered || board.receipts() != 1 {
		t.Fatalf("retried copy = %+v, board count %d", notice, board.receipts())
	}
	diag, err := mail.Diagnostics(ctx)
	if err != nil || diag.Binding.State != doormail.Ready || diag.Pending != 0 ||
		diag.LastAck == nil || !diag.LastAck.Equal(now) || diag.Binding.Identity.DisplayName != "Westgate" {
		t.Fatalf("repaired diagnostic = %+v, %v", diag, err)
	}
	request := world.MailTestRequest{MailAdminRequest: world.MailAdminRequest{WorldID: testWorld},
		RecipientID: bob.PlayerID, RequestID: "test-1"}
	ack1, err := mail.SendTest(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	ack2, err := mail.SendTest(ctx, request)
	if err != nil || ack1 != ack2 || board.receipts() != 2 {
		t.Fatalf("operator test receipts = %+v, %+v, %v, letters %d", ack1, ack2, err, board.receipts())
	}
}

func TestRolloverRespectsOptOutAndAnInflightAcknowledgment(t *testing.T) {
	ctx := t.Context()
	db, _ := testDatabase(t)
	now := epoch
	mail := newStore(db, testWorld, func() time.Time { return now }, doormail.Binding{BoardID: "board"}, nil)
	firstEntry(t, mail, alice, nil)
	firstEntry(t, mail, bob, nil)
	inflight, err := mail.claim(ctx, "board")
	if err != nil || inflight.notice.RecipientID != alice.PlayerID {
		t.Fatalf("claim = %+v, %v", inflight, err)
	}
	chooseCopies(t, mail, west, false)
	chooseCopies(t, mail, north, false)
	if err := mail.finish(ctx, inflight, doormail.Receipt{MessageID: 9}, nil); err != nil {
		t.Fatal(err)
	}
	boundary := epoch.Add(8 * time.Hour)
	draft := NoticeInput{
		RulerID: iron.RulerID, EventKey: "mill:mission:completed", Kind: "mission", Sender: "The Realms",
		Subject: "Mara repaired the mill", Body: "Search the noticeboard at Westgate.",
		Format: doormail.Plain, AllowBBSCopy: true,
	}
	for range 2 {
		_, err := within(ctx, db, func(tx *sql.Tx) (struct{}, error) {
			return struct{}{}, mail.QueueForRolloverTx(ctx, tx, boundary, draft)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(list(t, mail, world.MailListRequest{Scope: iron}).Notices) != 1 {
		t.Fatal("mission notice leaked before rollover")
	}
	_, err = within(ctx, db, func(tx *sql.Tx) (struct{}, error) {
		if err := mail.PublishRolloverTx(ctx, tx, boundary); err != nil {
			t.Fatal(err)
		}
		return struct{}{}, errors.New("rollover checkpoint did not commit")
	})
	if err == nil || len(list(t, mail, world.MailListRequest{Scope: iron}).Notices) != 1 {
		t.Fatal("rolled-back checkpoint retained a private notice")
	}
	now = boundary.Add(2 * time.Hour)
	for range 2 {
		_, err := within(ctx, db, func(tx *sql.Tx) (struct{}, error) {
			return struct{}{}, mail.PublishRolloverTx(ctx, tx, now)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := within(ctx, db, func(tx *sql.Tx) (struct{}, error) {
		return struct{}{}, mail.QueueForRolloverTx(ctx, tx, boundary, draft)
	}); err != nil {
		t.Fatalf("published draft did not accept its original replay: %v", err)
	}
	if _, err := within(ctx, db, func(tx *sql.Tx) (struct{}, error) {
		return struct{}{}, mail.QueueForRolloverTx(ctx, tx, boundary.Add(24*time.Hour), draft)
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("published event accepted an altered boundary: %v", err)
	}
	chooseCopies(t, mail, iron, true)
	if _, err := mail.claim(ctx, "board"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("reenabling copies restored a suppressed or past notice: %v", err)
	}
	listed := list(t, mail, world.MailListRequest{Scope: iron}).Notices
	if len(listed) != 2 || listed[0].Subject != draft.Subject || !listed[0].ReceivedAt.Equal(boundary) ||
		listed[0].CopyState != world.InGameOnly || listed[1].CopyState != world.CopyDelivered {
		t.Fatalf("rollover inbox = %+v", listed)
	}
	draft.Kind, draft.EventKey, draft.ReceivedAt = "campaign", "siege:westgate", now
	n := publish(t, mail, draft)
	claim, err := mail.claim(ctx, "board")
	if err != nil || claim.number != n {
		t.Fatalf("a new notice after re-enabling did not queue: %+v, %v", claim, err)
	}
	chooseCopies(t, mail, west, false)
	chooseCopies(t, mail, west, true)
	if err := mail.finish(ctx, claim, doormail.Receipt{}, doormail.ErrUnavailable); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if _, err := mail.claim(ctx, "board"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("re-enabling copies retried a pre-opt-out in-flight failure: %v", err)
	}
}

func testDatabase(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "world.db")
	db := openTestDatabase(t, path)
	t.Cleanup(func() { db.Close() })
	_, err := db.ExecContext(t.Context(), `
		CREATE TABLE world (id TEXT PRIMARY KEY);
		CREATE TABLE rulers (world_id TEXT NOT NULL REFERENCES world(id), ruler_id TEXT NOT NULL,
			owner_id TEXT NOT NULL, PRIMARY KEY(world_id, ruler_id));
		INSERT INTO world VALUES ('westgate');
		INSERT INTO rulers VALUES ('westgate','west','alice'),('westgate','iron','alice'),('westgate','north','bob');
		`+Migration)
	if err != nil {
		t.Fatal(err)
	}
	return db, path
}

func openTestDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	return db
}

func within[T any](ctx context.Context, db *sql.DB, f func(*sql.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	value, err := f(tx)
	if err != nil {
		return zero, err
	}
	return value, tx.Commit()
}

func firstEntry(t *testing.T, mail *Store, account world.MailAccount, copies *bool) world.MailPreferences {
	t.Helper()
	prefs, err := within(t.Context(), mail.db, func(tx *sql.Tx) (world.MailPreferences, error) {
		return mail.FirstEntryTx(t.Context(), tx, account, copies)
	})
	if err != nil {
		t.Fatal(err)
	}
	return prefs
}

func publish(t *testing.T, mail *Store, notice NoticeInput) int64 {
	t.Helper()
	number, err := within(t.Context(), mail.db, func(tx *sql.Tx) (int64, error) {
		return mail.PublishTx(t.Context(), tx, notice)
	})
	if err != nil {
		t.Fatal(err)
	}
	return number
}

func list(t *testing.T, mail *Store, req world.MailListRequest) world.MailPage {
	t.Helper()
	page, err := within(t.Context(), mail.db, func(tx *sql.Tx) (world.MailPage, error) {
		return mail.ListTx(t.Context(), tx, req)
	})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func chooseCopies(t *testing.T, mail *Store, scope world.Scope, enabled bool) {
	t.Helper()
	_, err := within(t.Context(), mail.db, func(tx *sql.Tx) (world.MailPreferences, error) {
		return mail.SetCopiesTx(t.Context(), tx, scope, enabled)
	})
	if err != nil {
		t.Fatal(err)
	}
}

type testBoard struct {
	t       *testing.T
	mu      sync.Mutex
	state   doormail.State
	lostAck bool
	mail    map[doormail.Notice]doormail.Receipt
}

func startTestBoard(t *testing.T) *testBoard {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "realms-mail-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "board.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	board := &testBoard{t: t, state: doormail.MissingBinding, mail: map[doormail.Notice]doormail.Receipt{}}
	server := &http.Server{Handler: http.HandlerFunc(board.reply)}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	t.Setenv("RENEGADE_MAIL_SOCKET", socket)
	t.Setenv("RENEGADE_MAIL_CREDENTIAL", "board-token")
	t.Setenv(serviceContextEnv, `{"board_id":"board","installation_id":"westgate","service_identity_status":"missing_binding"}`)
	return board
}

func (b *testBoard) setState(state doormail.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = state
}

func (b *testBoard) loseNextAck() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lostAck = true
}

func (b *testBoard) receipts() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.mail)
}

func (b *testBoard) reply(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != doormail.Path || r.Header.Get("Authorization") != "Bearer board-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Method == http.MethodGet {
		binding := doormail.Binding{BoardID: "board", InstallationID: testWorld, State: b.state}
		if b.state == doormail.Ready || b.state == doormail.Disabled {
			binding.Identity = &doormail.ServiceIdentity{ID: "sender-1", DisplayName: "Westgate", InstallationID: testWorld}
		}
		_ = json.NewEncoder(w).Encode(binding)
		return
	}
	if b.state != doormail.Ready {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var notice doormail.Notice
	if err := json.NewDecoder(r.Body).Decode(&notice); err != nil || notice.BoardID != "board" || notice.RecipientID == 0 {
		w.WriteHeader(http.StatusBadRequest)
		b.t.Errorf("board copy = %+v, %v", notice, err)
		return
	}
	receipt, exists := b.mail[notice]
	if !exists {
		receipt = doormail.Receipt{MessageID: int64(len(b.mail) + 1)}
		b.mail[notice] = receipt
	}
	if b.lostAck {
		b.lostAck = false
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
		return
	}
	_ = json.NewEncoder(w).Encode(receipt)
}
