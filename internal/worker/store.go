package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/world"
	_ "modernc.org/sqlite"
)

const initialMovement = 96

var (
	validID      = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	errWorld     = errors.New("world ID does not match this installation")
	errOwner     = errors.New("ruler belongs to a different owner")
	errCommandID = errors.New("command ID was already used for a different command")
	errInput     = errors.New("invalid command or scope")
)

type store struct {
	inference            *InferenceConfig
	inferenceLogs        inferenceLogs
	db                   *sql.DB
	worldID              string
	now                  func() time.Time
	clock                boardClock
	mail                 *realmsmail.Store
	ancestries           []founder.AncestryOption
	battleDecisionWindow time.Duration
}

var migrations = []string{`
	CREATE TABLE world (
		id TEXT PRIMARY KEY,
		installation INTEGER NOT NULL UNIQUE CHECK (installation = 1)
	) STRICT;
	CREATE TABLE rulers (
		world_id TEXT NOT NULL REFERENCES world(id),
		ruler_id TEXT NOT NULL,
		owner_id TEXT NOT NULL,
		PRIMARY KEY (world_id, ruler_id)
	) STRICT;
	CREATE TABLE movement (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		board_day TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		remaining INTEGER NOT NULL CHECK (remaining >= 0),
		PRIMARY KEY (world_id, ruler_id, board_day),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
	CREATE TABLE events (
		cursor INTEGER PRIMARY KEY AUTOINCREMENT,
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		board_day TEXT NOT NULL,
		kind TEXT NOT NULL,
		revision INTEGER NOT NULL,
		amount INTEGER NOT NULL CHECK (amount > 0),
		FOREIGN KEY (world_id, ruler_id, board_day) REFERENCES movement(world_id, ruler_id, board_day)
	) STRICT;
	CREATE TABLE command_receipts (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		command_id TEXT NOT NULL,
		request BLOB NOT NULL,
		receipt BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id, command_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;`, clockMigration, rulerMigration, realmsmail.Migration, westgateMigration, founderMigration, observationMigration, travelMigration, dungeonMigration, frontierMigration, artMigration, westgateMailMigration, campMigration, socialMigration, rendezvousMigration, westgateClaimsMigration, sharedWestgateMigration, townMigration, missionBoardMigration, jointCampMigration, caravanMigration, outpostMigration, contentMigration, battleClockMigration, armyMigration, orchardMigration, armyBattleMigration, recruitmentMigration, duelMigration, convoyMigration, orchardObservationMigration, westgateTrapMigration, equipmentMigration, siegeMigration, chestMigration, signatureMigration, civicMigration, courtMigration, operatorDayMigration, frontierAmbushMigration, realmConfigurationMigration, sessionResumeMigration, wildernessExposureMigration, frontierVisitMigration, signaturePackMigration, marketPackMigration, mapScaleMigration, npcMigration, npcJournalMigration, npcReportMigration, intelligenceMigration, socialMigrationNPC, townMoveMigration, entryCostMigration, expeditionHistoryMigration}

func openStore(ctx context.Context, path, worldID string) (*store, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	query := url.Values{"_pragma": {"foreign_keys(ON)", "synchronous(FULL)", "busy_timeout(5000)"}}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: query.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db: db, worldID: worldID, now: time.Now}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported world database schema version %d", version)
	}

	previousVersion := version
	// The early NPC preview and the larger March map both took schema 47.
	// A preview has npc_names but still uses the old hex grid.
	if version >= 47 && version <= 49 {
		var preview int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='npc_names'").Scan(&preview); err != nil {
			return err
		}
		if preview > 0 {
			if _, err := tx.ExecContext(ctx, mapScaleMigration); err != nil {
				return err
			}
			version++
		}
	}
	for version < len(migrations) {
		if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
			return fmt.Errorf("migrate world to version %d: %w", version+1, err)
		}
		version++
	}
	if err := moveWorldHexes(ctx, tx); err != nil {
		return fmt.Errorf("move saved hexes onto the larger March map: %w", err)
	}
	if version != previousVersion {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO world (id, installation) VALUES (?, 1) ON CONFLICT(installation) DO NOTHING", s.worldID); err != nil {
		return err
	}
	var installedID string
	if err := tx.QueryRowContext(ctx, "SELECT id FROM world WHERE installation = 1").Scan(&installedID); err != nil {
		return err
	}
	if installedID != s.worldID {
		return fmt.Errorf("%w: database belongs to %q", errWorld, installedID)
	}
	return tx.Commit()
}

func (s *store) snapshot(ctx context.Context, scope world.Scope) (world.Snapshot, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Snapshot{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.Snapshot{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.Snapshot{}, err
	}
	snapshot, err := readSnapshot(ctx, tx, scope)
	if err != nil {
		return world.Snapshot{}, err
	}
	return snapshot, tx.Commit()
}

func readSnapshot(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.Snapshot, error) {
	rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
	if err != nil {
		return world.Snapshot{}, err
	}
	snapshot := world.Snapshot{Scope: scope, RemainingMovement: rules.Allowance()}
	var owner string
	err = tx.QueryRowContext(ctx, `
		SELECT r.owner_id, COALESCE(m.revision, 0), COALESCE(m.remaining, ?),
			COALESCE(e.revision, 0), COALESCE(e.seconds, 0)
		FROM rulers r
		LEFT JOIN movement m ON (m.world_id, m.ruler_id, m.board_day) = (r.world_id, r.ruler_id, ?)
		LEFT JOIN expedition_time e ON (e.world_id, e.ruler_id) = (r.world_id, r.ruler_id)
		WHERE r.world_id = ? AND r.ruler_id = ?`,
		rules.Allowance(), scope.BoardDay, scope.WorldID, scope.RulerID).
		Scan(&owner, &snapshot.Revision, &snapshot.RemainingMovement, &snapshot.ExpeditionRevision, &snapshot.ExpeditionSeconds)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return snapshot, nil
	case err != nil:
		return world.Snapshot{}, err
	case owner != scope.OwnerID:
		return world.Snapshot{}, errOwner
	}
	return snapshot, nil
}

func (s *store) spendMovement(ctx context.Context, command world.SpendMovement) (world.Receipt, error) {
	if command.ExpectedRevision < 0 || command.Amount < 1 {
		return world.Receipt{}, errInput
	}
	return s.commitCommand(ctx, command.Scope, command.CommandID, command, func(tx *sql.Tx, receipt *world.Receipt) error {
		snapshot := &receipt.Snapshot
		switch {
		case snapshot.Revision != command.ExpectedRevision:
			receipt.Outcome = world.RevisionConflict
		case snapshot.RemainingMovement < command.Amount:
			receipt.Outcome = world.InsufficientMovement
		default:
			receipt.Outcome = world.Spent
			snapshot.RemainingMovement -= command.Amount
			snapshot.Revision++
			return recordSpend(ctx, tx, receipt, command.Amount)
		}
		return nil
	})
}

func (s *store) commitCommand(ctx context.Context, scope world.Scope, commandID string, command any,
	apply func(*sql.Tx, *world.Receipt) error) (world.Receipt, error) {
	return commitGameCommand(ctx, s, scope, commandID, command, func(tx *sql.Tx, scope world.Scope) (world.Receipt, error) {
		snapshot, err := readSnapshot(ctx, tx, scope)
		if err != nil {
			return world.Receipt{}, err
		}
		receipt := world.Receipt{CommandID: commandID, Snapshot: snapshot}
		if err := apply(tx, &receipt); err != nil {
			return world.Receipt{}, err
		}
		return receipt, nil
	})
}

func commitGameCommand[T any](ctx context.Context, s *store, scope world.Scope, commandID string, command any,
	apply func(*sql.Tx, world.Scope) (T, error)) (T, error) {
	var empty T
	if !validID.MatchString(commandID) {
		return empty, errInput
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		return empty, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return empty, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return empty, err
	}
	request, err := scopedCommandPayload(encoded, scope.RulerID)
	if err != nil {
		return empty, err
	}
	// Receipts contain gameplay and the pinned day, independently of the
	// authorized controller that retrieves them after a restart or handoff.
	scope.SessionID, scope.ControllerGrant = "", ""

	var savedRequest, savedReceipt []byte
	err = tx.QueryRowContext(ctx, `
		SELECT request, receipt FROM command_receipts
		WHERE world_id = ? AND ruler_id = ? AND command_id = ?`,
		scope.WorldID, scope.RulerID, commandID).Scan(&savedRequest, &savedReceipt)
	if err == nil {
		original, err := scopedCommandPayload(savedRequest, scope.RulerID)
		if err != nil {
			return empty, err
		}
		if !bytes.Equal(original, request) {
			return empty, errCommandID
		}
		var receipt T
		if err := json.Unmarshal(savedReceipt, &receipt); err != nil {
			return empty, err
		}
		return receipt, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}

	receipt, err := apply(tx, scope)
	if err != nil {
		return empty, err
	}

	encoded, err = json.Marshal(receipt)
	if err != nil {
		return empty, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO command_receipts (world_id, ruler_id, command_id, request, receipt)
		VALUES (?, ?, ?, ?, ?)`, scope.WorldID, scope.RulerID, commandID, request, encoded); err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	return receipt, nil
}

func commandPayload(encoded []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	// The same ruler can recover its original command through another
	// authorized session, even when that session is pinned to a later day.
	delete(fields, "session_id")
	delete(fields, "board_day")
	return json.Marshal(fields)
}

func scopedCommandPayload(encoded []byte, rulerID string) ([]byte, error) {
	payload, err := commandPayload(encoded)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, err
	}
	fields["ruler_id"], err = json.Marshal(rulerID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

func recordSpend(ctx context.Context, tx *sql.Tx, receipt *world.Receipt, amount int) error {
	snapshot := receipt.Snapshot
	_, err := tx.ExecContext(ctx, `
		INSERT INTO movement (world_id, ruler_id, board_day, revision, remaining)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(world_id, ruler_id, board_day) DO UPDATE SET
		revision = excluded.revision, remaining = excluded.remaining`,
		snapshot.WorldID, snapshot.RulerID, snapshot.BoardDay, snapshot.Revision, snapshot.RemainingMovement)
	if err != nil {
		return err
	}
	return tx.QueryRowContext(ctx, `
		INSERT INTO events (world_id, ruler_id, board_day, kind, revision, amount)
		VALUES (?, ?, ?, 'movement_spent', ?, ?) RETURNING cursor`,
		snapshot.WorldID, snapshot.RulerID, snapshot.BoardDay, snapshot.Revision, amount).Scan(&receipt.EventCursor)
}
