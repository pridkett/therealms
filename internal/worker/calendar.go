package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/pridkett/therealms/world"
)

const clockMigration = `
	CREATE TABLE board_calendar (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		board_zone TEXT NOT NULL,
		board_reset TEXT NOT NULL,
		board_day TEXT NOT NULL,
		last_rollover_ns INTEGER NOT NULL,
		next_rollover_ns INTEGER NOT NULL,
		campaign_time_ns INTEGER NOT NULL
	) STRICT;
	CREATE TABLE sessions (
		world_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		board_day TEXT NOT NULL,
		started_ns INTEGER NOT NULL,
		ended_ns INTEGER,
		PRIMARY KEY (world_id, session_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE expedition_time (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		seconds INTEGER NOT NULL CHECK (seconds > 0),
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE campaign_effects (
		sequence INTEGER PRIMARY KEY AUTOINCREMENT,
		world_id TEXT NOT NULL REFERENCES world(id),
		effect_id TEXT NOT NULL,
		effective_ns INTEGER NOT NULL,
		effect BLOB NOT NULL,
		applied INTEGER NOT NULL DEFAULT 0 CHECK (applied IN (0, 1)),
		UNIQUE (world_id, effect_id)
	) STRICT;
	CREATE INDEX campaign_effects_due
		ON campaign_effects(world_id, effective_ns, sequence) WHERE applied = 0;
	CREATE TABLE campaign_events (
		cursor INTEGER PRIMARY KEY AUTOINCREMENT,
		world_id TEXT NOT NULL REFERENCES world(id),
		effect_id TEXT NOT NULL,
		effect BLOB NOT NULL,
		UNIQUE (world_id, effect_id)
	) STRICT;`

const rolloverKind = "board_rollover"

var (
	errEffectID      = errors.New("campaign effect ID was already used for a different effect")
	errPastEffect    = errors.New("campaign effect precedes the committed clock")
	errCalendarSetup = errors.New("calendar settings differ from this world's saved configuration")
)

type boardClock struct {
	zone         *time.Location
	hour, minute int
}

func newBoardClock(zone, reset string) (boardClock, error) {
	location, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" || zone == "" {
		return boardClock{}, fmt.Errorf("invalid board timezone %q", zone)
	}
	parsed, err := time.Parse("15:04", reset)
	if err != nil || len(reset) != 5 {
		return boardClock{}, fmt.Errorf("invalid board reset time %q, expected HH:MM", reset)
	}
	return boardClock{zone: location, hour: parsed.Hour(), minute: parsed.Minute()}, nil
}

func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	h, minute, sec := t.Clock()
	return time.Date(y, m, d, h, minute, sec, t.Nanosecond(), time.UTC)
}

func (b boardClock) atReset(day time.Time) time.Time {
	y, m, d := day.Date()
	want := time.Date(y, m, d, b.hour, b.minute, 0, 0, time.UTC)
	guess := want.In(b.zone)
	var first, transition time.Time
	for _, offset := range []time.Duration{-36 * time.Hour, 0, 36 * time.Hour} {
		sample := guess.Add(offset)
		_, secondsEast := sample.Zone()
		candidate := want.Add(-time.Duration(secondsEast) * time.Second)
		if civil(candidate.In(b.zone)).Equal(want) && (first.IsZero() || candidate.Before(first)) {
			first = candidate
		}
		// A reset skipped by a forward clock change occurs at the first valid
		// local instant after the gap. A repeated reset uses its first occurrence.
		start, end := sample.ZoneBounds()
		for _, boundary := range []time.Time{start, end} {
			if !boundary.IsZero() && civil(boundary.In(b.zone)).After(want) &&
				civil(boundary.Add(-time.Nanosecond).In(b.zone)).Before(want) &&
				(transition.IsZero() || boundary.Before(transition)) {
				transition = boundary
			}
		}
	}
	if !first.IsZero() {
		return first.UTC()
	}
	return transition.UTC()
}

func (b boardClock) dayAt(now time.Time) time.Time {
	y, m, d := now.In(b.zone).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if now.Before(b.atReset(day)) {
		day = day.AddDate(0, 0, -1)
	}
	return day
}

func (b boardClock) logicalTime(now time.Time, offset int) time.Time {
	if offset == 0 {
		return now.UTC()
	}
	day := b.dayAt(now)
	wallStart := b.atReset(day)
	wallLength := b.atReset(day.AddDate(0, 0, 1)).Sub(wallStart)
	logicalDay := day.AddDate(0, 0, offset)
	logicalStart := b.atReset(logicalDay)
	logicalLength := b.atReset(logicalDay.AddDate(0, 0, 1)).Sub(logicalStart)
	// Preserve the wall reset even when only one interval spans a DST change.
	// Map progress between the two boundaries so the logical clock stays monotonic.
	if wallLength <= 0 {
		return logicalStart
	}
	elapsed := now.Sub(wallStart)
	if logicalLength != wallLength {
		elapsed = time.Duration(float64(elapsed) * float64(logicalLength) / float64(wallLength))
	}
	return logicalStart.Add(elapsed)
}

func (s *store) initializeCalendar(ctx context.Context, zone, reset, fallbackZone string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	calendar, err := s.loadCalendar(ctx, tx)
	switch {
	case err == nil:
		if (zone != "" && zone != calendar.BoardZone) || (reset != "" && reset != calendar.BoardReset) {
			return fmt.Errorf("%w (%s at %s)", errCalendarSetup, calendar.BoardZone, calendar.BoardReset)
		}
		s.clock, err = newBoardClock(calendar.BoardZone, calendar.BoardReset)
		if err != nil {
			return err
		}
		return tx.Commit()
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	if zone == "" {
		zone = fallbackZone
	}
	if zone == "" {
		zone = "UTC"
	}
	if reset == "" {
		reset = "00:00"
	}
	s.clock, err = newBoardClock(zone, reset)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	boardDay := s.clock.dayAt(now)
	last := s.clock.atReset(boardDay)
	next := s.clock.atReset(boardDay.AddDate(0, 0, 1))
	_, err = tx.ExecContext(ctx, `
		INSERT INTO board_calendar (
			world_id, board_zone, board_reset, board_day, last_rollover_ns, next_rollover_ns, campaign_time_ns
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.worldID, zone, reset, boardDay.Format(time.DateOnly), last.UnixNano(), next.UnixNano(), now.UnixNano())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) loadCalendar(ctx context.Context, tx *sql.Tx) (world.Calendar, error) {
	calendar, _, err := s.loadCalendarState(ctx, tx)
	return calendar, err
}

func (s *store) loadCalendarState(ctx context.Context, tx *sql.Tx) (world.Calendar, int, error) {
	var calendar world.Calendar
	calendar.WorldID = s.worldID
	var last, next, campaign int64
	var offset int
	err := tx.QueryRowContext(ctx, `
		SELECT board_zone, board_reset, board_day, last_rollover_ns, next_rollover_ns, campaign_time_ns, advance_days
		FROM board_calendar WHERE world_id = ?`, s.worldID).
		Scan(&calendar.BoardZone, &calendar.BoardReset, &calendar.BoardDay, &last, &next, &campaign, &offset)
	if err != nil {
		return world.Calendar{}, 0, err
	}
	calendar.LastRollover = time.Unix(0, last).UTC()
	calendar.NextRollover = time.Unix(0, next).UTC()
	calendar.CampaignTime = time.Unix(0, campaign).UTC()
	if err := s.setWallRollover(&calendar, offset); err != nil {
		return world.Calendar{}, 0, err
	}
	return calendar, offset, nil
}

func (s *store) setWallRollover(calendar *world.Calendar, offset int) error {
	calendar.NextWallRollover = calendar.NextRollover
	if offset == 0 || s.clock.zone == nil {
		return nil
	}
	day, err := time.Parse(time.DateOnly, calendar.BoardDay)
	if err != nil {
		return err
	}
	calendar.NextWallRollover = s.clock.atReset(day.AddDate(0, 0, 1-offset))
	return nil
}

func (s *store) tick(ctx context.Context) (world.Calendar, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Calendar{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.Calendar{}, err
	}
	return calendar, tx.Commit()
}

func (s *store) catchUp(ctx context.Context, tx *sql.Tx) (world.Calendar, error) {
	calendar, offset, err := s.loadCalendarState(ctx, tx)
	if err != nil {
		return world.Calendar{}, err
	}
	return s.catchUpAt(ctx, tx, calendar, s.clock.logicalTime(s.now(), offset), offset)
}

func (s *store) catchUpAt(ctx context.Context, tx *sql.Tx, calendar world.Calendar, effective time.Time, offset int) (world.Calendar, error) {
	if effective.Before(calendar.CampaignTime) {
		effective = calendar.CampaignTime
	}
	if err := s.processCalendar(ctx, tx, &calendar, effective); err != nil {
		return world.Calendar{}, err
	}
	if err := s.advanceBattleDeadlines(ctx, tx, calendar); err != nil {
		return world.Calendar{}, err
	}
	if err := s.advanceDuelClocks(ctx, tx, calendar.CampaignTime); err != nil {
		return world.Calendar{}, err
	}
	if err := resetIdleSite(ctx, tx, s.worldID, calendar.CampaignTime); err != nil {
		return world.Calendar{}, err
	}
	if err := s.setWallRollover(&calendar, offset); err != nil {
		return world.Calendar{}, err
	}
	return calendar, nil
}

func (s *store) processCalendar(ctx context.Context, tx *sql.Tx, calendar *world.Calendar, effective time.Time) error {
	due, err := s.readDue(ctx, tx, effective)
	if err != nil {
		return err
	}
	orderArrivals(due)
	for _, effect := range due {
		if err := s.processRollovers(ctx, tx, calendar, effect.EffectiveAt); err != nil {
			return err
		}
		if err := s.runCourtOperations(ctx, tx, effect.EffectiveAt); err != nil {
			return err
		}
		if err := recordCampaignEvent(ctx, tx, effect); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE campaign_effects SET applied = 1 WHERE world_id = ? AND effect_id = ?", s.worldID, effect.ID); err != nil {
			return err
		}
	}
	if err := s.processRollovers(ctx, tx, calendar, effective); err != nil {
		return err
	}
	if err := s.runCourtOperations(ctx, tx, effective); err != nil {
		return err
	}
	if !effective.After(calendar.CampaignTime) {
		return nil
	}
	calendar.CampaignTime = effective
	_, err = tx.ExecContext(ctx, `
		UPDATE board_calendar SET board_day = ?, last_rollover_ns = ?, next_rollover_ns = ?, campaign_time_ns = ?
		WHERE world_id = ?`, calendar.BoardDay, calendar.LastRollover.UnixNano(),
		calendar.NextRollover.UnixNano(), effective.UnixNano(), s.worldID)
	return err
}

func (s *store) processRollovers(ctx context.Context, tx *sql.Tx, calendar *world.Calendar, until time.Time) error {
	if calendar.NextRollover.After(until) {
		return nil
	}
	day, err := time.Parse(time.DateOnly, calendar.BoardDay)
	if err != nil {
		return err
	}
	for !calendar.NextRollover.After(until) {
		if err := s.runCourtOperations(ctx, tx, calendar.NextRollover); err != nil {
			return err
		}
		day = day.AddDate(0, 0, 1)
		calendar.BoardDay = day.Format(time.DateOnly)
		calendar.LastRollover = calendar.NextRollover
		calendar.NextRollover = s.clock.atReset(day.AddDate(0, 0, 1))
		if s.mail != nil {
			if err := s.mail.PublishRolloverTx(ctx, tx, calendar.LastRollover); err != nil {
				return err
			}
		}
		if err := s.socialDay(ctx, tx, calendar.BoardDay, calendar.LastRollover); err != nil {
			return err
		}
		if err := s.naturalizeTowns(ctx, tx); err != nil {
			return err
		}
		if err := s.siegeRollover(ctx, tx, calendar.BoardDay, calendar.LastRollover); err != nil {
			return err
		}
		if err := recordCampaignEvent(ctx, tx, world.CampaignEffect{
			WorldID: s.worldID, ID: "rollover:" + calendar.BoardDay,
			Kind: rolloverKind, EffectiveAt: calendar.LastRollover,
		}); err != nil {
			return err
		}
		slog.Info("board day rollover", "world", s.worldID, "board_day", calendar.BoardDay)
	}
	return nil
}

func (s *store) readDue(ctx context.Context, tx *sql.Tx, until time.Time) ([]world.CampaignEffect, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT effect FROM campaign_effects
		WHERE world_id = ? AND applied = 0 AND effective_ns <= ?
		ORDER BY effective_ns, sequence`, s.worldID, until.UnixNano())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var effects []world.CampaignEffect
	for rows.Next() {
		var data []byte
		var effect world.CampaignEffect
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &effect); err != nil {
			return nil, err
		}
		effects = append(effects, effect)
	}
	return effects, rows.Err()
}

// Keep non-arrival event ordering by sequence. Where caravans tie at one site,
// reorder their slots by dispatch second and then by ruler ID.
func orderArrivals(effects []world.CampaignEffect) {
	type arrivalGroup struct {
		at   time.Time
		site string
	}
	positions := make(map[arrivalGroup][]int)
	for index, effect := range effects {
		if effect.Arrival != nil {
			group := arrivalGroup{effect.EffectiveAt, effect.Arrival.SiteID}
			positions[group] = append(positions[group], index)
		}
	}
	for _, indices := range positions {
		if len(indices) < 2 {
			continue
		}
		matching := make([]world.CampaignEffect, 0, len(indices))
		for _, index := range indices {
			matching = append(matching, effects[index])
		}
		slices.SortStableFunc(matching, func(a, b world.CampaignEffect) int {
			dispatched := a.Arrival.DispatchedAt.Truncate(time.Second).Compare(b.Arrival.DispatchedAt.Truncate(time.Second))
			if dispatched != 0 {
				return dispatched
			}
			return strings.Compare(a.Arrival.RulerID, b.Arrival.RulerID)
		})
		for i, index := range indices {
			effects[index] = matching[i]
		}
	}
}

func recordCampaignEvent(ctx context.Context, tx *sql.Tx, effect world.CampaignEffect) error {
	encoded, err := json.Marshal(effect)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO campaign_events (world_id, effect_id, effect) VALUES (?, ?, ?)`,
		effect.WorldID, effect.ID, encoded)
	return err
}

func (s *store) schedule(ctx context.Context, effect world.CampaignEffect) error {
	if effect.WorldID != s.worldID {
		return errWorld
	}
	if !validID.MatchString(effect.ID) || strings.HasPrefix(effect.ID, "rollover:") ||
		!validID.MatchString(effect.Kind) || effect.Kind == rolloverKind || !validInstant(effect.EffectiveAt) {
		return errInput
	}
	if (effect.Kind == "caravan_arrival") != (effect.Arrival != nil) {
		return errInput
	}
	effect.EffectiveAt = effect.EffectiveAt.UTC()
	if arrival := effect.Arrival; arrival != nil {
		if !validID.MatchString(arrival.RulerID) ||
			!validID.MatchString(arrival.SiteID) || !validInstant(arrival.DispatchedAt) ||
			arrival.DispatchedAt.After(effect.EffectiveAt) {
			return errInput
		}
		arrival.DispatchedAt = arrival.DispatchedAt.UTC()
	}
	encoded, err := json.Marshal(effect)
	if err != nil {
		return errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return err
	}
	var saved string
	err = tx.QueryRowContext(ctx, "SELECT effect FROM campaign_effects WHERE world_id = ? AND effect_id = ?",
		s.worldID, effect.ID).Scan(&saved)
	switch {
	case err == nil:
		if saved != string(encoded) {
			return errEffectID
		}
		return tx.Commit()
	case !errors.Is(err, sql.ErrNoRows):
		return err
	case effect.EffectiveAt.Before(calendar.CampaignTime):
		return errPastEffect
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO campaign_effects (world_id, effect_id, effective_ns, effect)
		VALUES (?, ?, ?, ?)`, s.worldID, effect.ID, effect.EffectiveAt.UnixNano(), encoded)
	if err != nil {
		return err
	}
	if err := s.processCalendar(ctx, tx, &calendar, calendar.CampaignTime); err != nil {
		return err
	}
	return tx.Commit()
}

func validInstant(value time.Time) bool {
	return time.Unix(0, value.UnixNano()).Equal(value)
}

func (s *store) campaignEvents(ctx context.Context, after int64) ([]world.CampaignEvent, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT cursor, effect FROM campaign_events
		WHERE world_id = ? AND cursor > ? ORDER BY cursor LIMIT 100`, s.worldID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]world.CampaignEvent, 0)
	for rows.Next() {
		var event world.CampaignEvent
		var encoded []byte
		if err := rows.Scan(&event.Cursor, &encoded); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(encoded, &event.CampaignEffect); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, tx.Commit()
}
