package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pridkett/therealms/world"
)

func TestSessionPinsBoardDayAcrossRolloverAndCamping(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-10T06:55:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	original := testSession(t, ctx, client, config.WorldID)
	if original.BoardDay != "2026-12-09" {
		t.Fatalf("assigned day before 02:00 local = %s", original.BoardDay)
	}
	move := world.SpendMovement{Scope: original, CommandID: "approach", Amount: 84}
	firstReceipt, err := client.SpendMovement(ctx, move)
	if err != nil || firstReceipt.Outcome != world.Spent || firstReceipt.Snapshot.RemainingMovement != 12 {
		t.Fatalf("pre-rollover movement = %+v, %v", firstReceipt, err)
	}
	clock.Store(instant("2026-12-10T07:05:00Z").UnixNano())

	forged := original
	forged.BoardDay = "2026-12-10"
	_, err = client.Snapshot(ctx, forged)
	checkRemoteError(t, err, "invalid_session")
	move.CommandID, move.ExpectedRevision, move.Amount = "enter", 1, 12
	if receipt, err := client.SpendMovement(ctx, move); err != nil || receipt.Outcome != world.Spent || receipt.Snapshot.RemainingMovement != 0 || receipt.Snapshot.BoardDay != original.BoardDay {
		t.Fatalf("post-rollover movement in old session = %+v, %v", receipt, err)
	}
	rest := world.AdvanceExpedition{Scope: original, CommandID: "rest-a-week", Seconds: 7 * 24 * 60 * 60}
	if receipt, err := client.AdvanceExpedition(ctx, rest); err != nil || receipt.Outcome != world.ExpeditionAdvanced || receipt.Snapshot.RemainingMovement != 0 {
		t.Fatalf("expedition advance = %+v, %v", receipt, err)
	}
	calendar, err := client.Calendar(ctx, config.WorldID)
	if err != nil || calendar.BoardDay != "2026-12-10" ||
		!calendar.CampaignTime.Equal(instant("2026-12-10T07:05:00Z")) ||
		!calendar.LastRollover.Equal(instant("2026-12-10T07:00:00Z")) ||
		!calendar.NextRollover.Equal(instant("2026-12-11T07:00:00Z")) {
		t.Fatalf("calendar after camp = %+v, %v", calendar, err)
	}

	if err := client.EndSession(ctx, original); err != nil {
		t.Fatal(err)
	}
	_, err = client.Snapshot(ctx, original)
	checkRemoteError(t, err, "invalid_session")
	reconnected := testSession(t, ctx, client, config.WorldID)
	if reconnected.BoardDay != "2026-12-10" || reconnected.SessionID == original.SessionID {
		t.Fatalf("new session = %+v", reconnected)
	}
	replay := world.SpendMovement{Scope: reconnected, CommandID: "approach", Amount: 84}
	if receipt, err := client.SpendMovement(ctx, replay); err != nil || receipt != firstReceipt {
		t.Fatalf("replay on new day = %+v, %v; want %+v", receipt, err, firstReceipt)
	}
	rest.Scope = reconnected
	if receipt, err := client.AdvanceExpedition(ctx, rest); err != nil || receipt.Snapshot.ExpeditionSeconds != rest.Seconds {
		t.Fatalf("replay camp = %+v, %v", receipt, err)
	}
	snapshot, err := client.Snapshot(ctx, reconnected)
	if err != nil || snapshot.RemainingMovement != 96 || snapshot.Revision != 0 ||
		snapshot.ExpeditionSeconds != rest.Seconds || snapshot.ExpeditionRevision != 1 {
		t.Fatalf("new day snapshot = %+v, %v", snapshot, err)
	}
}

func TestWorkerCatchesUpCalendarAndCampaignOnce(t *testing.T) {
	config, clock := timedConfig(t, instant("2026-12-09T06:00:00Z"))
	client, shutdown, ctx := runTimedWorld(t, config)
	effect := func(id, stamp string) world.CampaignEffect {
		return world.CampaignEffect{WorldID: config.WorldID, ID: id, Kind: "project_ready", EffectiveAt: instant(stamp)}
	}
	caravan := func(id, ruler, dispatch string) world.CampaignEffect {
		next := effect(id, "2026-12-10T08:00:00Z")
		next.Kind = "caravan_arrival"
		next.Arrival = &world.CaravanArrival{SiteID: "ironford", RulerID: ruler, DispatchedAt: instant(dispatch)}
		return next
	}
	mid := effect("between-tied-arrivals", "2026-12-10T08:00:00Z")
	queued := []world.CampaignEffect{
		caravan("late-dispatch", "ada", "2026-12-09T07:59:01.100Z"),
		mid,
		caravan("early-ruler-z", "zora", "2026-12-09T07:59:00.100Z"),
		caravan("early-ruler-a", "amber", "2026-12-09T07:59:00.900Z"),
		effect("early-project", "2026-12-09T06:30:00Z"),
		effect("later-project", "2026-12-10T12:00:00Z"),
	}
	for _, item := range queued {
		if err := client.ScheduleCampaignEffect(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	shutdown()
	clock.Store(instant("2026-12-10T09:00:00Z").UnixNano())
	// Reopen with omitted flags. The stored New York reset remains at 02:00.
	config.BoardZone, config.BoardReset = "", ""
	restarted, stopRestarted, restartedCtx := runTimedWorld(t, config)
	assertCampaignCount(t, config.Database, 7)
	want := []string{
		"early-project", "rollover:2026-12-09", "rollover:2026-12-10",
		"early-ruler-a", "between-tied-arrivals", "early-ruler-z", "late-dispatch",
	}
	events, err := restarted.CampaignEvents(restartedCtx, config.WorldID, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for index, event := range events {
		if event.Cursor != int64(index+1) {
			t.Fatalf("event cursor = %d at index %d", event.Cursor, index)
		}
		got = append(got, event.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("campaign event order = %v; want %v", got, want)
	}
	if err := restarted.ScheduleCampaignEffect(restartedCtx, queued[0]); err != nil {
		t.Fatal("resubmitting an applied effect:", err)
	}
	changed := queued[0]
	changed.EffectiveAt = instant("2026-12-10T10:00:00Z")
	checkRemoteError(t, restarted.ScheduleCampaignEffect(restartedCtx, changed), "campaign_effect_conflict")

	stopRestarted()
	_, _, _ = runTimedWorld(t, config)
	assertCampaignCount(t, config.Database, 7)
	// Advance the wall clock with no connected clients. Observe the durable
	// output directly so no request kicks off calendar processing.
	clock.Store(instant("2026-12-10T12:30:00Z").UnixNano())
	deadline := time.Now().Add(3 * time.Second)
	for campaignCount(t, config.Database) != 8 {
		if time.Now().After(deadline) {
			t.Fatal("offline calendar did not deliver the last scheduled effect")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCalendarUsesLocalDSTBoundaries(t *testing.T) {
	cases := []struct {
		day, reset, want string
	}{
		{"2026-03-08", "02:30", "2026-03-08T07:00:00Z"},
		{"2026-11-01", "01:30", "2026-11-01T05:30:00Z"},
		{"2026-03-09", "02:30", "2026-03-09T06:30:00Z"},
		{"2026-11-02", "01:30", "2026-11-02T06:30:00Z"},
	}
	for _, tc := range cases {
		clock, err := newBoardClock("America/New_York", tc.reset)
		if err != nil {
			t.Fatal(err)
		}
		day, err := time.Parse(time.DateOnly, tc.day)
		if err != nil {
			t.Fatal(err)
		}
		if boundary := clock.atReset(day); !boundary.Equal(instant(tc.want)) {
			t.Errorf("%s reset %s = %s; want %s", tc.day, tc.reset, boundary, tc.want)
		}
	}
}

func TestClockMigrationPreservesOriginalCommandReceipt(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	db, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	scope := world.Scope{WorldID: config.WorldID, OwnerID: "42", RulerID: "ruler-1", BoardDay: "2026-12-09"}
	command := world.SpendMovement{Scope: scope, CommandID: "old-move", Amount: 12}
	receipt := world.Receipt{CommandID: command.CommandID, Outcome: world.Spent, EventCursor: 1,
		Snapshot: world.Snapshot{Scope: scope, Revision: 1, RemainingMovement: 84}}
	for _, statement := range []string{
		migrations[0], "PRAGMA user_version = 1",
		"INSERT INTO world VALUES ('westgate', 1)",
		"INSERT INTO rulers VALUES ('westgate', 'ruler-1', '42')",
		"INSERT INTO movement VALUES ('westgate', 'ruler-1', '2026-12-09', 1, 84)",
		"INSERT INTO events VALUES (1, 'westgate', 'ruler-1', '2026-12-09', 'movement_spent', 1, 12)",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("INSERT INTO command_receipts VALUES (?, ?, ?, ?, ?)",
		scope.WorldID, scope.RulerID, command.CommandID, encodeFixture(t, command), encodeFixture(t, receipt)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	client, _, ctx := runTimedWorld(t, config)
	command.Scope = testSession(t, ctx, client, config.WorldID)
	got, err := client.SpendMovement(ctx, command)
	if err != nil || got != receipt {
		t.Fatalf("migrated receipt = %+v, %v; want %+v", got, err, receipt)
	}
}

func instant(text string) time.Time {
	stamp, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		panic(err)
	}
	return stamp
}

func timedConfig(t *testing.T, now time.Time) (Config, *atomic.Int64) {
	t.Helper()
	config := testConfig(t)
	config.BoardZone, config.BoardReset = "America/New_York", "02:00"
	var clock atomic.Int64
	clock.Store(now.UnixNano())
	config.Now = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	return config, &clock
}

func runTimedWorld(t *testing.T, config Config) (*world.Client, func(), context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, config) }()
	client := world.NewClient(config.Socket)
	stop := sync.OnceFunc(func() {
		client.Close()
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	waitForStatus(t, ctx, client, config.WorldID)
	return client, stop, ctx
}

func campaignCount(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM campaign_events").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertCampaignCount(t *testing.T, path string, want int) {
	t.Helper()
	if count := campaignCount(t, path); count != want {
		t.Fatalf("durable campaign event count is %d; want %d", count, want)
	}
}

func encodeFixture(t *testing.T, v any) []byte {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
