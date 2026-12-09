package worker

import (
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
	db      *sql.DB
	worldID string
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
	) STRICT;`}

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
	s := &store{db: db, worldID: worldID}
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
	for version < len(migrations) {
		if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
			return fmt.Errorf("migrate world to version %d: %w", version+1, err)
		}
		version++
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

func (s *store) validate(scope world.Scope) error {
	if scope.WorldID != s.worldID {
		return errWorld
	}
	if !validID.MatchString(scope.OwnerID) || !validID.MatchString(scope.RulerID) {
		return errInput
	}
	if _, err := time.Parse(time.DateOnly, scope.BoardDay); err != nil {
		return errInput
	}
	return nil
}

func (s *store) snapshot(ctx context.Context, scope world.Scope) (world.Snapshot, error) {
	if err := s.validate(scope); err != nil {
		return world.Snapshot{}, err
	}
	return readSnapshot(ctx, s.db, scope)
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readSnapshot(ctx context.Context, q rowQuerier, scope world.Scope) (world.Snapshot, error) {
	snapshot := world.Snapshot{Scope: scope, RemainingMovement: initialMovement}
	var owner string
	err := q.QueryRowContext(ctx, `
		SELECT r.owner_id, COALESCE(m.revision, 0), COALESCE(m.remaining, ?)
		FROM rulers r
		LEFT JOIN movement m ON (m.world_id, m.ruler_id, m.board_day) = (r.world_id, r.ruler_id, ?)
		WHERE r.world_id = ? AND r.ruler_id = ?`,
		initialMovement, scope.BoardDay, scope.WorldID, scope.RulerID).
		Scan(&owner, &snapshot.Revision, &snapshot.RemainingMovement)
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
	if err := s.validate(command.Scope); err != nil {
		return world.Receipt{}, err
	}
	if !validID.MatchString(command.CommandID) || command.ExpectedRevision < 0 || command.Amount < 1 {
		return world.Receipt{}, errInput
	}
	request, err := json.Marshal(command)
	if err != nil {
		return world.Receipt{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Receipt{}, err
	}
	defer tx.Rollback()
	snapshot, err := readSnapshot(ctx, tx, command.Scope)
	if err != nil {
		return world.Receipt{}, err
	}

	var savedRequest, savedReceipt string
	err = tx.QueryRowContext(ctx, `
		SELECT request, receipt FROM command_receipts
		WHERE world_id = ? AND ruler_id = ? AND command_id = ?`,
		command.WorldID, command.RulerID, command.CommandID).Scan(&savedRequest, &savedReceipt)
	if err == nil {
		if savedRequest != string(request) {
			return world.Receipt{}, errCommandID
		}
		var receipt world.Receipt
		err := json.Unmarshal([]byte(savedReceipt), &receipt)
		return receipt, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return world.Receipt{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rulers (world_id, ruler_id, owner_id) VALUES (?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO NOTHING`, command.WorldID, command.RulerID, command.OwnerID); err != nil {
		return world.Receipt{}, err
	}
	receipt := world.Receipt{CommandID: command.CommandID, Snapshot: snapshot}
	switch {
	case snapshot.Revision != command.ExpectedRevision:
		receipt.Outcome = world.RevisionConflict
	case snapshot.RemainingMovement < command.Amount:
		receipt.Outcome = world.InsufficientMovement
	default:
		receipt.Outcome = world.Spent
		receipt.Snapshot.RemainingMovement -= command.Amount
		receipt.Snapshot.Revision++
		if err := recordSpend(ctx, tx, &receipt, command.Amount); err != nil {
			return world.Receipt{}, err
		}
	}

	encoded, err := json.Marshal(receipt)
	if err != nil {
		return world.Receipt{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO command_receipts (world_id, ruler_id, command_id, request, receipt)
		VALUES (?, ?, ?, ?, ?)`, command.WorldID, command.RulerID, command.CommandID, request, encoded); err != nil {
		return world.Receipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return world.Receipt{}, err
	}
	return receipt, nil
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
