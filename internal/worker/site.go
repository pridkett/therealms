package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const dungeonMigration = `
	ALTER TABLE westgate_encounters ADD COLUMN cycle INTEGER NOT NULL DEFAULT 1;
	CREATE TABLE dungeon_settings (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		idle_days INTEGER NOT NULL CHECK (idle_days BETWEEN 1 AND 365)
	) STRICT;
	CREATE TABLE westgate_site (
		world_id TEXT PRIMARY KEY REFERENCES world(id),
		cycle INTEGER NOT NULL CHECK (cycle > 0),
		revision INTEGER NOT NULL CHECK (revision > 0),
		last_action_ns INTEGER NOT NULL,
		idle_until_ns INTEGER NOT NULL,
		pin_freed INTEGER NOT NULL DEFAULT 0,
		crossing_open INTEGER NOT NULL DEFAULT 0,
		chain_wedged INTEGER NOT NULL DEFAULT 0,
		locker_opened INTEGER NOT NULL DEFAULT 0,
		freight_ready INTEGER NOT NULL DEFAULT 0
	) STRICT;
	CREATE TABLE westgate_property (
		world_id TEXT NOT NULL,
		cycle INTEGER NOT NULL,
		item TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		holder TEXT NOT NULL,
		recovered INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (world_id, cycle, item),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	INSERT INTO westgate_site
	SELECT w.world_id, 1, 1, b.campaign_time_ns, b.campaign_time_ns + 604800000000000,
		MAX(COALESCE(json_extract(CAST(w.state AS TEXT), '$.pin_freed'), 0)),
		MAX(COALESCE(json_extract(CAST(w.state AS TEXT), '$.crossing_open'), 0)),
		MAX(COALESCE(json_extract(CAST(w.state AS TEXT), '$.chain_wedged'), 0)),
		MAX(COALESCE(json_extract(CAST(w.state AS TEXT), '$.locker_opened'), 0)),
		MAX(COALESCE(json_extract(CAST(w.state AS TEXT), '$.result.freight_ready'), 0))
	FROM westgate_encounters w JOIN board_calendar b ON b.world_id = w.world_id GROUP BY w.world_id;
	INSERT OR IGNORE INTO westgate_property
	SELECT e.world_id, -e.rowid, json_extract(j.value, '$.id'), e.ruler_id, json_extract(j.value, '$.holder'), 1
	FROM westgate_encounters e JOIN json_each(CAST(e.state AS TEXT), '$.result.items') j
	WHERE json_extract(j.value, '$.holder') <> ''
	ORDER BY e.world_id, e.ruler_id;
	INSERT OR IGNORE INTO westgate_property(world_id, cycle, item, ruler_id, holder)
	SELECT world_id, -rowid, 'millwright-hook', ruler_id, json_extract(CAST(state AS TEXT), '$.locker_holder')
	FROM westgate_encounters
	WHERE json_type(CAST(state AS TEXT), '$.result') IS NOT 'object'
	AND COALESCE(json_extract(CAST(state AS TEXT), '$.locker_holder'), '') <> ''
	ORDER BY world_id, ruler_id;
	INSERT OR IGNORE INTO westgate_property(world_id, cycle, item, ruler_id, holder)
	SELECT world_id, -rowid, 'reed-sling', ruler_id, json_extract(CAST(state AS TEXT), '$.sling_holder')
	FROM westgate_encounters
	WHERE json_type(CAST(state AS TEXT), '$.result') IS NOT 'object'
	AND COALESCE(json_extract(CAST(state AS TEXT), '$.sling_holder'), '') <> ''
	ORDER BY world_id, ruler_id;
`

const westgateTrapMigration = `
	ALTER TABLE westgate_site ADD COLUMN inspection_trap_difficulty INTEGER NOT NULL DEFAULT 14 CHECK (inspection_trap_difficulty>=14);
	ALTER TABLE westgate_site ADD COLUMN inspection_trap_condition TEXT NOT NULL DEFAULT 'armed'
		CHECK (inspection_trap_condition IN ('armed','disarmed','sprung'));
`

const defaultSiteIdleDays = 7

var errSiteRevision = errors.New("another party changed the pump house; refresh the scene before acting")

type siteState struct {
	cycle, revision int64
	last, due       int64
	pin, crossing   bool
	chain, locker   bool
	freight         bool
	inspectionTrap  expedition.TrapPhysical
}

func readSite(ctx context.Context, tx *sql.Tx, worldID string) (siteState, error) {
	site := siteState{cycle: 1, inspectionTrap: expedition.NewInspectionTrap()}
	err := tx.QueryRowContext(ctx, `
		SELECT cycle, revision, last_action_ns, idle_until_ns, pin_freed, crossing_open,
		chain_wedged, locker_opened, freight_ready, inspection_trap_difficulty, inspection_trap_condition FROM westgate_site WHERE world_id = ?`,
		worldID).Scan(&site.cycle, &site.revision, &site.last, &site.due, &site.pin, &site.crossing,
		&site.chain, &site.locker, &site.freight, &site.inspectionTrap.Difficulty, &site.inspectionTrap.Condition)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return site, err
}

func (site siteState) withFixtures(state expedition.State) expedition.State {
	state.PinFreed = state.PinFreed || site.pin
	state.CrossingOpen = state.CrossingOpen || site.crossing
	state.ChainWedged = state.ChainWedged || site.chain
	state.LockerOpened = state.LockerOpened || site.locker
	if state.Inspection != nil && state.Inspection.Trap != nil && site.inspectionTrap.Difficulty > 0 {
		room := *state.Inspection
		trap := *room.Trap
		trap.Physical = site.inspectionTrap
		room.Trap = &trap
		state.Inspection = &room
	}
	return state
}

func siteIdleDays(ctx context.Context, tx *sql.Tx, worldID string) (int, error) {
	days := defaultSiteIdleDays
	err := tx.QueryRowContext(ctx, "SELECT idle_days FROM dungeon_settings WHERE world_id=?", worldID).Scan(&days)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return days, err
}

func (s *store) setDungeonIdle(ctx context.Context, config world.DungeonSettings) (world.DungeonSettings, error) {
	if config.WorldID != s.worldID {
		return world.DungeonSettings{}, errWorld
	}
	if config.IdleDays < 1 || config.IdleDays > 365 {
		return world.DungeonSettings{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.DungeonSettings{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO dungeon_settings(world_id,idle_days) VALUES(?,?)
		ON CONFLICT(world_id) DO UPDATE SET idle_days=excluded.idle_days`, s.worldID, config.IdleDays); err != nil {
		return world.DungeonSettings{}, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE westgate_site SET idle_until_ns=last_action_ns+? WHERE world_id=? AND idle_until_ns>0`,
		int64(time.Duration(config.IdleDays)*24*time.Hour), s.worldID)
	if err != nil {
		return world.DungeonSettings{}, err
	}
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.DungeonSettings{}, err
	}
	return config, tx.Commit()
}

func writeSiteAction(ctx context.Context, tx *sql.Tx, scope world.Scope, from siteState, state expedition.State) (siteState, error) {
	var at int64
	if err := tx.QueryRowContext(ctx, "SELECT campaign_time_ns FROM board_calendar WHERE world_id = ?", scope.WorldID).Scan(&at); err != nil {
		return siteState{}, err
	}
	next := from
	next.pin, next.crossing, next.chain, next.locker = state.PinFreed, state.CrossingOpen, state.ChainWedged, state.LockerOpened
	if state.Inspection != nil && state.Inspection.Trap != nil {
		next.inspectionTrap = state.Inspection.Trap.Physical
	}
	if next.inspectionTrap.Difficulty == 0 {
		next.inspectionTrap = expedition.NewInspectionTrap()
	}
	if state.Result != nil {
		next.freight = next.freight || state.Result.FreightReady
	}
	if from.revision == 0 || from.pin != next.pin || from.crossing != next.crossing || from.chain != next.chain ||
		from.locker != next.locker || from.freight != next.freight || from.inspectionTrap != next.inspectionTrap {
		next.revision++
	}
	days, err := siteIdleDays(ctx, tx, scope.WorldID)
	if err != nil {
		return siteState{}, err
	}
	next.last, next.due = at, at+int64(time.Duration(days)*24*time.Hour)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO westgate_site(world_id, cycle, revision, last_action_ns, idle_until_ns,
		pin_freed, crossing_open, chain_wedged, locker_opened, freight_ready, inspection_trap_difficulty, inspection_trap_condition)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(world_id) DO UPDATE SET revision=excluded.revision, last_action_ns=excluded.last_action_ns,
		idle_until_ns=excluded.idle_until_ns, pin_freed=excluded.pin_freed, crossing_open=excluded.crossing_open,
		chain_wedged=excluded.chain_wedged, locker_opened=excluded.locker_opened, freight_ready=excluded.freight_ready,
		inspection_trap_difficulty=excluded.inspection_trap_difficulty, inspection_trap_condition=excluded.inspection_trap_condition`,
		scope.WorldID, next.cycle, next.revision, next.last, next.due, next.pin,
		next.crossing, next.chain, next.locker, next.freight, next.inspectionTrap.Difficulty, next.inspectionTrap.Condition)
	return next, err
}

func resetIdleSite(ctx context.Context, tx *sql.Tx, worldID string, now time.Time) error {
	// A zero deadline marks a reset site until the next physical activity.
	// The unresolved encounter check is in the write to protect all parties.
	_, err := tx.ExecContext(ctx, `
		UPDATE westgate_site SET cycle=cycle+1, revision=revision+1, idle_until_ns=0,
			pin_freed=0, crossing_open=0, chain_wedged=0, locker_opened=0,
			inspection_trap_difficulty=14, inspection_trap_condition='armed'
		WHERE world_id=? AND idle_until_ns>0 AND idle_until_ns<=?
		AND NOT EXISTS (
			SELECT 1 FROM westgate_encounters e
			WHERE e.world_id=westgate_site.world_id AND e.cycle=westgate_site.cycle
			AND json_type(CAST(e.state AS TEXT), '$.result') IS NOT 'object'
		)`, worldID, now.UnixNano())
	return err
}

func claimSiteProperty(ctx context.Context, tx *sql.Tx, scope world.Scope, site siteState, before expedition.State, next *expedition.State) error {
	claims := []struct {
		item   string
		before string
		holder *string
	}{
		{"millwright-hook", before.LockerHolder, &next.LockerHolder},
		{"reed-sling", before.SlingHolder, &next.SlingHolder},
	}
	for i := range next.BorneRewards {
		drop := &next.BorneRewards[i]
		var previous string
		for _, item := range before.BorneRewards {
			if item.ID == drop.ID {
				previous = item.Holder
				break
			}
		}
		claims = append(claims, struct {
			item   string
			before string
			holder *string
		}{drop.ID, previous, &drop.Holder})
	}
	for _, claim := range claims {
		if *claim.holder == "" || *claim.holder == claim.before {
			continue
		}
		owner := westgatePropertyOwner(*next, *claim.holder, scope.RulerID)
		changed, err := tx.ExecContext(ctx, `
			INSERT INTO westgate_property(world_id, cycle, item, ruler_id, holder) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(world_id, cycle, item) DO NOTHING`,
			scope.WorldID, site.cycle, claim.item, owner, *claim.holder)
		if err != nil {
			return err
		}
		n, err := changed.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			*claim.holder = ""
		}
	}
	if next.Result == nil {
		return nil
	}
	kept := next.Result.Items[:0]
	for _, item := range next.Result.Items {
		var cycle int64
		err := tx.QueryRowContext(ctx, `
			UPDATE westgate_property SET recovered=1 WHERE world_id=?
			AND cycle=(SELECT cycle FROM westgate_property WHERE world_id=?
				AND (cycle=? OR cycle<0) AND recovered=0 AND item=? AND ruler_id=? AND holder=?
				ORDER BY cycle DESC LIMIT 1)
			AND item=? RETURNING cycle`,
			scope.WorldID, scope.WorldID, site.cycle, item.ID, westgatePropertyOwner(*next, item.Holder, scope.RulerID), item.Holder,
			item.ID).Scan(&cycle)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if err := recoverWestgateEquipment(ctx, tx, scope, cycle, item, *next); err != nil {
			return err
		}
		if _, known := founder.RecoveredEquipment(item.ID); known {
			item.Instance, item.Seed = westgateEquipmentID(cycle, item.ID), cycle
		}
		kept = append(kept, item)
	}
	next.Result.Items = kept
	return nil
}

func westgatePropertyOwner(state expedition.State, id, fallback string) string {
	if actor, ok := state.Actor(id); ok && actor.RulerID != "" {
		return actor.RulerID
	}
	return fallback
}

func (s *store) siteStatus(ctx context.Context, scope world.Scope) (world.WestgateSiteStatus, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.WestgateSiteStatus{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.WestgateSiteStatus{}, err
	}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return world.WestgateSiteStatus{}, err
	}
	status := world.WestgateSiteStatus{ID: world.WestgateSite, Property: []world.SiteProperty{}}
	if location.Hex.At == travel.PumpHouse {
		site, err := readSite(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateSiteStatus{}, err
		}
		status.Cycle, status.Revision = site.cycle, site.revision
		status.PinFreed, status.CrossingOpen = site.pin, site.crossing
		status.LockerOpened, status.FreightReady = site.locker, site.freight
		if site.revision != 0 {
			last := time.Unix(0, site.last).UTC()
			status.LastAction = &last
		}
		if site.due != 0 {
			due := time.Unix(0, site.due).UTC()
			status.ResetAfter = &due
		}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT cycle, item, holder, recovered FROM westgate_property WHERE world_id=? AND ruler_id=?
		ORDER BY cycle, item`, scope.WorldID, scope.RulerID)
	if err != nil {
		return world.WestgateSiteStatus{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry world.SiteProperty
		if err := rows.Scan(&entry.Cycle, &entry.Item, &entry.Holder, &entry.Recovered); err != nil {
			return world.WestgateSiteStatus{}, err
		}
		entry.ID = fmt.Sprintf("%s:%d:%s", world.WestgateSite, entry.Cycle, entry.Item)
		status.Property = append(status.Property, entry)
	}
	if err := rows.Err(); err != nil {
		return world.WestgateSiteStatus{}, err
	}
	rows.Close()
	status.Claims, err = westgateClaims(ctx, tx, scope)
	if err != nil {
		return world.WestgateSiteStatus{}, err
	}
	return status, tx.Commit()
}
