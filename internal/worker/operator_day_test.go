package worker

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func TestOperatorResetDayRestoresMovementAndPreservesClaims(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, now)
	client, _, ctx := runTimedWorld(t, config)
	first := testSession(t, ctx, client, config.WorldID)
	otherOwner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "43"}
	other := createTestRuler(t, ctx, client, otherOwner, "Companion")
	second, err := client.StartSession(ctx, world.RulerRef{WorldID: config.WorldID, OwnerID: otherOwner.OwnerID, RulerID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	spent := world.SpendMovement{Scope: first, CommandID: "before-reset", Amount: 84}
	original, err := client.SpendMovement(ctx, spent)
	if err != nil || original.Outcome != world.Spent {
		t.Fatalf("movement before reset = %+v, %v", original, err)
	}
	before, err := client.Calendar(ctx, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.ScheduleCampaignEffect(ctx, world.CampaignEffect{
		WorldID: config.WorldID, ID: "tomorrow", Kind: "project_ready", EffectiveAt: before.NextRollover,
	}); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`INSERT INTO westgate_pursuits VALUES (?, ?, 1, ?, 1)`,
		`INSERT INTO westgate_mission_claims (world_id, ruler_id, site_cycle, mission_day, lead_ruler_id, first_freight, awards_json)
		 VALUES (?, ?, 1, ?, (SELECT ruler_id FROM westgate_pursuits WHERE site_cycle = 1), 1, '[]')`,
		`INSERT INTO recruitment_rerolls VALUES (?, ?, ?, 9)`,
	} {
		if _, err := db.ExecContext(ctx, stmt, first.WorldID, first.RulerID, first.BoardDay); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO movement VALUES (?, ?, ?, 5, 120)`, second.WorldID, second.RulerID, second.BoardDay); err != nil {
		t.Fatal(err)
	}
	request := world.OperatorDayRequest{WorldID: config.WorldID, BoardDay: original.Snapshot.BoardDay, RequestID: "reset"}
	after, err := client.ResetDay(ctx, request)
	if err != nil || after != before {
		t.Fatalf("reset changed calendar from %+v to %+v, %v", before, after, err)
	}
	for _, check := range []struct {
		scope     world.Scope
		remaining int
		revision  int64
	}{{first, 96, 2}, {second, 120, 6}} {
		current, err := client.Snapshot(ctx, check.scope)
		if err != nil || current.RemainingMovement != check.remaining || current.Revision != check.revision {
			t.Fatalf("reset snapshot = %+v, %v; want %d movement at revision %d", current, err, check.remaining, check.revision)
		}
	}
	if replayed, err := client.SpendMovement(ctx, spent); err != nil || replayed != original {
		t.Fatalf("reset altered previous movement receipt: %+v, %v", replayed, err)
	}
	spent.CommandID, spent.ExpectedRevision, spent.Amount = "stale-movement", 1, 5
	if receipt, err := client.SpendMovement(ctx, spent); err != nil || receipt.Outcome != world.RevisionConflict {
		t.Fatalf("old snapshot authorized movement after reset: %+v, %v", receipt, err)
	}
	spent.CommandID, spent.ExpectedRevision = "after-reset", 2
	if receipt, err := client.SpendMovement(ctx, spent); err != nil || receipt.Outcome != world.Spent {
		t.Fatalf("movement after reset = %+v, %v", receipt, err)
	}
	if replayed, err := client.ResetDay(ctx, request); err != nil || replayed != after {
		t.Fatalf("reset replay = %+v, %v", replayed, err)
	}
	if current, err := client.Snapshot(ctx, first); err != nil || current.RemainingMovement != 91 || current.Revision != 3 {
		t.Fatalf("retry reset refunded movement twice: %+v, %v", current, err)
	}
	var claims, rerolls, pending int
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM westgate_mission_claims WHERE first_freight = 1),
		(SELECT spent FROM recruitment_rerolls WHERE ruler_id = ?),
		(SELECT count(*) FROM campaign_effects WHERE applied = 0)`, first.RulerID).Scan(&claims, &rerolls, &pending); err != nil || claims != 1 || rerolls != 9 || pending != 1 {
		t.Fatalf("reset modified claims (%d), rerolls (%d), or pending effects (%d): %v", claims, rerolls, pending, err)
	}
	assertCampaignCount(t, config.Database, 0)
	clock.Store(before.NextWallRollover.Add(time.Minute).UnixNano())
	request.RequestID = "stale-reset"
	_, err = client.ResetDay(ctx, request)
	checkRemoteError(t, err, "stale_board_day")
	if current, err := client.Snapshot(ctx, first); err != nil || current.RemainingMovement != 91 {
		t.Fatalf("stale confirmation reset the old board day: %+v, %v", current, err)
	}
}

func TestOperatorAdvanceDayProcessesRolloverAndPreservesWallResetAcrossDST(t *testing.T) {
	wall := instant("2026-03-07T17:00:00Z")
	config, clock := timedConfig(t, wall)
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 41)}
	ruler := createTestRuler(t, ctx, client, owner, "Marshal")
	neighbor := createTestRuler(t, ctx, client, world.OwnerRef{WorldID: config.WorldID, OwnerID: "43"}, "Neighbor")
	copyMail := true
	ref := world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
		MailEntry: &world.MailEntryOptions{BoardID: "board", PlayerID: 41, CopyToBBS: &copyMail}}
	pinned, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	before, err := client.Calendar(ctx, config.WorldID)
	if err != nil || before.BoardDay != "2026-03-07" || !before.NextRollover.Equal(instant("2026-03-08T07:00:00Z")) {
		t.Fatalf("initial calendar = %+v, %v", before, err)
	}
	if _, err := client.SetMovementRules(ctx, world.TravelSettings{WorldID: config.WorldID,
		MovementRules: world.MovementRules{DailyHexes: 7, UnitsPerHex: 11}}); err != nil {
		t.Fatal(err)
	}
	if err := client.ScheduleCampaignEffect(ctx, world.CampaignEffect{
		WorldID: config.WorldID, ID: "spring-project", Kind: "project_ready", EffectiveAt: before.NextRollover.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	// Seed a real rollover notice so the test covers both the logical boundary and the wall-clock outbox.
	db, err := sql.Open("sqlite", config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mail, closeMail := realmsmail.Open(db, config.WorldID, config.Now)
	defer closeMail()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := mail.QueueForRolloverTx(ctx, tx, before.NextRollover, realmsmail.NoticeInput{
		RulerID: ruler.ID, EventKey: "spring-road", Kind: "mission", Sender: "Westgate",
		Subject: "The road is open", Body: "The spring work is complete.", Format: doormail.Plain, AllowBBSCopy: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := saveTown(ctx, tx, founder.Key{WorldID: config.WorldID, RulerID: ruler.ID}, town.State{
		ID: "town", Name: "Marsh Ward", Households: 20, Revision: 1,
		Cohorts: []town.Cohort{{Origin: "road", Pending: 20}}, NextProduction: wall.Add(72 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := saveSiege(ctx, tx, config.WorldID, siege.State{
		ID: "spring-siege", TownOrigin: "town", Town: "Marsh Ward", Attacker: neighbor.ID, Defender: ruler.ID,
		Army: "spring-army", Begun: wall, Checkpoint: wall, Phase: siege.Dry, Required: 2 * town.Day,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	request := world.OperatorDayRequest{WorldID: config.WorldID, BoardDay: before.BoardDay, RequestID: "advance-spring"}
	advanced, err := client.AdvanceDay(ctx, request)
	if err != nil || advanced.BoardDay != "2026-03-08" || !advanced.LastRollover.Equal(before.NextRollover) ||
		!advanced.NextWallRollover.Equal(before.NextRollover) || !advanced.NextRollover.Equal(instant("2026-03-09T06:00:00Z")) ||
		!advanced.CampaignTime.Equal(instant("2026-03-08T16:35:00Z")) {
		t.Fatalf("manual advance = %+v, %v", advanced, err)
	}
	if original, err := client.Snapshot(ctx, pinned); err != nil || original.BoardDay != before.BoardDay || original.RemainingMovement != 96 {
		t.Fatalf("manual advance changed the pinned session: %+v, %v", original, err)
	}
	newSession, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if current, err := client.Snapshot(ctx, newSession); err != nil || current.BoardDay != advanced.BoardDay || current.RemainingMovement != 77 {
		t.Fatalf("scheduled movement did not take effect: %+v, %v", current, err)
	}
	var received, delivery int64
	err = db.QueryRowContext(ctx, `SELECT n.received_ns, o.next_attempt_ns FROM realm_mail_notices n
		JOIN realm_mail_outbox o ON o.number = n.number WHERE n.kind = 'mission'`).Scan(&received, &delivery)
	if err != nil || received != before.NextRollover.UnixNano() || delivery != wall.UnixNano() {
		t.Fatalf("rollover notice = %d, wall delivery = %d, %v", received, delivery, err)
	}
	assertOperatorRolloverEffects(t, db, ruler.ID, 2, 2)

	stop()
	clock.Store(wall.Add(time.Hour).UnixNano())
	restarted, _, restartCtx := runTimedWorld(t, config)
	if replayed, err := restarted.AdvanceDay(restartCtx, request); err != nil || replayed != advanced {
		t.Fatalf("advance replay after restart = %+v, %v", replayed, err)
	}
	assertOperatorRolloverEffects(t, db, ruler.ID, 2, 2)
	stale := request
	stale.RequestID = "advance-stale"
	_, err = restarted.AdvanceDay(restartCtx, stale)
	checkRemoteError(t, err, "stale_board_day")
	calendar, err := restarted.Calendar(restartCtx, config.WorldID)
	if err != nil || calendar.BoardDay != advanced.BoardDay || !calendar.CampaignTime.After(advanced.CampaignTime) {
		t.Fatalf("campaign clock stalled across restart: %+v, %v", calendar, err)
	}
	clock.Store(advanced.NextWallRollover.Add(time.Minute).UnixNano())
	calendar, err = restarted.Calendar(restartCtx, config.WorldID)
	if err != nil || calendar.BoardDay != "2026-03-09" || !calendar.LastRollover.Equal(advanced.NextRollover) ||
		!calendar.NextWallRollover.Equal(instant("2026-03-09T06:00:00Z")) {
		t.Fatalf("natural reset after DST and manual advance = %+v, %v", calendar, err)
	}
	events, err := restarted.CampaignEvents(restartCtx, config.WorldID, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	if !slices.Equal(ids, []string{"rollover:2026-03-08", "spring-project", "rollover:2026-03-09"}) {
		t.Fatalf("manual and normal rollovers did not commit once each: %v", ids)
	}
	assertOperatorRolloverEffects(t, db, ruler.ID, 3, 4)
	var copies int
	if err := db.QueryRow("SELECT count(*) FROM realm_mail_notices WHERE kind = 'mission'").Scan(&copies); err != nil || copies != 1 {
		t.Fatalf("rollover retry produced %d notices: %v", copies, err)
	}
}

func assertOperatorRolloverEffects(t *testing.T, db *sql.DB, ruler string, citizens, reports int) {
	t.Helper()
	var gotCitizens, gotReports int
	err := db.QueryRow(`SELECT
		(SELECT json_extract(CAST(document AS TEXT), '$.citizens') FROM town_economies WHERE ruler_id = ?),
		(SELECT COUNT(*) FROM realm_mail_notices WHERE subject = 'Daily siege report')`, ruler).Scan(&gotCitizens, &gotReports)
	if err != nil || gotCitizens != citizens || gotReports != reports {
		t.Fatalf("rollover yielded %d citizens and %d siege reports, want %d and %d: %v", gotCitizens, gotReports, citizens, reports, err)
	}
}
